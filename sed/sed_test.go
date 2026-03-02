package sed_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/fredbi/ripsed/sed"
)

func TestParse(t *testing.T) {
	e, err := sed.Parse(`s/hello/world/g`)
	if err != nil {
		t.Fatal(err)
	}
	if e == nil {
		t.Fatal("expected non-nil Engine")
	}
}

func TestParseInvalid(t *testing.T) {
	_, err := sed.Parse(`s/unterminated`)
	if err == nil {
		t.Fatal("expected compile error, got nil")
	}
}

func TestMustParse(t *testing.T) {
	e := sed.MustParse(`s/hello/world/g`)
	if e == nil {
		t.Fatal("expected non-nil Engine")
	}
}

func TestMustParsePanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic, got nil")
		}
	}()
	sed.MustParse(`s/unterminated`)
}

func TestEngineRun(t *testing.T) {
	e := sed.MustParse(`s/hello/world/`)

	var out bytes.Buffer
	if err := e.Run(strings.NewReader("hello\n"), &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "world\n" {
		t.Errorf("got %q, want %q", got, "world\n")
	}
}

func TestEngineRunMultipleTimes(t *testing.T) {
	e := sed.MustParse(`s/a/b/`)

	for i, tc := range []struct {
		input, want string
	}{
		{"a\n", "b\n"},
		{"aa\n", "ba\n"},
		{"c\n", "c\n"},
	} {
		var out bytes.Buffer
		if err := e.Run(strings.NewReader(tc.input), &out); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		if got := out.String(); got != tc.want {
			t.Errorf("run %d: got %q, want %q", i, got, tc.want)
		}
	}
}

func TestEngineRunQuiet(t *testing.T) {
	e := sed.MustParse(`s/a/b/p`)

	var out bytes.Buffer
	if err := e.Run(strings.NewReader("a\nc\n"), &out, sed.Quiet()); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "b\n" {
		t.Errorf("got %q, want %q", got, "b\n")
	}
}

func TestEngineExplain(t *testing.T) {
	e := sed.MustParse(`s/hello/world/g`)

	var out bytes.Buffer
	if err := e.Explain(&out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "substitute") {
		t.Errorf("expected annotated output containing 'substitute', got %q", got)
	}
	if !strings.Contains(got, "globally") {
		t.Errorf("expected annotated output containing 'globally', got %q", got)
	}
}

// Convenience function tests

func TestExplain(t *testing.T) {
	var out bytes.Buffer
	err := sed.Explain(`s/hello/world/g`, &out)
	if err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "substitute") {
		t.Errorf("expected annotated output containing 'substitute', got %q", got)
	}
}

func TestExplainInvalidScript(t *testing.T) {
	var out bytes.Buffer
	err := sed.Explain(`s/unterminated`, &out)
	if err == nil {
		t.Fatal("expected compile error, got nil")
	}
}

func TestRunSubstitution(t *testing.T) {
	var out bytes.Buffer
	err := sed.Run(`s/hello/world/`, strings.NewReader("hello\n"), &out)
	if err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "world\n" {
		t.Errorf("got %q, want %q", got, "world\n")
	}
}

func TestRunQuietOption(t *testing.T) {
	var out bytes.Buffer
	err := sed.Run(`s/a/b/p`, strings.NewReader("a\nc\n"), &out, sed.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "b\n" {
		t.Errorf("got %q, want %q", got, "b\n")
	}
}

func TestRunHashN(t *testing.T) {
	var out bytes.Buffer
	err := sed.Run("#n\ns/a/b/p", strings.NewReader("a\nc\n"), &out)
	if err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "b\n" {
		t.Errorf("got %q, want %q", got, "b\n")
	}
}

func TestRunCompileError(t *testing.T) {
	var out bytes.Buffer
	err := sed.Run(`s/unterminated`, strings.NewReader("x\n"), &out)
	if err == nil {
		t.Fatal("expected compile error, got nil")
	}
}

func TestRunExitCode(t *testing.T) {
	e := sed.MustParse(`q 1`)

	var out bytes.Buffer
	if err := e.Run(strings.NewReader("hello\n"), &out); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code := e.ExitCode(); code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
}

func TestRunExitCodeZeroByDefault(t *testing.T) {
	e := sed.MustParse(`s/a/b/`)

	var out bytes.Buffer
	if err := e.Run(strings.NewReader("a\n"), &out); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code := e.ExitCode(); code != 0 {
		t.Errorf("got exit code %d, want 0", code)
	}
}
