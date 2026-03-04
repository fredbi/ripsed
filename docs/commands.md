# Command Reference

## Supported Commands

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

## Address Types

| Syntax | Meaning |
|--------|---------|
| `N` | Line number |
| `$` | Last line |
| `/regex/` | Lines matching regex |
| `first~step` | Every step-th line starting at first (e.g. `0~2` = even lines) |
| `addr1,addr2` | Range (inclusive) |
| `addr!` | Negation |

## Long-Form Command Aliases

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

## Script Explainer

ripsed can annotate sed scripts with comments explaining what each command does,
including implicit behavior like auto-print and cycle restarts.

Given a one-liner like `1!G;h;$!d`, the explainer produces:

```
1! G                    # append hold space to pattern space (with \n)
h                       # overwrite hold space with pattern space
$! d                    # delete pattern space, restart cycle
```

This is available both via the CLI and the Go API (`sed.Explain`).
See [examples](examples.md) for usage.
