package engine

import (
	"fmt"
	"io"
	"strings"
)

// Explain writes an annotated version of the compiled program to w.
//
// Each command is emitted on its own line with its reconstructed source
// and a comment describing what the command does.
func Explain(prog *Program, w io.Writer) error {
	var b strings.Builder
	depth := 0

	if prog.HashN {
		b.WriteString("#n")
		b.WriteString(pad("#n"))
		b.WriteString("# suppress auto-print (quiet mode)\n")
	}

	for i := range prog.Commands {
		cmd := &prog.Commands[i]

		// Decrease indent before printing }
		if cmd.Type == CmdBlockEnd && depth > 0 {
			depth--
		}

		source, comment := formatCommand(cmd)
		if source == "" && comment == "" {
			continue
		}

		indent := strings.Repeat("  ", depth)
		addr := formatAddresses(cmd)

		line := indent + addr + source
		if comment != "" {
			b.WriteString(line)
			b.WriteString(pad(line))
			b.WriteString("# ")
			b.WriteString(comment)
			b.WriteByte('\n')
		} else {
			b.WriteString(line)
			b.WriteByte('\n')
		}

		// Increase indent after printing {
		if cmd.Type == CmdBlock {
			depth++
		}
	}

	// End-of-script annotation
	if shouldAnnotateEnd(prog) {
		b.WriteString("# (implicit: print pattern space, read next input line, restart script)\n")
	}

	_, err := io.WriteString(w, b.String())

	return err
}

// pad returns enough spaces to align the comment column.
// Target column is 24; minimum gap is 2 spaces.
func pad(line string) string {
	const target = 24
	const minGap = 2
	return strings.Repeat(" ", max(target-len(line), minGap))
}

func formatAddr(a *Address) string {
	if a == nil {
		return ""
	}

	switch a.Type {
	case AddrLine:
		return fmt.Sprintf("%d", a.Line)
	case AddrLast:
		return "$"
	case AddrRegex:
		return "/" + a.Regex.String() + "/"
	case AddrEmptyLine:
		return "/^$/"
	case AddrStep:
		return fmt.Sprintf("%d~%d", a.First, a.Step)
	default:
		return ""
	}
}

func formatAddresses(cmd *Command) string {
	a1 := formatAddr(cmd.Addr1)
	a2 := formatAddr(cmd.Addr2)

	var s string
	switch {
	case a1 == "" && a2 == "":
		s = ""
	case a2 == "":
		s = a1
	default:
		s = a1 + "," + a2
	}

	if cmd.Negated {
		s += "!"
	}

	if s != "" {
		s += " "
	}

	return s
}

