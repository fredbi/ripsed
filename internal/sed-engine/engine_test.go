package engine_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/fredbi/ripsed/internal/sed-engine"
)

func runSed(t *testing.T, script, input string) string {
	t.Helper()

	prog, err := engine.Compile(script)
	if err != nil {
		t.Fatalf("compile %q: %v", script, err)
	}

	var buf bytes.Buffer
	eng := engine.NewEngine(prog, &buf, false)

	if err := eng.Run([]io.Reader{strings.NewReader(input)}); err != nil {
		t.Fatalf("run: %v", err)
	}

	return buf.String()
}

func runSedQuiet(t *testing.T, script, input string) string {
	t.Helper()

	prog, err := engine.Compile(script)
	if err != nil {
		t.Fatalf("compile %q: %v", script, err)
	}

	var buf bytes.Buffer
	eng := engine.NewEngine(prog, &buf, true)

	if err := eng.Run([]io.Reader{strings.NewReader(input)}); err != nil {
		t.Fatalf("run: %v", err)
	}

	return buf.String()
}

func TestSubstituteBasic(t *testing.T) {
	got := runSed(t, `s/world/Go/`, "hello world\n")
	expect := "hello Go\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestSubstituteGlobal(t *testing.T) {
	got := runSed(t, `s/o/0/g`, "foo boo\n")
	expect := "f00 b00\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestSubstituteNthOccurrence(t *testing.T) {
	got := runSed(t, `s/o/0/2`, "foo boo\n")
	expect := "fo0 boo\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestSubstituteBackreference(t *testing.T) {
	got := runSed(t, `s/(hel)(lo)/\2 \1/`, "hello\n")
	expect := "lo hel\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestSubstituteAmpersand(t *testing.T) {
	got := runSed(t, `s/world/[&]/`, "hello world\n")
	expect := "hello [world]\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestSubstituteCaseInsensitive(t *testing.T) {
	got := runSed(t, `s/HELLO/bye/i`, "Hello World\n")
	expect := "bye World\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestDeleteByPattern(t *testing.T) {
	got := runSed(t, `/b/d`, "a\nb\nc\n")
	expect := "a\nc\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestDeleteByLineRange(t *testing.T) {
	got := runSed(t, `2,4d`, "1\n2\n3\n4\n5\n")
	expect := "1\n5\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestPrintWithQuiet(t *testing.T) {
	got := runSedQuiet(t, `/b/p`, "a\nb\nc\n")
	expect := "b\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestNegatedAddress(t *testing.T) {
	got := runSed(t, `1!d`, "a\nb\nc\n")
	expect := "a\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestHoldSpaceReverse(t *testing.T) {
	// Classic sed reverse: 1!G;h;$!d
	script := "1!G;h;$!d"
	got := runSed(t, script, "a\nb\nc\n")
	expect := "c\nb\na\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestExchange(t *testing.T) {
	got := runSed(t, "h;s/a/b/;x", "a\n")
	expect := "a\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestAppendText(t *testing.T) {
	got := runSed(t, "1a after", "first\nsecond\n")
	expect := "first\nafter\nsecond\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestInsertText(t *testing.T) {
	got := runSed(t, "2i before", "first\nsecond\n")
	expect := "first\nbefore\nsecond\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestChangeText(t *testing.T) {
	got := runSed(t, "2c replaced", "first\nsecond\nthird\n")
	expect := "first\nreplaced\nthird\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestTransliterate(t *testing.T) {
	got := runSed(t, "y/abc/ABC/", "abcdef\n")
	expect := "ABCdef\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestPrintLineNumber(t *testing.T) {
	got := runSed(t, "=", "a\nb\n")
	expect := "1\na\n2\nb\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestLastLineAddress(t *testing.T) {
	got := runSed(t, "$d", "a\nb\nc\n")
	expect := "a\nb\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestRegexRange(t *testing.T) {
	got := runSed(t, "/start/,/end/d", "before\nstart\nmiddle\nend\nafter\n")
	expect := "before\nafter\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestBranch(t *testing.T) {
	// Branch past print
	got := runSed(t, "b end;p;:end", "hello\n")
	expect := "hello\n" // auto-print only, p is skipped
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestBranchIfSub(t *testing.T) {
	// t branches only if substitution was made
	got := runSedQuiet(t, "s/a/A/;t done;d;:done;p", "abc\nxyz\n")
	expect := "Abc\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestQuit(t *testing.T) {
	got := runSed(t, "2q", "a\nb\nc\n")
	expect := "a\nb\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestStepAddress(t *testing.T) {
	// Every 2nd line starting from line 1 (odd lines)
	got := runSedQuiet(t, "1~2p", "a\nb\nc\nd\ne\n")
	expect := "a\nc\ne\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestBlock(t *testing.T) {
	got := runSed(t, "/x/{s/x/X/;p}", "ax\nby\n")
	expect := "aX\naX\nby\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestZap(t *testing.T) {
	got := runSed(t, "1z", "hello\nworld\n")
	expect := "\nworld\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestList(t *testing.T) {
	got := runSed(t, "l", "a\tb\n")
	expect := "a\\tb$\na\tb\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestMultipleExpressions(t *testing.T) {
	script := "s/a/A/\ns/b/B/"
	got := runSed(t, script, "ab\n")
	expect := "AB\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestDeleteFirstLine(t *testing.T) {
	// D deletes up to first newline in pattern space, restarts cycle
	// For single-line input, D behaves like d (deletes every line)
	got := runSed(t, "1D", "hello\nworld\n")
	expect := "world\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestComment(t *testing.T) {
	got := runSed(t, "# this is a comment\ns/a/b/", "abc\n")
	expect := "bbc\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestSubstituteWithPrintFlag(t *testing.T) {
	got := runSedQuiet(t, `s/hello/bye/p`, "hello\nworld\n")
	expect := "bye\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestPrintFirstLine(t *testing.T) {
	// P prints up to first \n in pattern space
	// With single-line input, P is same as p
	got := runSedQuiet(t, "P", "hello\n")
	expect := "hello\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestEmptyInput(t *testing.T) {
	got := runSed(t, "s/a/b/", "")
	expect := ""
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestCustomDelimiter(t *testing.T) {
	got := runSed(t, `s|/usr/bin|/usr/local/bin|`, "/usr/bin/go\n")
	expect := "/usr/local/bin/go\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

// --- Tests for Fix 1: demand-driven line reader (n, N, D) ---

func TestNextAppendJoin(t *testing.T) {
	// N joins pairs of lines with substitution
	got := runSed(t, `N;s/\n/ /`, "a\nb\nc\nd\n")
	expect := "a b\nc d\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestNextResumesExecution(t *testing.T) {
	// n skips to next line, then p prints it
	got := runSedQuiet(t, "n;p", "a\nb\nc\n")
	expect := "b\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestNextPrintsBeforeAdvance(t *testing.T) {
	// n prints current line (auto-print), reads next, continues
	got := runSed(t, "n;s/b/B/", "a\nb\nc\n")
	expect := "a\nB\nc\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestDeleteFirstLineMultiline(t *testing.T) {
	// N;P;D is the classic "sliding window" pattern
	got := runSed(t, "N;P;D", "a\nb\nc\n")
	expect := "a\nb\nc\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

// --- Tests for Fix 2: replacement backslash escapes ---

func TestEscapedAmpersand(t *testing.T) {
	got := runSed(t, `s/hello/\&world/`, "hello\n")
	expect := "&world\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestEscapedAmpersandWithLiteral(t *testing.T) {
	// Unescaped & should still work as backreference
	got := runSed(t, `s/hello/[&]/`, "hello\n")
	expect := "[hello]\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestDoubleBackslashInReplacement(t *testing.T) {
	got := runSed(t, `s/a/\\b/`, "a\n")
	expect := "\\b\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

// --- Tests for Fix 3: regex range re-activation ---

func TestRegexRangeReactivation(t *testing.T) {
	input := "a\nstart\nb\nend\nc\nstart\nd\nend\ne\n"
	got := runSed(t, "/start/,/end/d", input)
	expect := "a\nc\ne\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestNumericRangeNoReactivation(t *testing.T) {
	// Numeric ranges should NOT re-activate
	got := runSed(t, "2,3d", "1\n2\n3\n4\n5\n")
	expect := "1\n4\n5\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

// --- Tests for Fix 4: c (change) command in ranges ---

func TestChangeInRange(t *testing.T) {
	got := runSed(t, "2,4c REPLACED", "1\n2\n3\n4\n5\n")
	expect := "1\nREPLACED\n5\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestChangeSingleAddress(t *testing.T) {
	got := runSed(t, "2c REPLACED", "1\n2\n3\n")
	expect := "1\nREPLACED\n3\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

// --- Tests for Fix 5: w file truncation ---

func TestWriteFilesMethod(t *testing.T) {
	prog, err := engine.Compile(`s/a/b/w /tmp/test_out.txt`)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	files := prog.WriteFiles()
	if len(files) != 1 || files[0] != "/tmp/test_out.txt" {
		t.Errorf("WriteFiles() = %v, want [/tmp/test_out.txt]", files)
	}
}

// --- Tests for Fix 8: #n detection ---

func TestHashNSetsQuiet(t *testing.T) {
	prog, err := engine.Compile("#n\np")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if !prog.HashN {
		t.Error("expected HashN to be true")
	}
}

// --- Long-form command names ---

func TestLongFormSubstitute(t *testing.T) {
	got := runSed(t, `substitute/hello/world/`, "hello\n")
	if got != "world\n" {
		t.Errorf("got %q, want %q", got, "world\n")
	}
}

func TestLongFormSubstAlias(t *testing.T) {
	got := runSed(t, `subst/a/b/g`, "aaa\n")
	if got != "bbb\n" {
		t.Errorf("got %q, want %q", got, "bbb\n")
	}
}

func TestLongFormTransliterate(t *testing.T) {
	got := runSed(t, `transliterate/abc/ABC/`, "abcdef\n")
	if got != "ABCdef\n" {
		t.Errorf("got %q, want %q", got, "ABCdef\n")
	}
}

func TestLongFormTrAlias(t *testing.T) {
	got := runSed(t, `tr/ab/AB/`, "ab\n")
	if got != "AB\n" {
		t.Errorf("got %q, want %q", got, "AB\n")
	}
}

func TestLongFormDelete(t *testing.T) {
	got := runSed(t, `/b/delete`, "a\nb\nc\n")
	if got != "a\nc\n" {
		t.Errorf("got %q, want %q", got, "a\nc\n")
	}
}

func TestLongFormDelAlias(t *testing.T) {
	got := runSed(t, `2del`, "a\nb\nc\n")
	if got != "a\nc\n" {
		t.Errorf("got %q, want %q", got, "a\nc\n")
	}
}

func TestLongFormPrint(t *testing.T) {
	got := runSedQuiet(t, `/b/print`, "a\nb\nc\n")
	if got != "b\n" {
		t.Errorf("got %q, want %q", got, "b\n")
	}
}

func TestLongFormQuit(t *testing.T) {
	got := runSed(t, `2quit`, "a\nb\nc\n")
	if got != "a\nb\n" {
		t.Errorf("got %q, want %q", got, "a\nb\n")
	}
}

func TestLongFormAppendInsertChange(t *testing.T) {
	got := runSed(t, "1append after", "first\nsecond\n")
	if got != "first\nafter\nsecond\n" {
		t.Errorf("append: got %q", got)
	}

	got = runSed(t, "2insert before", "first\nsecond\n")
	if got != "first\nbefore\nsecond\n" {
		t.Errorf("insert: got %q", got)
	}

	got = runSed(t, "2change replaced", "first\nsecond\nthird\n")
	if got != "first\nreplaced\nthird\n" {
		t.Errorf("change: got %q", got)
	}
}

func TestLongFormHoldExchange(t *testing.T) {
	// Same as TestHoldSpaceReverse but with long forms: 1!get_hold_append;hold;$!delete
	got := runSed(t, "1!get_hold_append;hold;$!delete", "a\nb\nc\n")
	if got != "c\nb\na\n" {
		t.Errorf("got %q, want %q", got, "c\nb\na\n")
	}
}

func TestLongFormBranchWithLabel(t *testing.T) {
	got := runSed(t, "branch end;print;label end", "hello\n")
	if got != "hello\n" {
		t.Errorf("got %q, want %q", got, "hello\n")
	}
}

func TestLongFormMixedWithShort(t *testing.T) {
	// Mix short and long forms in the same script
	got := runSed(t, `substitute/a/A/;d`, "abc\nxyz\n")
	if got != "" {
		t.Errorf("got %q, want %q", got, "")
	}
}

func TestLongFormZap(t *testing.T) {
	got := runSed(t, "1zap", "hello\nworld\n")
	if got != "\nworld\n" {
		t.Errorf("got %q, want %q", got, "\nworld\n")
	}
}

func TestLongFormExchange(t *testing.T) {
	got := runSed(t, "hold;substitute/a/b/;exchange", "a\n")
	if got != "a\n" {
		t.Errorf("got %q, want %q", got, "a\n")
	}
}

func TestLongFormLineNumber(t *testing.T) {
	got := runSed(t, "line_number", "a\nb\n")
	if got != "1\na\n2\nb\n" {
		t.Errorf("got %q, want %q", got, "1\na\n2\nb\n")
	}
}

func TestShortFormStillWorks(t *testing.T) {
	// Verify single-char commands haven't regressed
	got := runSed(t, `s/a/b/;d`, "abc\n")
	if got != "" {
		t.Errorf("got %q, want %q", got, "")
	}
}

func TestShortBranchWithLabel(t *testing.T) {
	// "b end" should still work as branch to label "end"
	got := runSed(t, "b end;p;:end", "hello\n")
	if got != "hello\n" {
		t.Errorf("got %q, want %q", got, "hello\n")
	}
}

// --- Additional edge cases ---

func TestNextAppendAtEOF(t *testing.T) {
	// N at end of input: should output pattern space and stop
	got := runSed(t, "N", "a\n")
	expect := "a\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}

func TestNextAtEOF(t *testing.T) {
	// n at end of input: should stop
	got := runSed(t, "n", "a\n")
	expect := "a\n"
	if got != expect {
		t.Errorf("got %q, want %q", got, expect)
	}
}
