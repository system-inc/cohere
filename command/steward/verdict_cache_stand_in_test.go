package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

// standInVerdictCacheArgument, as the first argument of this package's test binary with a folder and a mode after it,
// makes the binary a stand-in verdict-cache program (serveStandInVerdictCache) instead of running its tests
// (TestMain).
const standInVerdictCacheArgument = "stand-in-verdict-cache"

// The stand-in's modes: one that behaves, and one for each way a program can misbehave that the client must refuse
// without hanging the job, each named for what it does on a get's hit, or on close for one that lingers.
const (
	// standInBehaves answers every request as the runner's program does.
	standInBehaves = "behaves"
	// standInWrongId answers a hit under a request number it was never asked, seven past the one asked.
	standInWrongId = "wrong-id"
	// standInOutOfOrder answers the next request, not yet made, before the one asked, both a hit.
	standInOutOfOrder = "out-of-order"
	// standInShortBody names a file one byte short of the size and the body its hit says.
	standInShortBody = "short-body"
	// standInWrongDigest names the body's own file under another body's output ID.
	standInWrongDigest = "wrong-digest"
	// standInFifo names the FIFO `fifo` in its folder, which the test makes, as the hit's file.
	standInFifo = "fifo"
	// standInLink names a link to the body's file as the hit's file.
	standInLink = "link"
	// standInHuge names the file `huge` in its folder, which the test makes, honestly: its size and digest.
	standInHuge = "huge"
	// standInSlow answers each get only after standInSlowness.
	standInSlow = "slow"
	// standInLingers answers close, closes its output, and keeps running for standInLingering before it exits.
	standInLingers = "lingers"
)

// standInSlowness is how long standInSlow takes over each get, and standInLingering how long standInLingers keeps
// running after its close: each longer than the waits the tests set, and short enough that a mutant that drops the
// bound reads red in seconds rather than hanging.
const (
	standInSlowness  = 400 * time.Millisecond
	standInLingering = 3 * time.Second
)

// serveStandInVerdictCache speaks Go's cache program protocol on standard input and output as the runner's
// verdict-cache program does, in mode, keeping each body put in folder as a file named by its action ID's hex, its
// output ID's hex beside it in `<action>.output`, and answering a get from them. It says its hello, answers each
// request in turn, and ends on close or once its input ends, returning its exit code.
func serveStandInVerdictCache(folder string, mode string) int {
	output := json.NewEncoder(os.Stdout)
	hello := verdictCacheResponse{KnownCommands: []string{"get", "put", "close"}}
	if encodeError := output.Encode(hello); encodeError != nil {
		return 1
	}
	input := json.NewDecoder(bufio.NewReader(os.Stdin))
	for {
		var request verdictCacheRequest
		if decodeError := input.Decode(&request); decodeError != nil {
			if errors.Is(decodeError, io.EOF) {
				return 0
			}
			return 1
		}
		response := verdictCacheResponse{Id: request.Id}
		bodyPath := filepath.Join(folder, hex.EncodeToString(request.ActionId))
		switch request.Command {
		case "put":
			var encoded string
			if request.BodySize > 0 {
				if decodeError := input.Decode(&encoded); decodeError != nil {
					return 1
				}
			}
			body, bodyError := base64.StdEncoding.DecodeString(encoded)
			if bodyError != nil || int64(len(body)) != request.BodySize ||
				os.WriteFile(bodyPath, body, 0o644) != nil ||
				os.WriteFile(bodyPath+".output", []byte(hex.EncodeToString(request.OutputId)), 0o644) != nil {
				response.Error = "the stand-in couldn't keep the body"
			}
			response.DiskPath = bodyPath
		case "get":
			if mode == standInSlow {
				time.Sleep(standInSlowness)
			}
			body, bodyError := os.ReadFile(bodyPath)
			outputId, outputError := os.ReadFile(bodyPath + ".output")
			decoded, decodeError := hex.DecodeString(string(outputId))
			if bodyError != nil || outputError != nil || decodeError != nil {
				response.Miss = true
				break
			}
			response.OutputId, response.Size, response.DiskPath = decoded, int64(len(body)), bodyPath
			misbehaved, misbehaveError := standInMisbehaves(output, folder, mode, bodyPath, body, response)
			if misbehaveError != nil {
				misbehaved = verdictCacheResponse{Id: request.Id, Error: misbehaveError.Error()}
			}
			response = misbehaved
		case "close":
			// Ignored: the client allows a program that ends without answering its close.
			_ = output.Encode(response)
			if mode == standInLingers {
				// Ignored: its output is closed to end the client's drain, and the stand-in lingers either way.
				_ = os.Stdout.Close()
				time.Sleep(standInLingering)
			}
			return 0
		default:
			response.Error = "the stand-in knows no " + request.Command
		}
		if encodeError := output.Encode(response); encodeError != nil {
			return 1
		}
	}
}

// standInMisbehaves is response, an honest hit of body kept at bodyPath, made mode's misbehavior, writing what the
// mode names into folder and, for standInOutOfOrder, an answer of its own to output first.
func standInMisbehaves(output *json.Encoder, folder string, mode string, bodyPath string, body []byte,
	response verdictCacheResponse) (verdictCacheResponse, error) {
	switch mode {
	case standInWrongId:
		response.Id += 7
	case standInOutOfOrder:
		early := response
		early.Id++
		return response, output.Encode(early)
	case standInShortBody:
		response.DiskPath = bodyPath + ".short"
		return response, os.WriteFile(response.DiskPath, body[:len(body)-1], 0o644)
	case standInWrongDigest:
		digest := sha256.Sum256([]byte("another body"))
		response.OutputId = digest[:]
	case standInFifo:
		response.DiskPath = filepath.Join(folder, "fifo")
	case standInLink:
		response.DiskPath = bodyPath + ".link"
		return response, os.Symlink(bodyPath, response.DiskPath)
	case standInHuge:
		response.DiskPath = filepath.Join(folder, "huge")
		huge, readError := os.ReadFile(response.DiskPath)
		if readError != nil {
			return response, readError
		}
		digest := sha256.Sum256(huge)
		response.Size, response.OutputId = int64(len(huge)), digest[:]
	}
	return response, nil
}
