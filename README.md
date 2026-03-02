# ripsed

A modernized `sed` clone in Go, powered by RE2 regular expressions.

Inspired by ripgrep's philosophy: keep things fast, predictable, and free of legacy quirks.

## Features

- Full RE2 regexp engine (no PCRE/backtracking surprises)
- No BRE/ERE/POSIX headache, with the ones that must quoted, the ones that must not etc.

- Supports all standard sed commands: substitution, transliteration, branching, hold space, blocks, file I/O
- In-place editing with optional backup suffix

- Opt-in long-form command names for readable scripts (`substitute`, `delete`, `branch`, ...)
- Script explainer: annotate any sed script with comments describing what each command does

- Usable as a go library or CLI
- Lean dependencies: only `golang.org/x/term` beyond stdlib

## Installation

```bash
go install github.com/fredbi/ripsed@latest
```

## CLI usage

```
ripsed [options] [script] [file...]
```

| Flag | Description |
|------|-------------|
| `-e <script>` | Add script to commands (repeatable) |
| `-f <file>` | Read script from file (repeatable) |
| `-n` | Suppress automatic printing (quiet mode) |
| `-i` | Edit files in-place |
| `-suffix <ext>` | Backup suffix for in-place editing (e.g. `.bak`) |
| `-E` | Extended regex (default, no-op — RE2 is always extended) |
| `-version` | Print version and exit |

Reads from stdin when no files are given.

## Examples

```bash
# Basic substitution
ripsed 's/foo/bar/' input.txt

# Global, case-insensitive replace
ripsed 's/hello/world/gi' input.txt

# Delete lines matching a pattern
ripsed '/^#/d' config.txt

# Print only matching lines (quiet + print)
ripsed -n '/error/p' log.txt

# Range addressing
ripsed '2,5d' input.txt
ripsed '/BEGIN/,/END/d' input.txt

# In-place edit with backup
ripsed -i -suffix .bak 's/old/new/g' file.txt

# Reverse all lines (hold space idiom)
ripsed '1!G;h;$!d' input.txt

# Using long-form commands
ripsed 'substitute/foo/bar/g' input.txt
```

## Long-form commands

ripsed extends sed syntax with readable command names. Use them anywhere you'd use single-char commands:

| Short | Long form(s) |
|-------|--------------|
| `s` | `substitute`, `subst`, `sub` |
| `y` | `transliterate`, `translit`, `tr` |
| `d` | `delete`, `del` |
| `D` | `delete_first` |
| `p` | `print` |
| `P` | `print_first` |
| `q` | `quit` |
| `Q` | `quit_silent` |
| `a` | `append` |
| `i` | `insert` |
| `c` | `change` |
| `n` | `next` |
| `N` | `next_append` |
| `g` | `get`, `get_hold` |
| `G` | `get_append`, `get_hold_append` |
| `h` | `hold`, `put_hold` |
| `H` | `hold_append`, `put_hold_append` |
| `x` | `exchange`, `xchg` |
| `z` | `zap`, `clear` |
| `b` | `branch` |
| `t` | `branch_if_sub` |
| `T` | `branch_if_not_sub` |
| `:` | `label` |
| `=` | `line_number` |
| `l` | `list` |
| `r` | `read`, `read_file` |
| `R` | `read_line`, `read_file_line` |
| `w` | `write`, `write_file` |
| `W` | `write_first`, `write_file_first` |

## Script explainer

ripsed can annotate sed scripts with comments explaining what each command does,
including implicit behavior like auto-print and cycle restarts.

Given a one-liner like `1!G;h;$!d`, the explainer produces:

```
1! G                    # append hold space to pattern space (with \n)
h                       # overwrite hold space with pattern space
$! d                    # delete pattern space, restart cycle
```

This is available via the Go API (see below).

## Go API

Use ripsed as a library:

```go
import "github.com/fredbi/ripsed/sed"
```

### Run a script

```go
var out bytes.Buffer
err := sed.Run(`s/foo/bar/g`, strings.NewReader(input), &out)
```

Options: `sed.Quiet()` suppresses automatic printing (equivalent to `-n`).

### Compile once, run many times

```go
engine, err := sed.Parse(`s/foo/bar/g`)
// or: engine := sed.MustParse(`s/foo/bar/g`)

var out bytes.Buffer
err = engine.Run(strings.NewReader(input), &out)
```

### Comment a script

```go
var out bytes.Buffer
err := sed.Comment(`1!G;h;$!d`, &out)
fmt.Print(out.String())
```

Compiles the script and writes an annotated version with `#` comments
describing each command and its side effects.

## Supported commands

All standard sed commands are implemented:

| Command | Description |
|---------|-------------|
| `s/pat/repl/flags` | Substitute (flags: `g`, `p`, `i`/`I`, `1`-`9`, `w file`) |
| `y/src/dst/` | Transliterate characters |
| `d`, `D` | Delete pattern space / first line |
| `p`, `P` | Print pattern space / first line |
| `q [N]`, `Q [N]` | Quit with optional exit code |
| `a text`, `i text`, `c text` | Append / insert / change text |
| `n`, `N` | Next line / append next line |
| `g`, `G` | Get hold space (overwrite / append) |
| `h`, `H` | Put to hold space (overwrite / append) |
| `x` | Exchange pattern and hold spaces |
| `z` | Zap (clear) pattern space |
| `b label`, `t label`, `T label` | Branch / branch-if-substituted / branch-if-not |
| `:label` | Define branch target |
| `=` | Print line number |
| `l` | List pattern space (unambiguous) |
| `r file`, `R file` | Read file / one line from file |
| `w file`, `W file` | Write pattern space / first line to file |
| `{ ... }` | Command block |
| `#` | Comment |

## Address types

| Syntax | Meaning |
|--------|---------|
| `N` | Line number |
| `$` | Last line |
| `/regex/` | Lines matching regex |
| `first~step` | Every step-th line starting at first (e.g. `0~2` = even lines) |
| `addr1,addr2` | Range (inclusive) |
| `addr!` | Negation |

## License

MIT
