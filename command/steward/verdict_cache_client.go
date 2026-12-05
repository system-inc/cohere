package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
)

// verdictCacheClient is steward's own client of a Go cache program, spoken as cmd/go speaks it
// (cmd/go/internal/cacheprog and cmd/go/internal/cache/prog.go), so the keyed whole tree readers' passes travel
// through the runner's verdict-cache program as a test's result does (#treeshare). The program answers a hello first,
// the commands it knows, then one response a request. A request is a JSON object on a line, and a put's body follows
// on a line of its own after an empty one, as a base64 JSON string. A get's hit names the file holding the body, which
// stays until the close. The client sends one request at a time and reads its answer.
//
// Nothing the program does may hang the job, which holds the merge queue while it runs. Every read and write is
// bounded by a deadline on the client's own end of the pipe, which Go's poller keeps, and by the session's one deadline
// besides, so slow answers add up to no more than the session's bound however many readers ask. A hit's file is read
// only when it is a regular file of the size the hit said, within the bound on a body, so a FIFO, a link or a huge
// file is refused before it is opened. The program is stopped by sending close, closing its input and reading its
// output to its end, each bounded, then waiting for it with a bound; one that hasn't ended by then is killed by the
// pid its own start returned, the one process the client may signal, and is otherwise left. None of it starts a
// goroutine of the package's own: a goroutine here would be a site the -race list's census must claim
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
	waits   verdictCacheWaits
	// deadline is the session's end, from the program's start, past which nothing more is asked.
	deadline time.Time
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

// verdictCacheWaits are the bounds on a session with the program, each 0 for its default, which a test shortens:
// session the whole session's, from the program's start, the hello within it; exchange each request's writing and its
// answer; and stop each of the program's output ending after its input closed, its exit after that, and its exit
// after it is killed.
type verdictCacheWaits struct {
	session  time.Duration
	exchange time.Duration
	stop     time.Duration
}

// The waits' defaults. cmd/go's own gets of the program take milliseconds, and a pass only saves a reader's run, so a
// session that takes longer than a few seconds is a program gone wrong, and the readers simply run.
const (
	verdictCacheSessionWait  = 30 * time.Second
	verdictCacheExchangeWait = 10 * time.Second
	verdictCacheStopWait     = 10 * time.Second
)

// verdictCacheWaitsOrDefaults is waits with each bound left 0 at its default.
func verdictCacheWaitsOrDefaults(waits verdictCacheWaits) verdictCacheWaits {
	if waits.session <= 0 {
		waits.session = verdictCacheSessionWait
	}
	if waits.exchange <= 0 {
		waits.exchange = verdictCacheExchangeWait
	}
	if waits.stop <= 0 {
		waits.stop = verdictCacheStopWait
	}
	return waits
}

