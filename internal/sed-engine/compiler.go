package engine

import (
	"fmt"
	"github.com/coregx/coregex"
	"strconv"
	"strings"
	"unicode"
)

// Compile parses a sed script string into a Program.
func Compile(script string) (*Program, error) {
	c := &compiler{
		input:  script,
		labels: make(map[string]int),
	}

	if err := c.compile(); err != nil {
		return nil, err
	}

	prog := &Program{
		Commands: c.commands,
		Labels:   c.labels,
		HashN:    strings.HasPrefix(script, "#n"),
	}

	if err := c.resolveLabels(prog); err != nil {
		return nil, err
	}

	return prog, nil
}

type compiler struct {
	input    string
	pos      int
	commands []Command
	labels   map[string]int

	// block stack: indices of CmdBlock commands needing their JumpTarget filled
	blockStack []int
}

func (c *compiler) compile() error {
	for c.pos < len(c.input) {
		c.skipWhitespaceAndSemicolons()
		if c.pos >= len(c.input) {
			break
		}

		if err := c.compileOneCommand(); err != nil {
			return err
		}
	}

	if len(c.blockStack) > 0 {
		return fmt.Errorf("unmatched '{'")
	}

	return nil
}

func (c *compiler) compileOneCommand() error {
	// Parse up to 2 addresses
	addr1, err := c.parseAddress()
	if err != nil {
		return err
	}

	c.skipSpaces()

	var addr2 *Address
	if c.pos < len(c.input) && c.input[c.pos] == ',' {
		c.pos++ // consume comma
		c.skipSpaces()
		addr2, err = c.parseAddress()
		if err != nil {
			return err
		}
		c.skipSpaces()
	}

	// Parse negation
	negated := false
	if c.pos < len(c.input) && c.input[c.pos] == '!' {
		negated = true
		c.pos++
		c.skipSpaces()
	}

	if c.pos >= len(c.input) {
		return fmt.Errorf("expected command at end of script")
	}

	ch := c.input[c.pos]

	// Try long-form command name when current char is a lowercase letter
	// followed by another word character (e.g. "delete", "subst", "tr").
	if ch >= 'a' && ch <= 'z' {
		if resolved, ok := c.tryLongCommand(); ok {
			ch = resolved
		}
		// tryLongCommand always advances pos (past the word or past the first char)
	} else {
		c.pos++
	}

	cmd := Command{
		Addr1:   addr1,
		Addr2:   addr2,
		Negated: negated,
	}

	switch ch {
	case '#':
		// Comment: consume to end of line
		for c.pos < len(c.input) && c.input[c.pos] != '\n' {
			c.pos++
		}
		cmd.Type = CmdComment

	case 's':
		if err := c.parseSubstitute(&cmd); err != nil {
			return err
		}

	case 'y':
		if err := c.parseTransliterate(&cmd); err != nil {
			return err
		}

	case 'd':
		cmd.Type = CmdDelete
	case 'D':
		cmd.Type = CmdDeleteFirstLine
	case 'p':
		cmd.Type = CmdPrint
	case 'P':
		cmd.Type = CmdPrintFirstLine
	case 'q':
		cmd.Type = CmdQuit
		cmd.ExitCode = c.parseOptionalInt(0)
	case 'Q':
		cmd.Type = CmdQuitNoprint
		cmd.ExitCode = c.parseOptionalInt(0)
	case 'a':
		cmd.Type = CmdAppendText
		cmd.Text = c.parseTextArg()
	case 'i':
		cmd.Type = CmdInsertText
		cmd.Text = c.parseTextArg()
	case 'c':
		cmd.Type = CmdChangeText
		cmd.Text = c.parseTextArg()
	case 'n':
		cmd.Type = CmdNext
	case 'N':
		cmd.Type = CmdNextAppend
	case 'g':
		cmd.Type = CmdGetHold
	case 'G':
		cmd.Type = CmdGetHoldAppend
	case 'h':
		cmd.Type = CmdPutHold
	case 'H':
		cmd.Type = CmdPutHoldAppend
	case 'x':
		cmd.Type = CmdExchange
	case 'z':
		cmd.Type = CmdZap
	case '=':
		cmd.Type = CmdPrintLineNum
	case 'l':
		cmd.Type = CmdList
	case 'b':
		cmd.Type = CmdBranch
		cmd.Label = c.parseLabelRef()
	case 't':
		cmd.Type = CmdBranchIfSub
		cmd.Label = c.parseLabelRef()
	case 'T':
		cmd.Type = CmdBranchIfNotSub
		cmd.Label = c.parseLabelRef()
	case ':':
		cmd.Type = CmdLabel
		cmd.Label = c.parseLabelDef()
		c.labels[cmd.Label] = len(c.commands)
	case 'r':
		cmd.Type = CmdReadFile
		cmd.Filename = c.parseFilename()
	case 'R':
		cmd.Type = CmdReadFileLine
		cmd.Filename = c.parseFilename()
	case 'w':
		cmd.Type = CmdWriteFile
		cmd.Filename = c.parseFilename()
	case 'W':
		cmd.Type = CmdWriteFirstLine
		cmd.Filename = c.parseFilename()
	case '{':
		cmd.Type = CmdBlock
		c.blockStack = append(c.blockStack, len(c.commands))
	case '}':
		cmd.Type = CmdBlockEnd
		if len(c.blockStack) == 0 {
			return fmt.Errorf("unmatched '}'")
		}
		openIdx := c.blockStack[len(c.blockStack)-1]
		c.blockStack = c.blockStack[:len(c.blockStack)-1]
		// The block-open command jumps past the block-end when address doesn't match
		c.commands[openIdx].JumpTarget = len(c.commands) // will be index of this } command
	default:
		return fmt.Errorf("unknown command: %c", ch)
	}

	c.commands = append(c.commands, cmd)

	return nil
}

