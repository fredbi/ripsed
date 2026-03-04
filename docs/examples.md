# Examples

## CLI Usage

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

### Basic Examples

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

### Range Addressing

```bash
# Delete lines 2 through 5
ripsed '2,5d' input.txt

# Delete between patterns
ripsed '/BEGIN/,/END/d' input.txt
```

### In-Place Editing

```bash
# In-place edit with backup
ripsed -i -suffix .bak 's/old/new/g' file.txt
```

### Advanced Idioms

```bash
# Reverse all lines (hold space idiom)
ripsed '1!G;h;$!d' input.txt
```

### Long-Form Commands

```bash
# Using long-form command names
ripsed 'substitute/foo/bar/g' input.txt
```

See [commands.md](commands.md) for the full list of long-form aliases.

## Go API

```go
import "github.com/fredbi/ripsed/sed"
```

### Run a Script

```go
var out bytes.Buffer
err := sed.Run(`s/foo/bar/g`, strings.NewReader(input), &out)
```

`sed.Quiet()` suppresses automatic printing (equivalent to `-n`).

### Compile Once, Run Many Times

```go
engine, err := sed.Parse(`s/foo/bar/g`)
// or: engine := sed.MustParse(`s/foo/bar/g`)

var out bytes.Buffer
err = engine.Run(strings.NewReader(input), &out)
```

`engine.ExitCode()` returns the exit code set by the last `q`/`Q` command,
or `0` if none was set.

### Explain a Script

```go
var out bytes.Buffer
err := sed.Explain(`1!G;h;$!d`, &out)
fmt.Print(out.String())
```

Compiles the script and writes an annotated version with `#` comments
describing each command and its side effects.
