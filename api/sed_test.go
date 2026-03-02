package api_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/fredbi/ripsed/api"
)

func TestParse(t *testing.T) {
	e, err := api.Parse(`s/hello/world/g`)
	if err != nil {
		t.Fatal(err)
	}
	if e == nil {
		t.Fatal("expected non-nil Engine")
	}
}

func TestParseInvalid(t *testing.T) {
	_, err := api.Parse(`s/unterminated`)
	if err == nil {
		t.Fatal("expected compile error, got nil")
	}
}

func TestMustParse(t *testing.T) {
	e := api.MustParse(`s/hello/world/g`)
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
	api.MustParse(`s/unterminated`)
}

func TestEngineRun(t *testing.T) {
	e := api.MustParse(`s/hello/world/`)

	var out bytes.Buffer
	if err := e.Run(strings.NewReader("hello\n"), &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "world\n" {
		t.Errorf("got %q, want %q", got, "world\n")
	}
}

func TestEngineRunMultipleTimes(t *testing.T) {
	e := api.MustParse(`s/a/b/`)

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
	e := api.MustParse(`s/a/b/p`)

	var out bytes.Buffer
	if err := e.Run(strings.NewReader("a\nc\n"), &out, api.Quiet()); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "b\n" {
		t.Errorf("got %q, want %q", got, "b\n")
	}
}

func TestEngineComment(t *testing.T) {
	e := api.MustParse(`s/hello/world/g`)

	var out bytes.Buffer
	if err := e.Comment(&out); err != nil {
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

func TestComment(t *testing.T) {
	var out bytes.Buffer
	err := api.Comment(`s/hello/world/g`, &out)
	if err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "substitute") {
		t.Errorf("expected annotated output containing 'substitute', got %q", got)
	}
}

func TestCommentInvalidScript(t *testing.T) {
	var out bytes.Buffer
	err := api.Comment(`s/unterminated`, &out)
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
