package main

import (
	"bufio"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// standInVerdictCacheArgument, as the first argument of this package's test binary with a folder after it, makes the
// binary a stand-in verdict-cache program (serveStandInVerdictCache) instead of running its tests (TestMain).
const standInVerdictCacheArgument = "stand-in-verdict-cache"

// serveStandInVerdictCache speaks Go's cache program protocol on standard input and output as the runner's
// verdict-cache program does, keeping each body put in folder as a file named by its action ID's hex, its output ID's
// hex beside it in `<action>.output`, and answering a get from them. It says its hello, answers each request in turn,
// and ends on close or once its input ends, returning its exit code.
func serveStandInVerdictCache(folder string) int {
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
			body, bodyError := os.ReadFile(bodyPath)
			outputId, outputError := os.ReadFile(bodyPath + ".output")
			decoded, decodeError := hex.DecodeString(string(outputId))
			if bodyError != nil || outputError != nil || decodeError != nil {
				response.Miss = true
			} else {
				response.OutputId, response.Size, response.DiskPath = decoded, int64(len(body)), bodyPath
			}
		case "close":
			// Ignored: the client allows a program that ends without answering its close.
			_ = output.Encode(response)
			return 0
		default:
			response.Error = "the stand-in knows no " + request.Command
		}
		if encodeError := output.Encode(response); encodeError != nil {
			return 1
		}
	}
}
