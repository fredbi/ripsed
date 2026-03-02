package engine

import "unicode/utf8"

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

	result := make([]byte, 0, len(ps))

	i = 0
	for i < len(ps) {
		r, size := utf8.DecodeRune(ps[i:])
		if to, ok := ta.runeMap[r]; ok {
			result = utf8.AppendRune(result, to)
		} else {
			result = utf8.AppendRune(result, r)
		}
		i += size
	}

	e.patternSpace = result
}
