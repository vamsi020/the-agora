// Package scrub provides deterministic, local privacy normalization and PII replacement.
// It deliberately has no network or persistence dependencies so 004-5 can fail closed
// before opening a storage transaction.
package scrub

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const DefaultTimeout = 250 * time.Millisecond

var newWorkerCommand = func(ctx context.Context, executable string) *exec.Cmd {
	return exec.CommandContext(ctx, executable)
}
var configureWorkerInputPipe = func(*os.File) {}

// Category fixes replacement order for equal-length overlapping recognizer spans.
type Category uint8

const (
	Email Category = iota
	URL
	IP
	Phone
	Address
	Person
)

var placeholders = [...]string{"[EMAIL]", "[URL]", "[IP]", "[PHONE]", "[ADDRESS]", "[PERSON]"}

// Match is a half-open byte span in normalized input text.
type Match struct {
	Start, End int
	Category   Category
}

// Recognizer is private: recognizers are built-in, finite, local algorithms.
// Keeping this interface unexported prevents production callers from injecting
// code that cannot be preempted.
type recognizer interface {
	Recognize(context.Context, string) ([]Match, error)
}

// Process normalizes and scrubs text in an isolated worker process. The child is
// killed on the 250 ms deadline, so neither scheduler delay nor a stuck worker can
// exceed the caller's bound. Raw text crosses only an in-memory pipe and the worker
// is never reused after a request. A caller deadline may shorten the bound.
func Process(parent context.Context, text string) (string, error) {
	normalized, err := Normalize(text)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(parent, DefaultTimeout)
	defer cancel()
	executable, err := os.Executable()
	if err != nil {
		return "", ErrUnavailable
	}
	stdinRead, stdin, err := os.Pipe()
	if err != nil {
		return "", ErrUnavailable
	}
	stdout, stdoutWrite, err := os.Pipe()
	if err != nil {
		_ = stdinRead.Close()
		_ = stdin.Close()
		return "", ErrUnavailable
	}
	configureWorkerInputPipe(stdin)
	command := newWorkerCommand(ctx, executable)
	command.Env = append(os.Environ(), "AGORA_SCRUB_WORKER=1")
	command.Stdin, command.Stdout, command.Stderr = stdinRead, stdoutWrite, io.Discard
	if err := command.Start(); err != nil {
		closePipePair(stdinRead, stdin)
		closePipePair(stdout, stdoutWrite)
		return "", ErrUnavailable
	}
	_ = stdinRead.Close()
	_ = stdoutWrite.Close()

	frame := make([]byte, 4+len(normalized))
	defer clear(frame)
	binary.BigEndian.PutUint32(frame, uint32(len(normalized)))
	copy(frame[4:], normalized)

	written := make(chan error, 1)
	go func() {
		written <- writeFull(stdin, frame)
		_ = stdin.Close()
	}()
	output := make(chan processOutput, 1)
	go func() {
		payload, readErr := readResultFrame(stdout)
		output <- processOutput{payload: payload, err: readErr}
	}()
	waited := make(chan error, 1)
	go func() { waited <- command.Wait() }()

	var writeErr, readResultErr, waitErr error
	var outputValue string
	writeDone, readDone, waitDone := false, false, false
	for !writeDone || !readDone || !waitDone {
		select {
		case writeErr = <-written:
			writeDone = true
			written = nil
		case item := <-output:
			readResultErr, readDone = item.err, true
			if readResultErr == nil {
				value := item.payload
				defer clear(value)
				output = nil
				if len(value) == 0 || utf8.RuneCount(value) > MaxOutputCodePoints {
					readResultErr = ErrUnavailable
				}
				// Retain the successful value until Wait confirms the child exited.
				outputValue = string(value)
			}
		case waitErr = <-waited:
			waitDone = true
			waited = nil
		case <-ctx.Done():
			_ = stdin.Close()
			_ = stdout.Close()
			cancel()
			// CommandContext performs SIGKILL. Pipe closure releases both I/O
			// goroutines; Wait remains the sole reaper. Do not return until all
			// goroutines have completed so neither can retain the request frame.
			for !writeDone || !readDone || !waitDone {
				select {
				case <-written:
					writeDone = true
					written = nil
				case <-output:
					readDone = true
					output = nil
				case <-waited:
					waitDone = true
					waited = nil
				}
			}
			return "", ErrUnavailable
		}
	}
	if writeErr != nil || readResultErr != nil || waitErr != nil || ctx.Err() != nil || outputValue == "" {
		return "", ErrUnavailable
	}
	return outputValue, nil
}