func (c *compiler) parseAddress() (*Address, error) {
	if c.pos >= len(c.input) {
		return nil, nil
	}

	ch := c.input[c.pos]

	switch {
	case ch == '$':
		c.pos++
		return &Address{Type: AddrLast}, nil

	case ch == '/' || ch == '\\':
		return c.parseRegexAddress()

	case ch >= '0' && ch <= '9':
		return c.parseNumericAddress()

	default:
		return nil, nil // no address
	}
}

func (c *compiler) parseRegexAddress() (*Address, error) {
	delim := c.input[c.pos]
	if delim == '\\' {
		c.pos++
		if c.pos >= len(c.input) {
			return nil, fmt.Errorf("expected delimiter after \\")
		}
		delim = c.input[c.pos]
	}
	c.pos++ // skip opening delimiter

	pattern, err := c.readDelimited(delim)
	if err != nil {
		return nil, fmt.Errorf("regex address: %w", err)
	}

	// Fast-path: detect ^$ (empty line match) to avoid regex overhead.
	if pattern == "^$" {
		return &Address{Type: AddrEmptyLine}, nil
	}

	re, err := coregex.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regex %q: %w", pattern, err)
	}

	return &Address{Type: AddrRegex, Regex: re}, nil
}

func (c *compiler) parseNumericAddress() (*Address, error) {
	num := c.readInt()

	// Check for first~step syntax
	if c.pos < len(c.input) && c.input[c.pos] == '~' {
		c.pos++
		step := c.readInt()
		return &Address{Type: AddrStep, First: num, Step: step}, nil
	}

	return &Address{Type: AddrLine, Line: num}, nil
}

