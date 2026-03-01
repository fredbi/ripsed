package sed

// doSubstitute performs the s command on the engine's pattern space.
// Returns true if a substitution was made.
func (e *Engine) doSubstitute(cmd *Command) bool {
	sa := cmd.Subst
	ps := e.patternSpace

	locs := sa.Pattern.FindAllStringSubmatchIndex(ps, -1)
	if len(locs) == 0 {
		return false
	}

	if sa.Flags.Global {
		// Replace all occurrences
		result := sa.Pattern.ReplaceAllString(ps, sa.Replacement)
		if result == ps {
			return false
		}
		e.patternSpace = result
		return true
	}

	// Replace specific occurrence (default: first, or nth)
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

	e.patternSpace = ps[:matchStart] + replacement + ps[matchEnd:]

	return true
}
