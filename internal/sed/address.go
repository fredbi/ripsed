package sed

import "github.com/coregx/coregex"

// AddrType identifies the kind of address.
type AddrType int

const (
	AddrNone  AddrType = iota
	AddrLine           // specific line number
	AddrLast           // $ (last line)
	AddrRegex          // /pattern/
	AddrStep           // first~step (e.g. 0~2 matches even lines)
)

// Address specifies which lines a command applies to.
type Address struct {
	Type  AddrType
	Line  int            // for AddrLine
	Regex *coregex.Regexp // for AddrRegex
	First int            // for AddrStep: starting line
	Step  int            // for AddrStep: step interval
}

// matchesLine reports whether addr matches at the given line number / last-line state / pattern space.
func (a *Address) matchesLine(lineNum int, lastLine bool, patternSpace []byte) bool {
	if a == nil {
		return true
	}

	switch a.Type {
	case AddrNone:
		return true
	case AddrLine:
		return lineNum == a.Line
	case AddrLast:
		return lastLine
	case AddrRegex:
		return a.Regex.Match(patternSpace)
	case AddrStep:
		if a.Step == 0 {
			return lineNum == a.First
		}
		if a.First == 0 {
			return lineNum%a.Step == 0
		}
		return lineNum >= a.First && (lineNum-a.First)%a.Step == 0
	}

	return false
}
