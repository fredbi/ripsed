package engine

import (
	"bytes"
	"slices"
)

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
		// Quick check: skip ReplaceAll entirely if no match.
		if !sa.Pattern.Match(ps) {
			return false
		}
		result := sa.Pattern.ReplaceAll(ps, sa.Replacement)
		if bytes.Equal(result, ps) {
			return false
		}
		e.patternSpace = result
		return true
	}

	// Non-global: need to find all match positions to select the nth.
	locs := sa.Pattern.FindAllSubmatchIndex(ps, -1)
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
	replacement := sa.Pattern.ReplaceAll(matched, sa.Replacement)

	e.scratch = slices.Grow(e.scratch[:0], matchStart+len(replacement)+len(ps)-matchEnd)
	e.scratch = append(e.scratch, ps[:matchStart]...)
	e.scratch = append(e.scratch, replacement...)
	e.scratch = append(e.scratch, ps[matchEnd:]...)
	e.patternSpace, e.scratch = e.scratch, e.patternSpace

	return true
}

// doSubstituteLiteral handles substitution using byte operations only.
// Called when both pattern and replacement are literal (no regex, no backrefs).
func (e *Engine) doSubstituteLiteral(sa *SubstArgs, ps []byte) bool {
	pat := sa.LiteralPattern
	repl := sa.Replacement

	if sa.Flags.Global {
		if !bytes.Contains(ps, pat) {
			return false
		}
		result := bytes.ReplaceAll(ps, pat, repl)
		if bytes.Equal(result, ps) {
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
		idx := bytes.Index(ps, pat)
		if idx < 0 {
			return false
		}
		e.scratch = slices.Grow(e.scratch[:0], len(ps)-len(pat)+len(repl))
		e.scratch = append(e.scratch, ps[:idx]...)
		e.scratch = append(e.scratch, repl...)
		e.scratch = append(e.scratch, ps[idx+len(pat):]...)
		e.patternSpace, e.scratch = e.scratch, e.patternSpace
		return true
	}

	// Nth occurrence: walk through matches.
	off := 0
	for i := 1; i <= nth; i++ {
		idx := bytes.Index(ps[off:], pat)
		if idx < 0 {
			return false
		}
		if i == nth {
			pos := off + idx
			e.scratch = slices.Grow(e.scratch[:0], len(ps)-len(pat)+len(repl))
			e.scratch = append(e.scratch, ps[:pos]...)
			e.scratch = append(e.scratch, repl...)
			e.scratch = append(e.scratch, ps[pos+len(pat):]...)
			e.patternSpace, e.scratch = e.scratch, e.patternSpace
			return true
		}
		off += idx + len(pat)
	}

	return false
}
