package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// verdictCacheClient is steward's own client of a Go cache program, spoken as cmd/go speaks it
// (cmd/go/internal/cacheprog and cmd/go/internal/cache/prog.go), so the keyed whole tree readers' passes travel
// through the runner's verdict-cache program as a test's result does (#treeshare). The program answers a hello first,
// the commands it knows, then one response a request. A request is a JSON object on a line, and a put's body follows
// on a line of its own after an empty one, as a base64 JSON string. A get's hit names the file holding the body, which
// stays until the close. The client sends one request at a time and reads its answer, and stops the program by
// sending close, then closing its input and reading its output to its end before waiting for it. It never signals it:
// the program is the runner's, and a hung one is left to end with the job rather than killed.
//
// Every read and write is bounded by a deadline on the client's own end of the pipe, which Go's poller keeps, rather
// than by a goroutine of the package's own: a goroutine here would be a site the -race list's census must claim
// (TestEveryNarrowedRaceRunKeepsItsPackagesConcurrency), and the client is one exchange at a time.
type verdictCacheClient struct {
	process *exec.Cmd
	// input is the client's end of the program's standard input, and output its end of the program's standard
	// output, each a pipe of the client's own, so each takes a deadline.
	input   *os.File
	output  *os.File
	decoder *json.Decoder
	known   []string
	nextId  int64
	// broken is why the client sends nothing more, set once an exchange failed in a way that leaves the stream unread.
	broken error
}

// errorVerdictCacheEnded is the program's output ending, which every failure it causes wraps.
var errorVerdictCacheEnded = errors.New("its output ended")

// verdictCacheRequest is a request as cmd/go's cacheprog.Request encodes it, its body sent apart, each field under
// the protocol's own name.
type verdictCacheRequest struct {
	Id       int64 `json:"ID"`
	Command  string
	ActionId []byte `json:"ActionID,omitempty"`
	OutputId []byte `json:"OutputID,omitempty"`
	BodySize int64  `json:",omitempty"`
}

// verdictCacheResponse is a response as cmd/go's cacheprog.Response decodes it, each field under the protocol's own
// name, its time left out, which no pass reads.
type verdictCacheResponse struct {
	Id            int64    `json:"ID"`
	Error         string   `json:"Err,omitempty"`
	KnownCommands []string `json:",omitempty"`
	Miss          bool     `json:",omitempty"`
	OutputId      []byte   `json:"OutputID,omitempty"`
	Size          int64    `json:",omitempty"`
	DiskPath      string   `json:",omitempty"`
}

// verdictCacheHelloWait bounds the wait for the program's hello, and verdictCacheExchangeWait each request's writing,
// its answer, and the program's output ending after its input closed. A program that answers none in time is left
// behind, since a pass only saves time: a reader whose pass doesn't travel runs.
const (
	verdictCacheHelloWait    = 30 * time.Second
	verdictCacheExchangeWait = 2 * time.Minute
)

// startVerdictCache starts the program commandLine names, its words split on spaces as the runner's form holds no
// quoting (runnerVerdictCacheForm), its standard error the job's own as cmd/go hands it, and reads its hello. A
// program that doesn't start, or whose hello knows no command, is an error, and a started one is stopped before it
// returns.
func startVerdictCache(commandLine string) (*verdictCacheClient, error) {
	words := strings.Fields(commandLine)
	if len(words) == 0 {
		return nil, errors.New("the program's command line is empty")
	}
	inputRead, inputWrite, inputError := os.Pipe()
	if inputError != nil {
		return nil, inputError
	}
	outputRead, outputWrite, outputError := os.Pipe()
	if outputError != nil {
		return nil, errors.Join(outputError, inputRead.Close(), inputWrite.Close())
	}
	client := &verdictCacheClient{process: exec.Command(words[0], words[1:]...), input: inputWrite,
		output: outputRead, decoder: json.NewDecoder(outputRead)}
	client.process.Stdin, client.process.Stdout, client.process.Stderr = inputRead, outputWrite, os.Stderr
	startError := client.process.Start()
	// The program's ends are its own once it started, and closed here either way, so its output ends when it does.
	childEnds := errors.Join(inputRead.Close(), outputWrite.Close())
	if startError != nil {
		return nil, errors.Join(startError, childEnds, inputWrite.Close(), outputRead.Close())
	}
	hello, helloError := client.receive(0, verdictCacheHelloWait)
	if helloError == nil && len(hello.KnownCommands) == 0 {
		helloError = errors.New("its hello knows no command")
	}
	if helloError != nil {
		client.broken = helloError
		return nil, errors.Join(fmt.Errorf("its hello: %w", helloError), childEnds, client.stop())
	}
	client.known = hello.KnownCommands
	return client, nil
}

// knows reports whether the program's hello named command.
func (client *verdictCacheClient) knows(command string) bool {
	return slices.Contains(client.known, command)
}

