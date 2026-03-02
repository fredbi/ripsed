package api_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/fredbi/ripsed/api"
)

func TestExplain(t *testing.T) {
	var out bytes.Buffer
	err := api.Explain(`s/hello/world/g`, &out)
	if err != nil {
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

func TestExplainInvalidScript(t *testing.T) {
	var out bytes.Buffer
	err := api.Explain(`s/unterminated`, &out)
	if err == nil {
		t.Fatal("expected compile error, got nil")
	}
}

func TestRunSubstitution(t *testing.T) {
	var out bytes.Buffer
	err := api.Run(`s/hello/world/`, strings.NewReader("hello\n"), &out)
	if err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "world\n" {
		t.Errorf("got %q, want %q", got, "world\n")
	}
}

func TestRunQuietOption(t *testing.T) {
	var out bytes.Buffer
	err := api.Run(`s/a/b/p`, strings.NewReader("a\nc\n"), &out, api.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	// With quiet mode, only explicitly printed lines appear.
	// "a" matches and is printed by p; "c" does not match and is suppressed.
	if got := out.String(); got != "b\n" {
		t.Errorf("got %q, want %q", got, "b\n")
	}
}

func TestRunHashN(t *testing.T) {
	var out bytes.Buffer
	err := api.Run("#n\ns/a/b/p", strings.NewReader("a\nc\n"), &out)
	if err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "b\n" {
		t.Errorf("got %q, want %q", got, "b\n")
	}
}

func TestRunCompileError(t *testing.T) {
	var out bytes.Buffer
	err := api.Run(`s/unterminated`, strings.NewReader("x\n"), &out)
	if err == nil {
		t.Fatal("expected compile error, got nil")
	}
}

func TestRunExitError(t *testing.T) {
	var out bytes.Buffer
	err := api.Run(`q 1`, strings.NewReader("hello\n"), &out)
	if err == nil {
		t.Fatal("expected ExitError, got nil")
	}

	var exitErr *api.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("expected *ExitError, got %T: %v", err, err)
	}
	if exitErr.Code != 1 {
		t.Errorf("got exit code %d, want 1", exitErr.Code)
	}
}
