package harness

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestRelayTurnsChildOutputIntoComponentLogLines(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 5000)
	near := strings.Repeat("b", maxLineBytes+1)
	input := strings.Join([]string{
		`{"level":"error","msg":"provider failed","status":502,"ratio":0.5,"big":1e400,"retry":true,"obj":{"x":1},"component":"spoof","truncated":false,"code":"x"}`,
		`{"level":"debug","msg":"tick"}`,
		`{"level":"trace","msg":"odd level"}`,
		`{"msg":"no level"}`,
		`{"level":"info","msg":"x"} trailing`,
		"plain text\r",
		"",
		"bad \xff byte",
		long,
		near,
		"last without newline",
	}, "\n")
	var out bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{
		Level: slog.LevelDebug,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	}))
	relay(strings.NewReader(input), logger)
	want := []string{
		`level=ERROR msg="provider failed" big=1e400 code=x ratio=0.5 retry=true status=502 component=harness`,
		`level=DEBUG msg=tick component=harness`,
		`level=INFO msg="odd level" component=harness`,
		`level=INFO msg="harness output" line="{\"msg\":\"no level\"}" component=harness`,
		`level=INFO msg="harness output" line="{\"level\":\"info\",\"msg\":\"x\"} trailing" component=harness`,
		`level=INFO msg="harness output" line="plain text" component=harness`,
		"level=INFO msg=\"harness output\" line=\"bad \ufffd byte\" component=harness",
		`level=INFO msg="harness output" line=` + strings.Repeat("a", maxLineBytes) + ` component=harness truncated=true`,
		`level=INFO msg="harness output" line=` + strings.Repeat("b", maxLineBytes) + ` component=harness truncated=true`,
		`level=INFO msg="harness output" line="last without newline" component=harness`,
	}
	got := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(got) != len(want) {
		t.Fatalf("%d lines, want %d:\n%s", len(got), len(want), out.String())
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d:\n got %.200s\nwant %.200s", i, got[i], want[i])
		}
	}
}
