package sed

import "strings"

// doSubstitute performs the s command on the engine's pattern space.
// Returns true if a substitution was made.
func (e *Engine) doSubstitute(cmd *Command) bool {
	sa := cmd.Subst
	ps := e.patternSpace

	// Literal fast-path: bypass regexp entirely for plain string patterns.
	if sa.IsLiteral {
		return e.doSubstituteLiteral(sa, ps)
	}

	if sa.Flags.Global {
		// Quick check: skip ReplaceAllString entirely if no match.
		if !sa.Pattern.MatchString(ps) {
			return false
		}
		result := sa.Pattern.ReplaceAllString(ps, sa.Replacement)
		if result == ps {
			return false
		}
		e.patternSpace = result
		return true
	}

	// Non-global: need to find all match positions to select the nth.
	locs := sa.Pattern.FindAllStringSubmatchIndex(ps, -1)
	if len(locs) == 0 {
		return false
	}

	nth := sa.Flags.NthOccurrence
	if nth == 0 {
		nth = 1
	}

	if nth > len(locs) {
		return false
	}

	matchIdx := nth - 1
	loc := locs[matchIdx]
	matchStart := loc[0]
	matchEnd := loc[1]

	// Build replacement for this specific match
	matched := ps[matchStart:matchEnd]
	replacement := sa.Pattern.ReplaceAllString(matched, sa.Replacement)

	var b strings.Builder
	b.Grow(matchStart + len(replacement) + len(ps) - matchEnd)
	b.WriteString(ps[:matchStart])
	b.WriteString(replacement)
	b.WriteString(ps[matchEnd:])
	e.patternSpace = b.String()

	return true
}

// doSubstituteLiteral handles substitution using string operations only.
// Called when both pattern and replacement are literal (no regex, no backrefs).
func (e *Engine) doSubstituteLiteral(sa *SubstArgs, ps string) bool {
	pat := sa.LiteralPattern
	repl := sa.Replacement

	if sa.Flags.Global {
		if !strings.Contains(ps, pat) {
			return false
		}
		result := strings.ReplaceAll(ps, pat, repl)
		if result == ps {
			return false
		}
		e.patternSpace = result
		return true
	}

	nth := sa.Flags.NthOccurrence
	if nth == 0 {
		nth = 1
	}

	if nth == 1 {
		// Common case: replace first occurrence.
		idx := strings.Index(ps, pat)
		if idx < 0 {
			return false
		}
		var b strings.Builder
		b.Grow(len(ps) - len(pat) + len(repl))
		b.WriteString(ps[:idx])
		b.WriteString(repl)
		b.WriteString(ps[idx+len(pat):])
		e.patternSpace = b.String()
		return true
	}

	// Nth occurrence: walk through matches.
	off := 0
	for i := 1; i <= nth; i++ {
		idx := strings.Index(ps[off:], pat)
		if idx < 0 {
			return false
		}
		if i == nth {
			pos := off + idx
			var b strings.Builder
			b.Grow(len(ps) - len(pat) + len(repl))
			b.WriteString(ps[:pos])
			b.WriteString(repl)
			b.WriteString(ps[pos+len(pat):])
			e.patternSpace = b.String()
			return true
		}
		off += idx + len(pat)
	}

	return false
}
