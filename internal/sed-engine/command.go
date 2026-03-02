package engine

import "github.com/coregx/coregex"

// CommandType identifies the sed command.
type CommandType int

const (
	CmdNone CommandType = iota
	CmdSubstitute       // s
	CmdTransliterate    // y
	CmdDelete           // d
	CmdDeleteFirstLine  // D
	CmdPrint            // p
	CmdPrintFirstLine   // P
	CmdQuit             // q
	CmdQuitNoprint      // Q
	CmdAppendText       // a
	CmdInsertText       // i
	CmdChangeText       // c
	CmdNext             // n
	CmdNextAppend       // N
	CmdGetHold          // g
	CmdGetHoldAppend    // G
	CmdPutHold          // h
	CmdPutHoldAppend    // H
	CmdExchange         // x
	CmdZap              // z
	CmdBranch           // b
	CmdBranchIfSub      // t
	CmdBranchIfNotSub   // T
	CmdLabel            // :
	CmdPrintLineNum     // =
	CmdList             // l
	CmdReadFile         // r
	CmdReadFileLine     // R
	CmdWriteFile        // w
	CmdWriteFirstLine   // W
	CmdBlock            // { (jump to matching })
	CmdBlockEnd         // }
	CmdComment          // #
)

// SubstFlags holds flags for the s command.
type SubstFlags struct {
	Global         bool
	Print          bool
	CaseInsensitive bool
	NthOccurrence  int // 0 means "first" (default), >0 means specific occurrence
	WriteFile      string
}

// SubstArgs holds parsed arguments for the s command.
type SubstArgs struct {
	Pattern        *coregex.Regexp
	PatternStr     string // original pattern string (for error messages)
	Replacement    []byte // replacement template (with \1 etc. already converted to Go style)
	ReplacementStr string // original sed replacement (for display)
	Flags          SubstFlags

	IsLiteral      bool   // true when pattern + replacement are both literal (no regex/backrefs)
	LiteralPattern []byte // plain pattern for string ops (only valid when IsLiteral)
}

// TranslitArgs holds parsed arguments for the y command.
type TranslitArgs struct {
	From []rune
	To   []rune

	// Precomputed lookup. Built once by Init().
	runeMap map[rune]rune // all mappings
}

// Init precomputes the lookup table. Must be called after From/To are set.
func (ta *TranslitArgs) Init() {
	ta.runeMap = make(map[rune]rune, len(ta.From))
	for i, from := range ta.From {
		ta.runeMap[from] = ta.To[i]
	}
}

// Command is a single compiled sed command.
type Command struct {
	Addr1      *Address
	Addr2      *Address
	Negated    bool
	Type       CommandType
	Text       string       // for a, i, c commands
	Label      string       // for b, t, T, : commands
	JumpTarget int          // resolved index for b, t, T (and { for block end)
	Subst      *SubstArgs
	Translit   *TranslitArgs
	Filename   string // for r, R, w, W commands
	ExitCode   int    // for q, Q commands

	// range state tracked per-command during execution
	rangeActive bool
	rangeClosed bool
}

// Program is a compiled sed program.
type Program struct {
	Commands []Command
	Labels   map[string]int // label name → command index
	HashN    bool           // true if script starts with #n (sets -n mode)
}

// WriteFiles returns all unique filenames referenced by w commands and s///w flags.
func (p *Program) WriteFiles() []string {
	seen := make(map[string]struct{})
	var files []string

	for i := range p.Commands {
		cmd := &p.Commands[i]
		switch cmd.Type {
		case CmdWriteFile, CmdWriteFirstLine:
			if cmd.Filename != "" {
				if _, ok := seen[cmd.Filename]; !ok {
					seen[cmd.Filename] = struct{}{}
					files = append(files, cmd.Filename)
				}
			}
		case CmdSubstitute:
			if cmd.Subst != nil && cmd.Subst.Flags.WriteFile != "" {
				fn := cmd.Subst.Flags.WriteFile
				if _, ok := seen[fn]; !ok {
					seen[fn] = struct{}{}
					files = append(files, fn)
				}
			}
		}
	}

	return files
}
