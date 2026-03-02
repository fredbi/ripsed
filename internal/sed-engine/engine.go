package engine

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"unicode/utf8"
)

var readerPool = sync.Pool{
	New: func() any { return bufio.NewReader(nil) },
}

var writerPool = sync.Pool{
	New: func() any { return bufio.NewWriter(nil) },
}

// lineReader provides demand-driven line reading with one-line lookahead.
type lineReader struct {
	br      *bufio.Reader
	current []byte
	next    []byte
	hasNext bool
	lineNum int
	atEOF   bool
	err     error
}

func newLineReader(r io.Reader) *lineReader {
	br := readerPool.Get().(*bufio.Reader)
	br.Reset(r)

	lr := &lineReader{br: br}
	// Prime the lookahead
	lr.readNext()

	return lr
}

// readNext reads one line into lr.next, stripping the trailing newline.
func (lr *lineReader) readNext() {
	line, err := lr.br.ReadSlice('\n')
	if err == bufio.ErrBufferFull {
		// Line exceeds buffer: accumulate the full line
		lr.next = append(lr.next[:0], line...)
		for err == bufio.ErrBufferFull {
			line, err = lr.br.ReadSlice('\n')
			lr.next = append(lr.next, line...)
		}
		if len(lr.next) > 0 && lr.next[len(lr.next)-1] == '\n' {
			lr.next = lr.next[:len(lr.next)-1]
		}
		lr.hasNext = true
	} else if len(line) > 0 {
		// Strip trailing newline
		if line[len(line)-1] == '\n' {
			line = line[:len(line)-1]
		}
		lr.next = append(lr.next[:0], line...)
		lr.hasNext = true
	} else {
		lr.hasNext = false
		lr.atEOF = true
	}
	if err != nil {
		if err != io.EOF {
			lr.err = err
		}
		lr.atEOF = true
	}
}

// advance shifts next → current and reads one more line.
// Returns false when there are no more lines to process.
func (lr *lineReader) advance() bool {
	if lr.atEOF && !lr.hasNext {
		return false
	}

	lr.current, lr.next = lr.next, lr.current
	lr.lineNum++

	if !lr.atEOF {
		lr.readNext()
	} else {
		lr.next = lr.next[:0]
		lr.hasNext = false
	}

	return true
}

// isLastLine returns true if there are no more lines after the current one.
func (lr *lineReader) isLastLine() bool {
	return !lr.hasNext
}

// release returns the bufio.Reader to the pool.
func (lr *lineReader) release() {
	if lr.br != nil {
		lr.br.Reset(nil)
		readerPool.Put(lr.br)
		lr.br = nil
	}
}

// Engine executes a compiled sed program.
type Engine struct {
	program      *Program
	output       io.Writer
	bufOut       *bufio.Writer // buffered wrapper around output
	noAutoPrint  bool
	patternSpace []byte
	scratch      []byte // reusable buffer for substitution/transliteration results
	holdSpace    []byte
	lineNumber   int
	lastLine     bool
	appendQueue  [][]byte
	substituted  bool // for t/T commands
	exitCode     int
	quit         bool

	// demand-driven line reader
	lr *lineReader

	// file handles for w/W commands, lazily opened
	writeFiles map[string]*os.File

	// file readers for r/R commands, lazily opened
	readFiles map[string]*readFileHandle
}

// readFileHandle wraps a scanner and its underlying file so we can close both.
type readFileHandle struct {
	file    *os.File
	scanner *bufio.Scanner
}

// NewEngine creates a new execution engine.
func NewEngine(prog *Program, output io.Writer, noAutoPrint bool) *Engine {
	bw := writerPool.Get().(*bufio.Writer)
	bw.Reset(output)

	return &Engine{
		program:     prog,
		output:      output,
		bufOut:      bw,
		noAutoPrint: noAutoPrint,
		writeFiles:  make(map[string]*os.File),
		readFiles:   make(map[string]*readFileHandle),
	}
}