func closePipePair(first, second *os.File) {
	_ = first.Close()
	_ = second.Close()
}

type processOutput struct {
	payload []byte
	err     error
}

// writeFull handles the legal short-write/zero-nil behavior of io.Writer pipes.
func writeFull(writer io.Writer, payload []byte) error {
	for len(payload) != 0 {
		written, err := writer.Write(payload)
		if written > 0 {
			payload = payload[written:]
		}
		if err != nil {
			return err
		}
		if written == 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}

func readResultFrame(reader io.Reader) ([]byte, error) {
	var size uint32
	if err := binary.Read(reader, binary.BigEndian, &size); err != nil {
		return nil, err
	}
	if size == 0 || size > 4*MaxOutputCodePoints {
		return nil, ErrUnavailable
	}
	payload := make([]byte, int(size))
	if _, err := io.ReadFull(reader, payload); err != nil {
		return nil, err
	}
	var trailing [1]byte
	written, err := reader.Read(trailing[:])
	if written != 0 || err != io.EOF {
		return nil, ErrUnavailable
	}
	return payload, nil
}

// ProcessInProcess is reserved for the isolated worker. Public callers must use
// Process so the operating system, rather than recognizer cooperation, enforces
// the deadline.
func ProcessInProcess(parent context.Context, text string) (result string, err error) {
	ctx, cancel := context.WithTimeout(parent, DefaultTimeout)
	defer cancel()
	normalized, err := Normalize(text)
	if err != nil {
		return "", err
	}
	defer func() {
		if recover() != nil {
			result, err = "", fmt.Errorf("%w: panic", ErrUnavailable)
		}
	}()
	matches := make([]Match, 0)
	for _, item := range []recognizer{contactRecognizer{}, dictionaryRecognizer{}} {
		found, recognizeErr := item.Recognize(ctx, normalized)
		if recognizeErr != nil {
			return "", fmt.Errorf("%w: recognizer", ErrUnavailable)
		}
		if err := ctx.Err(); err != nil {
			return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
		for _, match := range found {
			if err := validateMatch(match, normalized); err != nil {
				return "", err
			}
			matches = append(matches, match)
		}
	}
	result = replaceMatches(normalized, matches)
	if result == "" {
		return "", ErrOutputTooLarge
	}
	return result, nil
}

func validateMatch(match Match, text string) error {
	if match.Category < Email || match.Category > Person || match.Start < 0 || match.End <= match.Start || match.End > len(text) || !utf8.ValidString(text[match.Start:match.End]) {
		return ErrUnavailable
	}
	return nil
}

func replaceMatches(text string, matches []Match) (result string) {
	// Sort globally so a containing span wins regardless of recognizer execution order.
	sort.SliceStable(matches, func(i, j int) bool {
		left, right := matches[i], matches[j]
		if left.End-left.Start != right.End-right.Start {
			return left.End-left.Start > right.End-right.Start
		}
		if left.Start != right.Start {
			return left.Start < right.Start
		}
		return left.Category < right.Category
	})
	selected := make([]Match, 0, len(matches))
	for _, candidate := range matches {
		overlaps := false
		for _, accepted := range selected {
			if candidate.Start < accepted.End && candidate.End > accepted.Start {
				overlaps = true
				break
			}
		}
		if !overlaps {
			selected = append(selected, candidate)
		}
	}
	sort.Slice(selected, func(i, j int) bool { return selected[i].Start < selected[j].Start })
	var out strings.Builder
	cursor := 0
	for _, match := range selected {
		out.WriteString(text[cursor:match.Start])
		out.WriteString(placeholders[match.Category])
		cursor = match.End
	}
	out.WriteString(text[cursor:])
	result = out.String()
	if utf8.RuneCountInString(result) > MaxOutputCodePoints {
		return ""
	}
	return result
}