// startVerdictCache starts the program commandLine names, its words split on spaces as the runner's form holds no
// quoting (runnerVerdictCacheForm), its standard error the job's own as cmd/go hands it, and reads its hello within the
// session's bound of waits. A program that doesn't start, or whose hello knows no command, is an error, and a started
// one is stopped before it returns.
func startVerdictCache(commandLine string, waits verdictCacheWaits) (*verdictCacheClient, error) {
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
	bounds := verdictCacheWaitsOrDefaults(waits)
	client := &verdictCacheClient{process: exec.Command(words[0], words[1:]...), input: inputWrite,
		output: outputRead, decoder: json.NewDecoder(outputRead), waits: bounds,
		deadline: time.Now().Add(bounds.session)}
	client.process.Stdin, client.process.Stdout, client.process.Stderr = inputRead, outputWrite, os.Stderr
	startError := client.process.Start()
	// The program's ends are its own once it started, and closed here either way, so its output ends when it does.
	childEnds := errors.Join(inputRead.Close(), outputWrite.Close())
	if startError != nil {
		return nil, errors.Join(startError, childEnds, inputWrite.Close(), outputRead.Close())
	}
	hello, helloError := client.receive(0, bounds.session)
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

// bounded is when an exchange waiting wait must end: wait from now, or the session's deadline when that is sooner,
// and whether the session's deadline is the one that holds.
func (client *verdictCacheClient) bounded(wait time.Duration) (time.Time, bool) {
	if exchange := time.Now().Add(wait); exchange.Before(client.deadline) {
		return exchange, false
	}
	return client.deadline, true
}

// receive is the program's response to the request numbered id, read within wait and the session's deadline. A
// response to another request, an error the program answered, its output ending, or no answer in time is an error,
// and all but the program's answered error leave the client broken, as the stream can no longer be read in step.
func (client *verdictCacheClient) receive(id int64, wait time.Duration) (verdictCacheResponse, error) {
	deadline, sessions := client.bounded(wait)
	if deadlineError := client.output.SetReadDeadline(deadline); deadlineError != nil {
		client.broken = fmt.Errorf("bounding the wait for its answer: %w", deadlineError)
		return verdictCacheResponse{}, client.broken
	}
	var response verdictCacheResponse
	decodeError := client.decoder.Decode(&response)
	switch {
	case errors.Is(decodeError, os.ErrDeadlineExceeded) && sessions:
		client.broken = fmt.Errorf("the session's %s ran out", client.waits.session)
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

// send writes request, and body after it when there is one, within the exchange's bound and the session's deadline,
// and returns the program's response.
func (client *verdictCacheClient) send(request verdictCacheRequest, body []byte) (verdictCacheResponse, error) {
	if client.broken != nil {
		return verdictCacheResponse{}, client.broken
	}
	if !time.Now().Before(client.deadline) {
		client.broken = fmt.Errorf("the session's %s ran out", client.waits.session)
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
	deadline, _ := client.bounded(client.waits.exchange)
	writeError := client.input.SetWriteDeadline(deadline)
	if writeError == nil {
		_, writeError = client.input.Write(written)
	}
	if writeError != nil {
		client.broken = fmt.Errorf("writing to it: %w", writeError)
		return verdictCacheResponse{}, client.broken
	}
	return client.receive(request.Id, client.waits.exchange)
}

// get is the body the program keeps under action, or nil with found false on a miss. A hit is read only from a regular
// file, never a link, a FIFO or a device, of exactly the size it said, no more than most bytes, and whose bytes
// digest to its output ID, the sha256 a put names its body by; anything else is an error, so a torn, stray or endless
// file is never read as a body, and a FIFO is never opened.
func (client *verdictCacheClient) get(action [sha256.Size]byte, most int64) ([]byte, bool, error) {
	if !client.knows("get") {
		return nil, false, errors.New("its hello names no get")
	}
	response, sendError := client.send(verdictCacheRequest{Command: "get", ActionId: action[:]}, nil)
	if sendError != nil || response.Miss {
		return nil, false, sendError
	}
	if response.Size < 0 || response.Size > most {
		return nil, false, fmt.Errorf("its body is %d bytes, past the %d a body may be", response.Size, most)
	}
	if response.DiskPath == "" {
		return nil, false, errors.New("its hit named no file")
	}
	body, readError := readHitFile(response.DiskPath, response.Size)
	if readError != nil {
		return nil, false, readError
	}
	if digest := sha256.Sum256(body); !bytes.Equal(digest[:], response.OutputId) {
		return nil, false, fmt.Errorf("its file %s doesn't digest to its output ID", response.DiskPath)
	}
	return body, true, nil
}

// readHitFile is the size bytes of the regular file at path, read no further. The path is held to a regular file of
// that size before it is opened, so a link, a FIFO or a device is never opened and a larger file never read, and the
// file opened is held to it again, so one put in its place between is refused too. It is opened without blocking, so
// even a FIFO slipped in between can't hold the open, and a regular file's read ends with its bytes.
func readHitFile(path string, size int64) ([]byte, error) {
	information, statError := os.Lstat(path)
	if statError != nil {
		return nil, statError
	}
	if heldError := heldToHitFile(path, information, size); heldError != nil {
		return nil, heldError
	}
	file, openError := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if openError != nil {
		return nil, openError
	}
	// Ignored: the file is only read, so its close has nothing left to lose.
	defer func() { _ = file.Close() }()
	opened, openedError := file.Stat()
	if openedError != nil {
		return nil, openedError
	}
	if heldError := heldToHitFile(path, opened, size); heldError != nil {
		return nil, heldError
	}
	body, readError := io.ReadAll(io.LimitReader(file, size+1))
	if readError != nil {
		return nil, readError
	}
	if int64(len(body)) != size {
		return nil, fmt.Errorf("its file %s held %d bytes, not the %d its hit said", path, len(body), size)
	}
	return body, nil
}

// heldToHitFile is why the file at path, as information says it, is no hit's file of size bytes, or nil when it is
// one: a regular file of exactly that size.
func heldToHitFile(path string, information fs.FileInfo, size int64) error {
	if !information.Mode().IsRegular() {
		return fmt.Errorf("its file %s is no regular file, but %s", path, information.Mode().Type())
	}
	if information.Size() != size {
		return fmt.Errorf("its file %s is %d bytes, not the %d its hit said", path, information.Size(), size)
	}
	return nil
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

// stop sends close when the program knows it and the stream is still in step, closes its input, reads its output to
// its end within the stop bound, and waits within that bound again for it to end. A program that hasn't ended by then
// is killed by the pid its own start returned, and waited for once more; one still running after that is left, and
// said. However the program misbehaves, stop returns within about three stop bounds and an exchange.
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
	drainError := client.output.SetReadDeadline(time.Now().Add(client.waits.stop))
	if drainError == nil {
		_, drainError = io.Copy(io.Discard, client.output)
	}
	stopError = errors.Join(stopError, client.output.Close())
	if drainError != nil {
		stopError = errors.Join(stopError, fmt.Errorf("its output didn't end within %s of its input closing: %w",
			client.waits.stop, drainError))
	}
	ended, endedError := endedWithin(client.process.Process, client.waits.stop)
	if ended {
		return errors.Join(stopError, endedError)
	}
	stopError = errors.Join(stopError, endedError)
	killError := killStarted(client.process.Process)
	ended, endedError = endedWithin(client.process.Process, client.waits.stop)
	switch {
	case killError != nil:
		return errors.Join(stopError, fmt.Errorf("it hadn't ended within %s of its input closing, and couldn't be "+
			"killed by its pid %d, so it is left: %w", client.waits.stop, client.process.Process.Pid, killError))
	case !ended:
		return errors.Join(stopError, endedError, fmt.Errorf("it hadn't ended within %s of its input closing, was "+
			"killed by its pid %d, and is still left", client.waits.stop, client.process.Process.Pid))
	}
	return errors.Join(stopError, fmt.Errorf("it hadn't ended within %s of its input closing, so it was killed by "+
		"its pid %d", client.waits.stop, client.process.Process.Pid))
}

// killStarted kills process, one the client started, by the pid its own start returned and nothing else: never a
// group, and never a pid at or below 1, which names no one process.
func killStarted(process *os.Process) error {
	if process == nil || process.Pid <= 1 {
		return errors.New("its pid names no one process, so it is never signalled")
	}
	return process.Kill()
}
