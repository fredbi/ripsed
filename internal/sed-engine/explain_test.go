package engine

import (
	"bytes"
	"strings"
	"testing"
)

func TestExplainSimpleSubstitute(t *testing.T) {
	prog, err := Compile(`s/foo/bar/g`)
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := Explain(prog, &buf); err != nil {
		t.Fatal(err)
	}

	got := buf.String()
	assertContains(t, got, `s/foo/bar/g`)
	assertContains(t, got, `substitute: replace /foo/ with "bar", globally`)
	assertContains(t, got, `# (implicit:`)
}

func TestExplainReverseIdiom(t *testing.T) {
	// Classic line-reversal: 1!G;h;$!d
	prog, err := Compile(`1!G;h;$!d`)
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := Explain(prog, &buf); err != nil {
		t.Fatal(err)
	}

	got := buf.String()
	assertContains(t, got, `1! G`)
	assertContains(t, got, `append hold space`)
	assertContains(t, got, `h`)
	assertContains(t, got, `overwrite hold space`)
	assertContains(t, got, `$! d`)
	assertContains(t, got, `delete pattern space`)

	// d at end suppresses the implicit annotation
	if strings.Contains(got, "# (implicit:") {
		t.Errorf("should not have implicit end annotation after d command")
	}
}

func TestExplainBlockWithAddresses(t *testing.T) {
	prog, err := Compile("/start/,/end/{\ns/a/b/\np\n}")
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := Explain(prog, &buf); err != nil {
		t.Fatal(err)
	}

	got := buf.String()
	assertContains(t, got, `/start/,/end/ {`)
	assertContains(t, got, `begin block`)
	assertContains(t, got, `  s/a/b/`)
	assertContains(t, got, `  p`)
	assertContains(t, got, `}`)
}

func TestExplainHashN(t *testing.T) {
	prog, err := Compile("#n\ns/a/b/p")
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := Explain(prog, &buf); err != nil {
		t.Fatal(err)
	}

	got := buf.String()
	assertContains(t, got, `#n`)
	assertContains(t, got, `suppress auto-print`)
}

func TestExplainQuitWithExitCode(t *testing.T) {
	prog, err := Compile(`q 1`)
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := Explain(prog, &buf); err != nil {
		t.Fatal(err)
	}

	got := buf.String()
	assertContains(t, got, `q 1`)
	assertContains(t, got, `quit with exit code 1`)
}

func TestExplainBranchAndLabel(t *testing.T) {
	prog, err := Compile(":loop\ns/a/b/\nt loop\np")
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := Explain(prog, &buf); err != nil {
		t.Fatal(err)
	}

	got := buf.String()
	assertContains(t, got, `:loop`)
	assertContains(t, got, `label "loop"`)
	assertContains(t, got, `t loop`)
	assertContains(t, got, `if last s/// succeeded, jump to :loop`)
}

func assertContains(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("output does not contain %q\ngot:\n%s", want, got)
	}
}
