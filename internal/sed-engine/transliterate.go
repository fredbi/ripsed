package engine

import (
	"slices"
	"unicode/utf8"
)

// doTransliterate performs the y command on the engine's pattern space.
func (e *Engine) doTransliterate(cmd *Command) {
	ta := cmd.Translit
	ps := e.patternSpace

	// Quick scan: if no rune needs transliteration, avoid allocating.
	needsChange := false
	i := 0
	for i < len(ps) {
		r, size := utf8.DecodeRune(ps[i:])
		if _, ok := ta.runeMap[r]; ok {
			needsChange = true
			break
		}
		i += size
	}
	if !needsChange {
		return
	}

	e.scratch = slices.Grow(e.scratch[:0], len(ps))

	i = 0
	for i < len(ps) {
		r, size := utf8.DecodeRune(ps[i:])
		if to, ok := ta.runeMap[r]; ok {
			e.scratch = utf8.AppendRune(e.scratch, to)
		} else {
			e.scratch = utf8.AppendRune(e.scratch, r)
		}
		i += size
	}

	e.patternSpace, e.scratch = e.scratch, e.patternSpace
}
