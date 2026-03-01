package sed

import "strings"

// doTransliterate performs the y command on the engine's pattern space.
func (e *Engine) doTransliterate(cmd *Command) {
	ta := cmd.Translit

	// Build a rune replacement map
	m := make(map[rune]rune, len(ta.From))
	for i, from := range ta.From {
		m[from] = ta.To[i]
	}

	var b strings.Builder
	b.Grow(len(e.patternSpace))

	for _, r := range e.patternSpace {
		if to, ok := m[r]; ok {
			b.WriteRune(to)
		} else {
			b.WriteRune(r)
		}
	}

	e.patternSpace = b.String()
}