// Run processes all input from the given readers.
func (e *Engine) Run(readers []io.Reader) error {
	if len(readers) == 0 {
		readers = []io.Reader{os.Stdin}
	}

	// Truncate all w/W target files at startup (GNU sed behavior)
	for _, filename := range e.program.WriteFiles() {
		f, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ripsed: cannot open %q for writing: %v\n", filename, err)
			continue
		}
		e.writeFiles[filename] = f
	}

	// Chain all readers into a single stream
	e.lr = newLineReader(io.MultiReader(readers...))

	for e.lr.advance() {
		e.lineNumber = e.lr.lineNum
		e.lastLine = e.lr.isLastLine()
		e.patternSpace = append(e.patternSpace[:0], e.lr.current...)
		e.appendQueue = e.appendQueue[:0]

		action := e.executeCycle()
		if e.quit {
			break
		}

		if action == actionRestart {
			continue
		}

		if !e.noAutoPrint {
			e.outputLine(e.patternSpace)
		}

		e.flushAppendQueue()
	}

	if e.lr.err != nil {
		fmt.Fprintf(os.Stderr, "ripsed: reading input: %v\n", e.lr.err)
	}

	e.lr.release()
	e.closeFiles()

	err := e.bufOut.Flush()

	e.bufOut.Reset(nil)
	writerPool.Put(e.bufOut)
	e.bufOut = nil

	return err
}

// ExitCode returns the exit code set by q/Q commands.
func (e *Engine) ExitCode() int {
	return e.exitCode
}

type cycleAction int

const (
	actionContinue cycleAction = iota
	actionRestart              // d command: restart cycle without printing
)

func (e *Engine) executeCycle() cycleAction {
	e.substituted = false

	for pc := 0; pc < len(e.program.Commands); pc++ {
		cmd := &e.program.Commands[pc]

		if cmd.Type == CmdComment || cmd.Type == CmdLabel {
			continue
		}

		if cmd.Type == CmdBlockEnd {
			continue
		}

		// Check address match
		if !e.addressMatch(cmd) {
			if cmd.Type == CmdBlock {
				// Skip to matching }
				pc = cmd.JumpTarget
			}
			continue
		}

		// For block open: if matched, just continue into the block
		if cmd.Type == CmdBlock {
			continue
		}

		result := e.executeCommand(cmd)
		switch result.action {
		case execJump:
			pc = result.jumpTarget - 1 // -1 because loop increments
		case execQuit:
			e.quit = true
			return actionContinue
		case execQuitNoprint:
			e.quit = true
			return actionRestart // suppress auto-print
		case execDelete:
			return actionRestart
		case execDeleteFirstLine:
			idx := bytes.IndexByte(e.patternSpace, '\n')
			if idx >= 0 {
				e.patternSpace = e.patternSpace[idx+1:]
				return e.executeCycle() // restart with remaining
			}
			return actionRestart
		case execNextLine:
			// n command: print pattern space (if auto-print), flush append queue,
			// then read next line and continue executing remaining commands.
			if !e.noAutoPrint {
				e.outputLine(e.patternSpace)
			}
			e.flushAppendQueue()
			if !e.lr.advance() {
				// No more input — exit
				e.quit = true
				return actionRestart
			}
			e.patternSpace = append(e.patternSpace[:0], e.lr.current...)
			e.lineNumber = e.lr.lineNum
			e.lastLine = e.lr.isLastLine()
			// Continue executing remaining commands on the new line
		case execNextAppend:
			// N command: append next line to pattern space
			if !e.lr.advance() {
				// No more input — default output and exit (GNU sed behavior)
				if !e.noAutoPrint {
					e.outputLine(e.patternSpace)
				}
				e.quit = true
				return actionRestart
			}
			e.patternSpace = append(e.patternSpace, '\n')
			e.patternSpace = append(e.patternSpace, e.lr.current...)
			e.lineNumber = e.lr.lineNum
			e.lastLine = e.lr.isLastLine()
			// Continue executing remaining commands
		}
	}

	return actionContinue
}

type execAction int

const (
	execContinue execAction = iota
	execJump
	execQuit
	execQuitNoprint
	execDelete
	execDeleteFirstLine
	execNextLine
	execNextAppend
)

type execResult struct {
	action     execAction
	jumpTarget int
}

var continueResult = execResult{action: execContinue}

