package scrubworker

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"

	"github.com/vamsi020/the-agora/internal/scrub"
)

func TestReadFrame(t *testing.T) {
	valid := framed([]byte("valid"))
	zero := framed(nil)
	tests := []struct {
		name    string
		input   []byte
		want    []byte
		wantErr bool
	}{
		{name: "valid", input: valid, want: []byte("valid")},
		{name: "empty", input: zero, want: []byte{}},
		{name: "truncated length", input: []byte{0, 0, 0}, wantErr: true},
		{name: "malformed length", input: []byte{0xff, 0xff, 0xff, 0xff}, wantErr: true},
		{name: "truncated payload", input: []byte{0, 0, 0, 3, 'a'}, wantErr: true},
		{name: "trailing after payload", input: append(framed([]byte("x")), 'y'), wantErr: true},
		{name: "exact input bound", input: framed(bytes.Repeat([]byte{'x'}, 4*scrub.MaxInputCodePoints)), want: bytes.Repeat([]byte{'x'}, 4*scrub.MaxInputCodePoints)},
		{name: "oversized input", input: lengthPrefix(4*scrub.MaxInputCodePoints + 1), wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := readFrame(bytes.NewReader(test.input))
			if test.wantErr {
				if err == nil {
					t.Fatalf("readFrame accepted %x", test.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("readFrame: %v", err)
			}
			if !bytes.Equal(got, test.want) {
				t.Fatalf("readFrame = %x, want %x", got, test.want)
			}
		})
	}
}

func TestWriteFrameAcceptsExactMaximum(t *testing.T) {
	payload := bytes.Repeat([]byte{'x'}, 4*scrub.MaxOutputCodePoints)
	var output bytes.Buffer
	if err := writeFrame(&output, payload); err != nil {
		t.Fatalf("writeFrame exact maximum: %v", err)
	}
	if want := framed(payload); !bytes.Equal(output.Bytes(), want) {
		t.Fatal("exact-maximum frame changed")
	}
}

func TestWriteFrameHandlesShortWrites(t *testing.T) {
	writer := &shortWriter{limit: 2}
	payload := []byte("write every byte")
	if err := writeFrame(writer, payload); err != nil {
		t.Fatalf("writeFrame: %v", err)
	}
	if want := framed(payload); !bytes.Equal(writer.Bytes(), want) {
		t.Fatalf("writeFrame = %x, want %x", writer.Bytes(), want)
	}
}

func TestWriteFrameEmpty(t *testing.T) {
	writer := &shortWriter{limit: 1}
	if err := writeFrame(writer, nil); err != nil {
		t.Fatalf("writeFrame: %v", err)
	}
	if want := framed(nil); !bytes.Equal(writer.Bytes(), want) {
		t.Fatalf("writeFrame = %x, want %x", writer.Bytes(), want)
	}
}

func TestWriteFrameRejectsOversized(t *testing.T) {
	payload := bytes.Repeat([]byte{'x'}, 4*scrub.MaxOutputCodePoints+1)
	writer := &shortWriter{limit: 1}
	if err := writeFrame(writer, payload); err == nil {
		t.Fatal("writeFrame accepted oversized payload")
	}
	if writer.Len() != 0 {
		t.Fatal("writeFrame wrote bytes before rejecting oversized payload")
	}
}

func TestWriteFullRejectsZeroProgress(t *testing.T) {
	err := writeFull(zeroWriter{}, []byte("x"))
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("writeFull = %v, want %v", err, io.ErrShortWrite)
	}
}

func framed(payload []byte) []byte {
	frame := make([]byte, 4+len(payload))
	binary.BigEndian.PutUint32(frame, uint32(len(payload)))
	copy(frame[4:], payload)
	return frame
}

func lengthPrefix(size int) []byte {
	frame := make([]byte, 4)
	binary.BigEndian.PutUint32(frame, uint32(size))
	return frame
}

type shortWriter struct {
	bytes.Buffer
	limit int
}

func (writer *shortWriter) Write(payload []byte) (int, error) {
	if len(payload) > writer.limit {
		payload = payload[:writer.limit]
	}
	return writer.Buffer.Write(payload)
}

type zeroWriter struct{}

func (zeroWriter) Write([]byte) (int, error) { return 0, nil }