func (c *compiler) parseSubstitute(cmd *Command) error {
	if c.pos >= len(c.input) {
		return fmt.Errorf("s: expected delimiter")
	}

	delim := c.input[c.pos]
	c.pos++

	// Read pattern
	patternStr, err := c.readDelimited(delim)
	if err != nil {
		return fmt.Errorf("s: pattern: %w", err)
	}

	// Read replacement
	replacement, err := c.readDelimited(delim)
	if err != nil {
		return fmt.Errorf("s: replacement: %w", err)
	}

	// Parse flags
	flags := SubstFlags{}
	for c.pos < len(c.input) {
		ch := c.input[c.pos]
		switch {
		case ch == 'g':
			flags.Global = true
			c.pos++
		case ch == 'p':
			flags.Print = true
			c.pos++
		case ch == 'i', ch == 'I':
			flags.CaseInsensitive = true
			c.pos++
		case ch == 'w':
			c.pos++
			c.skipSpaces()
			flags.WriteFile = c.parseFilename()
		case ch >= '1' && ch <= '9':
			flags.NthOccurrence = int(ch - '0')
			c.pos++
		default:
			goto doneFlags
		}
	}
doneFlags:

	// Compile regex
	rePattern := patternStr
	if flags.CaseInsensitive {
		rePattern = "(?i)" + rePattern
	}
	re, err := coregex.Compile(rePattern)
	if err != nil {
		return fmt.Errorf("s: invalid pattern %q: %w", patternStr, err)
	}

	// Convert sed-style backreferences to Go style
	goReplacement := convertReplacement(replacement)

	cmd.Type = CmdSubstitute
	cmd.Subst = &SubstArgs{
		Pattern:        re,
		PatternStr:     patternStr,
		Replacement:    goReplacement,
		ReplacementStr: replacement,
		Flags:          flags,
	}

	// Detect literal fast-path: no regex metacharacters in pattern,
	// no backreferences in replacement, and no case-insensitive flag.
	if !flags.CaseInsensitive && !hasRegexMeta(patternStr) && !hasBackref(goReplacement) {
		cmd.Subst.IsLiteral = true
		cmd.Subst.LiteralPattern = []byte(patternStr)
	}

	return nil
}

// hasRegexMeta reports whether s contains any RE2 metacharacters.
func hasRegexMeta(s string) bool {
	return strings.ContainsAny(s, `.[]{}()*+?^\|$`)
}

// hasBackref reports whether a replacement template contains backreferences ($0-$9).
func hasBackref(repl []byte) bool {
	for i := 0; i < len(repl)-1; i++ {
		if repl[i] == '$' && repl[i+1] >= '0' && repl[i+1] <= '9' {
			return true
		}
	}
	return false
}

// convertReplacement converts sed replacement syntax to Go regexp replacement syntax.
// \1-\9 → $1-$9, & → $0
func convertReplacement(s string) []byte {
	var b strings.Builder
	b.Grow(len(s))

	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			next := s[i+1]
			if next >= '1' && next <= '9' {
				b.WriteByte('$')
				b.WriteByte(next)
				i++
				continue
			}
			if next == 'n' {
				b.WriteByte('\n')
				i++
				continue
			}
			if next == 't' {
				b.WriteByte('\t')
				i++
				continue
			}
			if next == '\\' {
				b.WriteByte('\\')
				i++
				continue
			}
			if next == '&' {
				// \& → literal & (prevent & from being treated as backreference)
				b.WriteByte('&')
				i++
				continue
			}
			// Pass through unknown escapes
			b.WriteByte('\\')
			b.WriteByte(next)
			i++
			continue
		}
		if s[i] == '&' {
			b.WriteString("$0")
			continue
		}
		b.WriteByte(s[i])
	}

	return []byte(b.String())
}