func (e *Engine) executeCommand(cmd *Command) execResult {
	switch cmd.Type {
	case CmdSubstitute:
		if e.doSubstitute(cmd) {
			e.substituted = true
			if cmd.Subst.Flags.Print {
				e.outputLine(e.patternSpace)
			}
			if cmd.Subst.Flags.WriteFile != "" {
				e.writeToFile(cmd.Subst.Flags.WriteFile, e.patternSpace)
			}
		}

	case CmdTransliterate:
		e.doTransliterate(cmd)

	case CmdDelete:
		return execResult{action: execDelete}

	case CmdDeleteFirstLine:
		return execResult{action: execDeleteFirstLine}

	case CmdPrint:
		e.outputLine(e.patternSpace)

	case CmdPrintFirstLine:
		line := e.patternSpace
		if idx := bytes.IndexByte(line, '\n'); idx >= 0 {
			line = line[:idx]
		}
		e.outputLine(line)

	case CmdQuit:
		if !e.noAutoPrint {
			e.outputLine(e.patternSpace)
		}
		e.exitCode = cmd.ExitCode
		return execResult{action: execQuit}

	case CmdQuitNoprint:
		e.exitCode = cmd.ExitCode
		return execResult{action: execQuitNoprint}

	case CmdAppendText:
		e.appendQueue = append(e.appendQueue, []byte(cmd.Text))

	case CmdInsertText:
		e.outputLineStr(cmd.Text)

	case CmdChangeText:
		// For ranges: suppress output during active range, emit text once when range closes
		if cmd.Addr2 != nil && cmd.rangeActive {
			// Range still active (haven't hit addr2 yet): delete silently
			return execResult{action: execDelete}
		}
		// Single address, or last line of range (rangeActive is false after addr2 matched)
		e.outputLineStr(cmd.Text)
		return execResult{action: execDelete}

	case CmdNext:
		return execResult{action: execNextLine}

	case CmdNextAppend:
		return execResult{action: execNextAppend}

	case CmdGetHold:
		e.patternSpace = append(e.patternSpace[:0], e.holdSpace...)

	case CmdGetHoldAppend:
		e.patternSpace = append(e.patternSpace, '\n')
		e.patternSpace = append(e.patternSpace, e.holdSpace...)

	case CmdPutHold:
		e.holdSpace = append(e.holdSpace[:0], e.patternSpace...)

	case CmdPutHoldAppend:
		e.holdSpace = append(e.holdSpace, '\n')
		e.holdSpace = append(e.holdSpace, e.patternSpace...)

	case CmdExchange:
		e.patternSpace, e.holdSpace = e.holdSpace, e.patternSpace

	case CmdZap:
		e.patternSpace = e.patternSpace[:0]

	case CmdBranch:
		return execResult{action: execJump, jumpTarget: cmd.JumpTarget}

	case CmdBranchIfSub:
		if e.substituted {
			e.substituted = false
			return execResult{action: execJump, jumpTarget: cmd.JumpTarget}
		}

	case CmdBranchIfNotSub:
		if !e.substituted {
			e.substituted = false
			return execResult{action: execJump, jumpTarget: cmd.JumpTarget}
		}

	case CmdPrintLineNum:
		fmt.Fprintf(e.bufOut, "%d\n", e.lineNumber)

	case CmdList:
		e.listPatternSpace()

	case CmdReadFile:
		data, err := os.ReadFile(cmd.Filename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ripsed: %v\n", err)
		} else {
			e.appendQueue = append(e.appendQueue, data)
		}

	case CmdReadFileLine:
		line, ok := e.readOneLine(cmd.Filename)
		if ok {
			e.appendQueue = append(e.appendQueue, line)
		}

	case CmdWriteFile:
		e.writeToFile(cmd.Filename, e.patternSpace)

	case CmdWriteFirstLine:
		line := e.patternSpace
		if idx := bytes.IndexByte(line, '\n'); idx >= 0 {
			line = line[:idx]
		}
		e.writeToFile(cmd.Filename, line)
	}

	return continueResult
}

