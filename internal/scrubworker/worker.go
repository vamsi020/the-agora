// Package scrubworker is the private process entrypoint for the hard scrubber boundary.
package scrubworker

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"

	"github.com/vamsi020/the-agora/internal/scrub"
)

const Environment = "AGORA_SCRUB_WORKER"

// Run reads one length-prefixed input and writes one length-prefixed result.
// It returns a process exit code without logging sensitive contents.
func Run() int {
	input, err := readFrame(os.Stdin)
	if err != nil {
		return 2
	}
	defer clear(input)
	result, err := scrub.ProcessInProcess(context.Background(), string(input))
	if err != nil {
		return 3
	}
	if err := writeFrame(os.Stdout, []byte(result)); err != nil {
		return 4
	}
	return 0
}

func readFrame(reader io.Reader) ([]byte, error) {
	buffered := bufio.NewReader(reader)
	var size uint32
	if err := binary.Read(buffered, binary.BigEndian, &size); err != nil {
		return nil, err
	}
	// Inputs are already bounded at 2,000 code points. Four bytes per rune is
	// the strict UTF-8 upper bound; reject larger frames before allocating.
	if size > 4*scrub.MaxInputCodePoints {
		return nil, errors.New("frame too large")
	}
	payload := make([]byte, int(size))
	if _, err := io.ReadFull(buffered, payload); err != nil {
		return nil, err
	}
	var trailing [1]byte
	n, err := buffered.Read(trailing[:])
	if n != 0 || err != io.EOF {
		clear(payload)
		return nil, errors.New("trailing input")
	}
	return payload, nil
}

func writeFrame(writer io.Writer, payload []byte) error {
	if len(payload) > 4*scrub.MaxOutputCodePoints {
		return errors.New("result too large")
	}
	frame := make([]byte, 4+len(payload))
	defer clear(frame)
	binary.BigEndian.PutUint32(frame, uint32(len(payload)))
	copy(frame[4:], payload)
	return writeFull(writer, frame)
}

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