func (c *compiler) parseTransliterate(cmd *Command) error {
	if c.pos >= len(c.input) {
		return fmt.Errorf("y: expected delimiter")
	}

	delim := c.input[c.pos]
	c.pos++

	fromStr, err := c.readDelimited(delim)
	if err != nil {
		return fmt.Errorf("y: source: %w", err)
	}

	toStr, err := c.readDelimited(delim)
	if err != nil {
		return fmt.Errorf("y: dest: %w", err)
	}

	fromRunes := []rune(fromStr)
	toRunes := []rune(toStr)

	if len(fromRunes) != len(toRunes) {
		return fmt.Errorf("y: source and dest must have same length (got %d vs %d)", len(fromRunes), len(toRunes))
	}

	cmd.Type = CmdTransliterate
	cmd.Translit = &TranslitArgs{
		From: fromRunes,
		To:   toRunes,
	}
	cmd.Translit.Init()

	return nil
}

// readDelimited reads content up to the closing delimiter, handling backslash escapes.
func (c *compiler) readDelimited(delim byte) (string, error) {
	var b strings.Builder

	for c.pos < len(c.input) {
		ch := c.input[c.pos]
		if ch == byte(delim) {
			c.pos++ // consume closing delimiter
			return b.String(), nil
		}
		if ch == '\\' && c.pos+1 < len(c.input) {
			next := c.input[c.pos+1]
			if next == byte(delim) {
				b.WriteByte(byte(delim))
				c.pos += 2
				continue
			}
			// Keep other escapes as-is for the regex engine / replacement
			b.WriteByte('\\')
			b.WriteByte(next)
			c.pos += 2
			continue
		}
		b.WriteByte(ch)
		c.pos++
	}

	return "", fmt.Errorf("unterminated delimiter %c", delim)
}

func (c *compiler) readInt() int {
	start := c.pos
	for c.pos < len(c.input) && c.input[c.pos] >= '0' && c.input[c.pos] <= '9' {
		c.pos++
	}
	n, _ := strconv.Atoi(c.input[start:c.pos])
	return n
}

func (c *compiler) parseOptionalInt(defaultVal int) int {
	c.skipSpaces()
	if c.pos < len(c.input) && c.input[c.pos] >= '0' && c.input[c.pos] <= '9' {
		return c.readInt()
	}
	return defaultVal
}

func (c *compiler) parseTextArg() string {
	// Consume optional \ before newline (a\, i\, c\ syntax)
	if c.pos < len(c.input) && c.input[c.pos] == '\\' {
		c.pos++
	}
	// Consume optional newline
	if c.pos < len(c.input) && c.input[c.pos] == '\n' {
		c.pos++
	} else {
		// GNU extension: a text (space separated, no backslash needed)
		c.skipSpaces()
	}

	// Read text until unescaped newline or end
	var b strings.Builder
	for c.pos < len(c.input) {
		ch := c.input[c.pos]
		if ch == '\n' {
			// Check if previous char was backslash (line continuation)
			if b.Len() > 0 {
				s := b.String()
				if s[len(s)-1] == '\\' {
					// Remove trailing backslash and add newline
					b.Reset()
					b.WriteString(s[:len(s)-1])
					b.WriteByte('\n')
					c.pos++
					continue
				}
			}
			break
		}
		b.WriteByte(ch)
		c.pos++
	}

	return b.String()
}

func (c *compiler) parseLabelRef() string {
	c.skipSpaces()
	return c.readLabelName()
}

func (c *compiler) parseLabelDef() string {
	c.skipSpaces()
	return c.readLabelName()
}

func (c *compiler) readLabelName() string {
	start := c.pos
	for c.pos < len(c.input) {
		ch := c.input[c.pos]
		if ch == ';' || ch == '\n' || ch == '}' || unicode.IsSpace(rune(ch)) {
			break
		}
		c.pos++
	}
	return c.input[start:c.pos]
}

func (c *compiler) parseFilename() string {
	c.skipSpaces()
	start := c.pos
	for c.pos < len(c.input) {
		ch := c.input[c.pos]
		if ch == ';' || ch == '\n' || ch == '}' {
			break
		}
		c.pos++
	}
	return strings.TrimSpace(c.input[start:c.pos])
}