// addressMatch checks whether cmd should execute on the current line.
func (e *Engine) addressMatch(cmd *Command) bool {
	matched := e.rawAddressMatch(cmd)
	if cmd.Negated {
		return !matched
	}
	return matched
}

func (e *Engine) rawAddressMatch(cmd *Command) bool {
	// No addresses: matches everything
	if cmd.Addr1 == nil && cmd.Addr2 == nil {
		return true
	}

	// Single address
	if cmd.Addr2 == nil {
		return cmd.Addr1.matchesLine(e.lineNumber, e.lastLine, e.patternSpace)
	}

	// Range address: addr1,addr2
	if !cmd.rangeActive {
		// For regex ranges, allow re-activation after closing.
		// Numeric-only ranges fire once.
		if cmd.rangeClosed {
			if !cmd.Addr1.Type.isRegexLike() && !cmd.Addr2.Type.isRegexLike() {
				return false
			}
		}

		if cmd.Addr1.matchesLine(e.lineNumber, e.lastLine, e.patternSpace) {
			cmd.rangeActive = true
			cmd.rangeClosed = false
			// Special case: if addr2 is a line number <= current line, range is just this line
			if cmd.Addr2.Type == AddrLine && cmd.Addr2.Line <= e.lineNumber {
				cmd.rangeActive = false
				cmd.rangeClosed = true
			}
			return true
		}
		return false
	}

	// Range is active: check if it ends
	if cmd.Addr2.matchesLine(e.lineNumber, e.lastLine, e.patternSpace) {
		cmd.rangeActive = false
		cmd.rangeClosed = true
		return true // include the closing line
	}

	return true // we're in the middle of the range
}

func (e *Engine) outputLine(s []byte) {
	e.bufOut.Write(s)
	e.bufOut.WriteByte('\n')
}

func (e *Engine) outputLineStr(s string) {
	io.WriteString(e.bufOut, s)
	e.bufOut.WriteByte('\n')
}

func (e *Engine) flushAppendQueue() {
	for _, text := range e.appendQueue {
		// Append queue items from 'a' command need a newline,
		// but items from 'r' might already have trailing newline
		if len(text) > 0 && text[len(text)-1] == '\n' {
			e.bufOut.Write(text)
		} else {
			e.bufOut.Write(text)
			e.bufOut.WriteByte('\n')
		}
	}
}

func (e *Engine) listPatternSpace() {
	var b strings.Builder
	i := 0
	for i < len(e.patternSpace) {
		r, size := utf8.DecodeRune(e.patternSpace[i:])
		switch {
		case r == '\\':
			b.WriteString("\\\\")
		case r == '\a':
			b.WriteString("\\a")
		case r == '\b':
			b.WriteString("\\b")
		case r == '\f':
			b.WriteString("\\f")
		case r == '\n':
			b.WriteString("\\n")
		case r == '\r':
			b.WriteString("\\r")
		case r == '\t':
			b.WriteString("\\t")
		case r < 32 || r == 127:
			fmt.Fprintf(&b, "\\%03o", r)
		default:
			b.WriteRune(r)
		}
		i += size
	}
	b.WriteString("$")
	io.WriteString(e.bufOut, b.String())
	e.bufOut.WriteByte('\n')
}

func (e *Engine) writeToFile(filename string, content []byte) {
	f, ok := e.writeFiles[filename]
	if !ok {
		var err error
		f, err = os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ripsed: cannot open %q for writing: %v\n", filename, err)
			return
		}
		e.writeFiles[filename] = f
	}
	f.Write(content)
	f.Write([]byte{'\n'})
}

func (e *Engine) readOneLine(filename string) ([]byte, bool) {
	h, ok := e.readFiles[filename]
	if !ok {
		f, err := os.Open(filename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ripsed: %v\n", err)
			return nil, false
		}
		h = &readFileHandle{
			file:    f,
			scanner: bufio.NewScanner(f),
		}
		e.readFiles[filename] = h
	}
	if h.scanner.Scan() {
		return append([]byte(nil), h.scanner.Bytes()...), true
	}
	return nil, false
}

func (e *Engine) closeFiles() {
	for _, f := range e.writeFiles {
		f.Close()
	}
	for _, h := range e.readFiles {
		h.file.Close()
	}
}
