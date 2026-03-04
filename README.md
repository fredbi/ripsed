# ripsed

A modernized `sed` clone in Go, powered by RE2 regular expressions.

Inspired by `ripgrep`: keep things fast, predictable, and free of legacy quirks.

## Features

- Full RE2 regexp engine (no PCRE/backtracking surprises, no BRE/ERE/POSIX headache)
- All standard GNU `sed` commands: substitution, transliteration, branching, hold space, blocks, file I/O
- In-place editing with optional backup suffix
- Long-form command names for readable scripts (`substitute`, `delete`, `branch`, ...)
- Script explainer: annotate any sed script with comments describing what each command does
- Usable as a Go library or CLI
- Lean dependencies: only `golang.org/x/term` beyond stdlib

## Installation

```bash
go install github.com/fredbi/ripsed@latest
```

## Quick Examples

```bash
# Basic substitution
ripsed 's/foo/bar/' input.txt

# Global, case-insensitive replace
ripsed 's/hello/world/gi' input.txt

# Delete lines matching a pattern
ripsed '/^#/d' config.txt

# Print only matching lines (quiet + print)
ripsed -n '/error/p' log.txt
```

See [docs/examples.md](docs/examples.md) for more CLI and Go API examples.

## Go API

```go
import "github.com/fredbi/ripsed/sed"
```

### Run a script

```go
var out bytes.Buffer
err := sed.Run(`s/foo/bar/g`, strings.NewReader(input), &out)
```

### Compile once, run many times

```go
engine, err := sed.Parse(`s/foo/bar/g`)
var out bytes.Buffer
err = engine.Run(strings.NewReader(input), &out)
```

### Explain a script

```go
var out bytes.Buffer
err := sed.Explain(`1!G;h;$!d`, &out)
fmt.Print(out.String())
```

Options: `sed.Quiet()`, `engine.ExitCode()`.
See [docs/examples.md](docs/examples.md) for full API usage.

## Documentation

- [Command Reference](docs/commands.md) — all commands, address types, long-form aliases, script explainer
- [Usage Examples](docs/examples.md) — CLI flags, examples, Go API snippets
- [Optimization Plan](docs/optimization-plan.md) — performance roadmap

## License

MIT