func formatCommand(cmd *Command) (source, comment string) {
	switch cmd.Type {
	case CmdDelete:
		return "d", "delete pattern space, restart cycle"
	case CmdDeleteFirstLine:
		return "D", "delete up to first newline, restart cycle with remainder"
	case CmdPrint:
		return "p", "print pattern space"
	case CmdPrintFirstLine:
		return "P", "print up to first newline in pattern space"
	case CmdNext:
		return "n", "print pattern space (unless -n), read next line"
	case CmdNextAppend:
		return "N", "append next line to pattern space (with \\n)"
	case CmdGetHold:
		return "g", "overwrite pattern space with hold space"
	case CmdGetHoldAppend:
		return "G", "append hold space to pattern space (with \\n)"
	case CmdPutHold:
		return "h", "overwrite hold space with pattern space"
	case CmdPutHoldAppend:
		return "H", "append pattern space to hold space (with \\n)"
	case CmdExchange:
		return "x", "swap pattern space and hold space"
	case CmdZap:
		return "z", "clear pattern space"
	case CmdPrintLineNum:
		return "=", "print current line number"
	case CmdList:
		return "l", "print pattern space unambiguously (show \\t, etc.)"

	case CmdQuit:
		s := "q"
		c := "quit, print pattern space"
		if cmd.ExitCode != 0 {
			s = fmt.Sprintf("q %d", cmd.ExitCode)
			c = fmt.Sprintf("quit with exit code %d, print pattern space", cmd.ExitCode)
		}
		return s, c
	case CmdQuitNoprint:
		s := "Q"
		c := "quit, discard pattern space"
		if cmd.ExitCode != 0 {
			s = fmt.Sprintf("Q %d", cmd.ExitCode)
			c = fmt.Sprintf("quit with exit code %d, discard pattern space", cmd.ExitCode)
		}
		return s, c

	case CmdBranch:
		if cmd.Label == "" {
			return "b", "jump to end of script"
		}
		return "b " + cmd.Label, fmt.Sprintf("jump to :%s", cmd.Label)
	case CmdBranchIfSub:
		if cmd.Label == "" {
			return "t", "if last s/// succeeded, jump to end of script"
		}
		return "t " + cmd.Label, fmt.Sprintf("if last s/// succeeded, jump to :%s", cmd.Label)
	case CmdBranchIfNotSub:
		if cmd.Label == "" {
			return "T", "if last s/// failed, jump to end of script"
		}
		return "T " + cmd.Label, fmt.Sprintf("if last s/// failed, jump to :%s", cmd.Label)
	case CmdLabel:
		return ":" + cmd.Label, fmt.Sprintf("label %q", cmd.Label)

	case CmdSubstitute:
		return formatSubstitute(cmd.Subst)
	case CmdTransliterate:
		return formatTransliterate(cmd.Translit)

	case CmdAppendText:
		return "a " + cmd.Text, fmt.Sprintf("append %q after current line in output", cmd.Text)
	case CmdInsertText:
		return "i " + cmd.Text, fmt.Sprintf("insert %q before current line in output", cmd.Text)
	case CmdChangeText:
		return "c " + cmd.Text, fmt.Sprintf("replace line(s) with %q", cmd.Text)

	case CmdReadFile:
		return "r " + cmd.Filename, fmt.Sprintf("append contents of %q after current line", cmd.Filename)
	case CmdReadFileLine:
		return "R " + cmd.Filename, fmt.Sprintf("append one line from %q after current line", cmd.Filename)
	case CmdWriteFile:
		return "w " + cmd.Filename, fmt.Sprintf("write pattern space to %q", cmd.Filename)
	case CmdWriteFirstLine:
		return "W " + cmd.Filename, fmt.Sprintf("write first line of pattern space to %q", cmd.Filename)

	case CmdBlock:
		return "{", "begin block"
	case CmdBlockEnd:
		return "}", "end block"

	case CmdComment:
		return "#" + cmd.Text, ""

	default:
		return "", ""
	}
}

func formatSubstitute(s *SubstArgs) (source, comment string) {
	if s == nil {
		return "s///", "substitute"
	}

	var flags strings.Builder
	if s.Flags.Global {
		flags.WriteByte('g')
	}
	if s.Flags.NthOccurrence > 0 {
		fmt.Fprintf(&flags, "%d", s.Flags.NthOccurrence)
	}
	if s.Flags.Print {
		flags.WriteByte('p')
	}
	if s.Flags.CaseInsensitive {
		flags.WriteByte('i')
	}
	if s.Flags.WriteFile != "" {
		flags.WriteString("w " + s.Flags.WriteFile)
	}

	source = fmt.Sprintf("s/%s/%s/%s", s.PatternStr, s.ReplacementStr, flags.String())

	// Build comment
	var parts []string
	parts = append(parts, fmt.Sprintf("substitute: replace /%s/ with %q", s.PatternStr, s.ReplacementStr))
	if s.Flags.Global {
		parts = append(parts, "globally")
	}
	if s.Flags.NthOccurrence > 0 {
		parts = append(parts, fmt.Sprintf("occurrence %d", s.Flags.NthOccurrence))
	}
	if s.Flags.CaseInsensitive {
		parts = append(parts, "case-insensitive")
	}
	if s.Flags.Print {
		parts = append(parts, "print if matched")
	}

	comment = strings.Join(parts, ", ")

	return source, comment
}

func formatTransliterate(tr *TranslitArgs) (source, comment string) {
	if tr == nil {
		return "y///", "transliterate"
	}

	from := string(tr.From)
	to := string(tr.To)
	source = fmt.Sprintf("y/%s/%s/", from, to)
	comment = fmt.Sprintf("transliterate: map each char in %q to %q", from, to)

	return source, comment
}

func shouldAnnotateEnd(prog *Program) bool {
	if len(prog.Commands) == 0 {
		return false
	}

	last := prog.Commands[len(prog.Commands)-1]
	switch last.Type {
	case CmdDelete, CmdDeleteFirstLine, CmdQuit, CmdQuitNoprint:
		return false
	}

	return true
}
