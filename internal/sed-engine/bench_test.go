package engine_test

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/fredbi/ripsed/internal/sed-engine"
)

var (
	benchInput     string
	benchInputOnce sync.Once
)

// loadBenchInput concatenates all .go files in the repo, then repeats
// the block until we have ~1 MB of realistic Go source text.
func loadBenchInput(b *testing.B) string {
	b.Helper()

	benchInputOnce.Do(func() {
		// find repo root (two levels up from internal/sed/)
		root, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			b.Fatalf("abs: %v", err)
		}

		var buf strings.Builder
		err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				base := info.Name()
				if base == ".git" || base == "vendor" || base == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if filepath.Ext(path) != ".go" {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			buf.Write(data)
			return nil
		})
		if err != nil {
			b.Fatalf("walk: %v", err)
		}

		block := buf.String()
		if len(block) == 0 {
			b.Fatal("no .go files found")
		}

		// repeat until ~1 MB
		const target = 1 << 20
		var big strings.Builder
		big.Grow(target + len(block))
		for big.Len() < target {
			big.WriteString(block)
		}
		benchInput = big.String()
	})

	return benchInput
}

var benchCases = []struct {
	name   string
	script string
}{
	{"LiteralSubst", `s/func/FUNC/g`},
	{"RegexSubst", `s/[a-z]Error/ERR/g`},
	{"DeleteBlank", `/^$/d`},
	{"NegatedDelete", `/^package/!d`},
	{"Transliterate", `y/abcdefghijklm/ABCDEFGHIJKLM/`},
	{"NthOccurrence", `s/e/E/3`},
}

func BenchmarkRipsed(b *testing.B) {
	input := loadBenchInput(b)

	for _, tc := range benchCases {
		prog, err := engine.Compile(tc.script)
		if err != nil {
			b.Fatalf("compile %q: %v", tc.script, err)
		}

		b.Run(tc.name, func(b *testing.B) {
			b.SetBytes(int64(len(input)))
			b.ResetTimer()

			for range b.N {
				eng := engine.NewEngine(prog, io.Discard, false)
				if err := eng.Run([]io.Reader{strings.NewReader(input)}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkGNUSed(b *testing.B) {
	sedPath := "/usr/bin/sed"
	if _, err := os.Stat(sedPath); err != nil {
		b.Skip("GNU sed not found at " + sedPath)
	}

	input := loadBenchInput(b)

	for _, tc := range benchCases {
		b.Run(tc.name, func(b *testing.B) {
			b.SetBytes(int64(len(input)))
			b.ResetTimer()

			for range b.N {
				cmd := exec.Command(sedPath, tc.script)
				cmd.Stdin = strings.NewReader(input)
				cmd.Stdout = io.Discard

				if err := cmd.Run(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