// receive is the program's response to the request numbered id, read within wait. A response to another request, an
// error the program answered, its output ending, or no answer in time is an error, and all but the program's answered
// error leave the client broken, as the stream can no longer be read in step.
func (client *verdictCacheClient) receive(id int64, wait time.Duration) (verdictCacheResponse, error) {
	if deadlineError := client.output.SetReadDeadline(time.Now().Add(wait)); deadlineError != nil {
		client.broken = fmt.Errorf("bounding the wait for its answer: %w", deadlineError)
		return verdictCacheResponse{}, client.broken
	}
	var response verdictCacheResponse
	decodeError := client.decoder.Decode(&response)
	switch {
	case errors.Is(decodeError, os.ErrDeadlineExceeded):
		client.broken = fmt.Errorf("it answered nothing in %s", wait)
	case errors.Is(decodeError, io.EOF) || errors.Is(decodeError, io.ErrUnexpectedEOF):
		client.broken = errorVerdictCacheEnded
	case decodeError != nil:
		client.broken = fmt.Errorf("its answer doesn't read: %w", decodeError)
	case response.Id != id:
		client.broken = fmt.Errorf("it answered request %d, waiting for %d", response.Id, id)
	case response.Error != "":
		return verdictCacheResponse{}, errors.New(response.Error)
	default:
		return response, nil
	}
	return verdictCacheResponse{}, client.broken
}

// send writes request, and body after it when there is one, within verdictCacheExchangeWait, and returns the program's
// response.
func (client *verdictCacheClient) send(request verdictCacheRequest, body []byte) (verdictCacheResponse, error) {
	if client.broken != nil {
		return verdictCacheResponse{}, client.broken
	}
	client.nextId++
	request.Id = client.nextId
	request.BodySize = int64(len(body))
	encoded, encodeError := json.Marshal(request)
	if encodeError != nil {
		return verdictCacheResponse{}, encodeError
	}
	// The object, its line's end, and an empty line, as cmd/go writes them, then the body as a base64 JSON string on
	// a line of its own.
	written := append(encoded, '\n', '\n')
	if len(body) > 0 {
		written = append(append(append(written, '"'), base64.StdEncoding.EncodeToString(body)...), '"', '\n')
	}
	writeError := client.input.SetWriteDeadline(time.Now().Add(verdictCacheExchangeWait))
	if writeError == nil {
		_, writeError = client.input.Write(written)
	}
	if writeError != nil {
		client.broken = fmt.Errorf("writing to it: %w", writeError)
		return verdictCacheResponse{}, client.broken
	}
	return client.receive(request.Id, verdictCacheExchangeWait)
}

// get is the body the program keeps under action, read from the file its hit names, or nil with found false on a
// miss. A hit whose file isn't the size it said or doesn't digest to its output ID, the sha256 a put names its body
// by, is an error, so a torn or stray file is never read as a body; and so is one past most bytes, read no further.
func (client *verdictCacheClient) get(action [sha256.Size]byte, most int64) ([]byte, bool, error) {
	if !client.knows("get") {
		return nil, false, errors.New("its hello names no get")
	}
	response, sendError := client.send(verdictCacheRequest{Command: "get", ActionId: action[:]}, nil)
	if sendError != nil || response.Miss {
		return nil, false, sendError
	}
	if response.Size > most {
		return nil, false, fmt.Errorf("its body is %d bytes, past the %d a body may be", response.Size, most)
	}
	if response.DiskPath == "" {
		return nil, false, errors.New("its hit named no file")
	}
	body, readError := os.ReadFile(response.DiskPath)
	if readError != nil {
		return nil, false, readError
	}
	if digest := sha256.Sum256(body); int64(len(body)) != response.Size || !bytes.Equal(digest[:],
		response.OutputId) {
		return nil, false, fmt.Errorf("its file %s isn't the %d bytes its output ID names", response.DiskPath,
			response.Size)
	}
	return body, true, nil
}

// put hands the program body under action, its output ID the body's sha256, as cmd/go names a body it puts.
func (client *verdictCacheClient) put(action [sha256.Size]byte, body []byte) error {
	if !client.knows("put") {
		return errors.New("its hello names no put")
	}
	output := sha256.Sum256(body)
	response, sendError := client.send(verdictCacheRequest{Command: "put", ActionId: action[:],
		OutputId: output[:]}, body)
	if sendError == nil && response.DiskPath == "" {
		return errors.New("its put named no file")
	}
	return sendError
}

// stop sends close when the program knows it and the stream is still in step, closes its input, and reads its output
// to its end within verdictCacheExchangeWait, then waits for it. A program whose output hasn't ended by then is left
// to end with the job, never waited for and never signalled, and said; one that ended failing is said too.
func (client *verdictCacheClient) stop() error {
	var stopError error
	if client.broken == nil && client.knows("close") {
		// A program may end without answering its close, as cmd/go allows, so an ended output is no failure here.
		if _, sendError := client.send(verdictCacheRequest{Command: "close"}, nil); sendError != nil &&
			!errors.Is(sendError, errorVerdictCacheEnded) {
			stopError = fmt.Errorf("its close: %w", sendError)
		}
	}
	stopError = errors.Join(stopError, client.input.Close())
	drainError := client.output.SetReadDeadline(time.Now().Add(verdictCacheExchangeWait))
	if drainError == nil {
		_, drainError = io.Copy(io.Discard, client.output)
	}
	stopError = errors.Join(stopError, client.output.Close())
	if drainError != nil {
		return errors.Join(stopError, fmt.Errorf("its output didn't end within %s of its input closing, so it is "+
			"left to end with the job: %w", verdictCacheExchangeWait, drainError))
	}
	if waitError := client.process.Wait(); waitError != nil {
		stopError = errors.Join(stopError, fmt.Errorf("it ended %w", waitError))
	}
	return stopError
}