// longCommands maps long-form command names (and aliases) to their
// single-char sed equivalents. Only lowercase+underscore words are matched.
//
// When a long-form name conflicts with a short command followed by a label
// (e.g. "tr" could mean t+label "r"), the long form wins. Use a space to
// disambiguate: "t r" branches to label "r".
var longCommands = map[string]byte{
	// s — substitute
	"substitute": 's',
	"subst":      's',
	"sub":        's',

	// y — transliterate
	"transliterate": 'y',
	"translit":      'y',
	"tr":            'y',

	// d — delete pattern space
	"delete": 'd',
	"del":    'd',

	// D — delete first line of pattern space
	"delete_first": 'D',

	// p — print
	"print": 'p',

	// P — print first line
	"print_first": 'P',

	// q — quit
	"quit": 'q',

	// Q — quit without printing
	"quit_silent": 'Q',

	// a — append text
	"append": 'a',

	// i — insert text
	"insert": 'i',

	// c — change text
	"change": 'c',

	// n — next line
	"next": 'n',

	// N — next append
	"next_append": 'N',

	// g — get hold space (overwrite pattern)
	"get":      'g',
	"get_hold": 'g',

	// G — get hold space (append to pattern)
	"get_append":      'G',
	"get_hold_append": 'G',

	// h — copy pattern to hold space
	"hold":     'h',
	"put_hold": 'h',

	// H — append pattern to hold space
	"hold_append":     'H',
	"put_hold_append": 'H',

	// x — exchange pattern and hold
	"exchange": 'x',
	"xchg":     'x',

	// z — zap (clear pattern space)
	"zap":   'z',
	"clear": 'z',

	// b — branch
	"branch": 'b',

	// t — branch if substitution succeeded
	"branch_if_sub": 't',

	// T — branch if substitution did NOT succeed
	"branch_if_not_sub": 'T',

	// : — label definition
	"label": ':',

	// = — print line number
	"line_number": '=',

	// l — list (unambiguous print)
	"list": 'l',

	// r — read file
	"read":      'r',
	"read_file": 'r',

	// R — read one line from file
	"read_line":      'R',
	"read_file_line": 'R',

	// w — write to file
	"write":      'w',
	"write_file": 'w',

	// W — write first line to file
	"write_first":      'W',
	"write_file_first": 'W',
}

// tryLongCommand attempts to read a long-form command name starting at the
// current position. It always advances pos: past the full word on match,
// or past just the first character on mismatch (falling back to single-char).
func (c *compiler) tryLongCommand() (byte, bool) {
	start := c.pos
	for c.pos < len(c.input) && isWordChar(c.input[c.pos]) {
		c.pos++
	}

	word := c.input[start:c.pos]
	if ch, ok := longCommands[word]; ok {
		return ch, true
	}

	// Not a known long form — rewind, consuming only the first character.
	c.pos = start + 1

	return 0, false
}

func isWordChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || b == '_'
}

func (c *compiler) skipSpaces() {
	for c.pos < len(c.input) && (c.input[c.pos] == ' ' || c.input[c.pos] == '\t') {
		c.pos++
	}
}

func (c *compiler) skipWhitespaceAndSemicolons() {
	for c.pos < len(c.input) {
		ch := c.input[c.pos]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == ';' {
			c.pos++
		} else {
			break
		}
	}
}

func (c *compiler) resolveLabels(prog *Program) error {
	for i := range prog.Commands {
		cmd := &prog.Commands[i]
		switch cmd.Type {
		case CmdBranch, CmdBranchIfSub, CmdBranchIfNotSub:
			if cmd.Label == "" {
				// Branch to end of script
				cmd.JumpTarget = len(prog.Commands)
			} else {
				idx, ok := prog.Labels[cmd.Label]
				if !ok {
					return fmt.Errorf("undefined label %q", cmd.Label)
				}
				cmd.JumpTarget = idx
			}
		}
	}

	return nil
}
