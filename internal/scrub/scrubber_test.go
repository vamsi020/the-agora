package scrub

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

const scrubHelperEnvironment = "AGORA_SCRUB_TEST_HELPER"

func TestScrubProcessHelper(t *testing.T) {
	mode := os.Getenv(scrubHelperEnvironment)
	if mode == "" {
		return
	}
	switch mode {
	case "block":
		if pidFile := os.Getenv("AGORA_SCRUB_TEST_PID_FILE"); pidFile != "" {
			_ = os.WriteFile(pidFile, []byte(strconv.Itoa(os.Getpid())), 0o600)
		}
		for {
			time.Sleep(time.Hour)
		}
	case "short":
		_, _ = os.Stdout.Write([]byte{0, 0, 0, 5, 'x'})
	case "trailing":
		_, _ = os.Stdout.Write([]byte{0, 0, 0, 1, 'x', 'y'})
	case "oversized":
		_ = binary.Write(os.Stdout, binary.BigEndian, uint32(4*MaxOutputCodePoints+1))
	case "malformed":
		_, _ = os.Stdout.Write([]byte{0})
	}
	os.Exit(0)
}

type fixture struct {
	Normalization []struct {
		Name       string `json:"name"`
		Input      string `json:"input"`
		Normalized string `json:"normalized"`
		CodePoints int    `json:"code_points"`
		Accepted   bool   `json:"accepted"`
	} `json:"normalization_vectors"`
	Canaries       []vector `json:"canaries"`
	FalsePositives []vector `json:"false_positives"`
}
type vector struct{ Name, Input, Expected string }

func loadFixture(t *testing.T) fixture {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate test")
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "testdata", "fixtures", "scrubbing.json"))
	if err != nil {
		t.Fatal(err)
	}
	var result fixture
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestNormalizationFixture(t *testing.T) {
	for _, item := range loadFixture(t).Normalization {
		t.Run(item.Name, func(t *testing.T) {
			input := item.Input
			if item.CodePoints > 0 {
				input = strings.Repeat("a", item.CodePoints)
			}
			got, err := Normalize(input)
			if item.Accepted || item.Normalized != "" {
				if err != nil {
					t.Fatalf("Normalize: %v", err)
				}
			} else if err == nil {
				t.Fatal("Normalize accepted invalid input")
			}
			if item.Normalized != "" && got != item.Normalized {
				t.Fatalf("got %q want %q", got, item.Normalized)
			}
		})
	}
}

func TestNormalizationRejectsControlsAndInvalidUTF8(t *testing.T) {
	for _, input := range []string{"x\x00y", "x\x01y", "x\u007fy", string([]byte{0xff})} {
		if _, err := Normalize(input); !errors.Is(err, ErrInvalidText) {
			t.Fatalf("%q: %v", input, err)
		}
	}
	if got, err := Normalize("x\ty\n"); err != nil || got != "x\ty" {
		t.Fatalf("allowed controls: %q, %v", got, err)
	}
}

func TestSyntheticScrubbingFixture(t *testing.T) {
	fixture := loadFixture(t)
	vectors := append(fixture.Canaries, fixture.FalsePositives...)
	for _, item := range vectors {
		t.Run(item.Name, func(t *testing.T) {
			got, err := ProcessInProcess(context.Background(), item.Input)
			if err != nil {
				t.Fatal(err)
			}
			if got != item.Expected {
				t.Fatalf("got %q want %q", got, item.Expected)
			}
		})
	}
}

func TestInternationalContacts(t *testing.T) {
	cases := map[string]string{
		"müller@例子.测试":         "[EMAIL]",
		"https://例子.测试/路径?q=1": "[URL]",
		"2001:db8::1":          "[IP]",
		"+81 90 1234 5678":     "[PHONE]",
	}
	for input, expected := range cases {
		got, err := ProcessInProcess(context.Background(), input)
		if err != nil || got != expected {
			t.Fatalf("%q = %q, %v", input, got, err)
		}
	}
}

func TestOverlappingMatchSelection(t *testing.T) {
	text := "abcdefghij"
	for _, test := range []struct {
		matches []Match
		want    string
	}{
		{[]Match{{Start: 0, End: 10, Category: Person}, {Start: 2, End: 8, Category: Email}}, "[PERSON]"},
		{[]Match{{Start: 2, End: 8, Category: Person}, {Start: 2, End: 8, Category: Email}}, "ab[EMAIL]ij"},
		{[]Match{{Start: 0, End: 6, Category: Phone}, {Start: 4, End: 10, Category: Email}}, "[PHONE]ghij"},
		{[]Match{{Start: 2, End: 8, Category: Person}, {Start: 2, End: 8, Category: Address}}, "ab[ADDRESS]ij"},
	} {
		if got := replaceMatches(text, test.matches); got != test.want {
			t.Fatalf("matches %v = %q want %q", test.matches, got, test.want)
		}
	}
}

func TestProcessFailsClosedWhenWorkerUnavailable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if result, err := Process(ctx, "valid"); result != "" || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("cancel: %q %v", result, err)
	}
}

func TestOutputLimit(t *testing.T) {
	matches := make([]Match, 1200)
	input := strings.Repeat("a", 1200)
	for i := range matches {
		matches[i] = Match{Start: i, End: i + 1, Category: Address}
	}
	if got := replaceMatches(input, matches); got != "" {
		t.Fatalf("oversize returned %d code points", utf8.RuneCountInString(got))
	}
}

func TestDeadlineDefaultIs250Milliseconds(t *testing.T) {
	if DefaultTimeout != 250*time.Millisecond {
		t.Fatal(DefaultTimeout)
	}
}

func TestProtocolRejectsMalformedFrames(t *testing.T) {
	for _, test := range []struct {
		name   string
		input  []byte
		wantOK bool
	}{
		{"valid", frameBytes("ok"), true},
		{"short-header", []byte{0, 0}, false},
		{"short-payload", []byte{0, 0, 0, 2, 'x'}, false},
		{"zero", []byte{0, 0, 0, 0}, false},
		{"trailing", append(frameBytes("x"), 'y'), false},
		{"oversized", []byte{0, 0, 0x7d, 1}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := readResultFrame(bytes.NewReader(test.input))
			if test.wantOK && (err != nil || string(got) != "ok") {
				t.Fatalf("valid frame: %q %v", got, err)
			}
			if !test.wantOK && err == nil {
				t.Fatalf("accepted invalid frame %x", test.input)
			}
		})
	}
}

func frameBytes(value string) []byte {
	frame := make([]byte, 4+len(value))
	binary.BigEndian.PutUint32(frame, uint32(len(value)))
	copy(frame[4:], value)
	return frame
}

type partialWriter struct {
	limit int
	bytes.Buffer
}

func (w *partialWriter) Write(p []byte) (int, error) {
	if len(p) > w.limit {
		p = p[:w.limit]
	}
	return w.Buffer.Write(p)
}
func TestWriteFullRetriesShortWrites(t *testing.T) {
	writer := &partialWriter{limit: 2}
	if err := writeFull(writer, []byte("abcdef")); err != nil || writer.String() != "abcdef" {
		t.Fatalf("writeFull = %q, %v", writer.String(), err)
	}
}

var _ io.Writer = (*partialWriter)(nil)

func TestProcessRejectsMalformedWorkerOutput(t *testing.T) {
	oldCommand := newWorkerCommand
	defer func() { newWorkerCommand = oldCommand }()
	for _, mode := range []string{"short", "trailing", "oversized", "malformed"} {
		t.Run(mode, func(t *testing.T) {
			newWorkerCommand = func(ctx context.Context, executable string) *exec.Cmd {
				command := exec.CommandContext(ctx, executable, "-test.run=TestScrubProcessHelper")
				command.Env = append(os.Environ(), scrubHelperEnvironment+"="+mode)
				return command
			}
			result, err := Process(context.Background(), "valid")
			if result != "" || !errors.Is(err, ErrUnavailable) {
				t.Fatalf("mode %s = %q, %v", mode, result, err)
			}
		})
	}
}

func TestProcessHardDeadlineWhenChildNeverReadsStdin(t *testing.T) {
	oldCommand := newWorkerCommand
	oldPipeConfig := configureWorkerInputPipe
	configureWorkerInputPipe = func(pipe *os.File) {
		const fSetPipeSize = 1031 // Linux F_SETPIPE_SZ; supported by the CI host.
		if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, pipe.Fd(), fSetPipeSize, 1024); errno != 0 {
			t.Fatalf("reduce stdin pipe capacity: %v", errno)
		}
	}
	t.Cleanup(func() { configureWorkerInputPipe = oldPipeConfig })
	markerRead, markerWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer markerRead.Close()
	defer markerWrite.Close()
	newWorkerCommand = func(ctx context.Context, executable string) *exec.Cmd {
		command := exec.CommandContext(ctx, executable, "-test.run=TestScrubProcessHelper")
		command.Env = append(os.Environ(), scrubHelperEnvironment+"=block")
		command.ExtraFiles = []*os.File{markerWrite}
		return command
	}
	t.Cleanup(func() { newWorkerCommand = oldCommand })
	baseline := runtime.NumGoroutine()
	start := time.Now()
	result, err := Process(context.Background(), strings.Repeat("x", MaxInputCodePoints))
	elapsed := time.Since(start)
	if result != "" || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("blocked worker = %q, %v", result, err)
	}
	if elapsed > 325*time.Millisecond {
		t.Fatalf("hard deadline escaped by tolerance: %s", elapsed)
	}
	// Closing the parent's copy and observing EOF on the inherited-only FD proves
	// this exact child process exited; unlike kill(pid, 0), it cannot match a
	// reused PID.
	if err := markerWrite.Close(); err != nil {
		t.Fatal(err)
	}
	if err := markerRead.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	var one [1]byte
	if n, readErr := markerRead.Read(one[:]); n != 0 || !errors.Is(readErr, io.EOF) {
		t.Fatalf("child marker still open: n=%d err=%v", n, readErr)
	}
	deadline := time.Now().Add(time.Second)
	for runtime.NumGoroutine() > baseline+1 && time.Now().Before(deadline) {
		runtime.GC()
		time.Sleep(time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > baseline+1 {
		t.Fatalf("worker goroutines leaked: before=%d after=%d", baseline, after)
	}
}
