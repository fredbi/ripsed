# ripsed Optimization Plan

Draft plan for future performance work. Not for immediate implementation.

## Current State

Benchmarks on ~1MB Go source text (Ryzen 7 5800X) show ripsed at roughly
0.35x–0.78x of GNU sed throughput, depending on workload. The regex-heavy
case (`s/[a-z]Error/ERR/g`) shows the widest gap.

## Direction 1: Internal Optimizations (estimated gain: 10–20%)

Low-hanging fruit identified in the engine hot paths. These are worth doing
regardless of other directions — they reduce constant factors and allocations.

### 1a. Skip redundant FindAllStringSubmatchIndex on global substitutions

`doSubstitute` unconditionally calls `FindAllStringSubmatchIndex` before the
global path calls `ReplaceAllString`, which does its own scan internally.
Gate the `FindAll` behind `!sa.Flags.Global`.

### 1b. Precompute transliterate map

`doTransliterate` rebuilds `map[rune]rune` on every invocation. Move the map
(or a `[256]byte` fast-path table for ASCII) into `TranslitArgs` at compile
time.

### 1c. Replace fmt.Fprintln with direct writes

`outputLine` uses `fmt.Fprintln`, which pulls in reflection. Replace with
`io.WriteString(e.output, s)` + `io.WriteString(e.output, "\n")`, or better,
wrap `e.output` in a `bufio.Writer` once at engine creation.

### 1d. Use strings.Builder for multi-segment concatenation

The nth-occurrence substitution result (`ps[:start] + repl + ps[end:]`) and
the N/G/H commands each do two-step `+` concatenation. A single
`strings.Builder` with `Grow` reduces each to one allocation.

### 1e. Buffered output writer

Wrap `e.output` in a `*bufio.Writer` (flushed at end of `Run`). This batches
syscalls — currently every output line is a separate `Write`.

### 1f. Consider []byte pattern space (larger refactor)

`bufio.Scanner.Text()` copies on every line. Switching to `Bytes()` +
`[]byte`-based pattern space would eliminate per-line copies, but requires
reworking the engine to use `regexp.Regexp` byte methods. This is a bigger
change that touches most of the engine. Probably 5–10% gain on its own,
more when combined with a buffered writer.

## Direction 2: API Improvements (compile-once pattern)

### Current API

```go
api.Run(script string, input io.Reader, output io.Writer, opts ...Option) error
```

The script is parsed + compiled on every call. For repeated use (e.g. a
library consumer processing many files with the same script), this is wasteful.

### Proposed API

```go
// Compile returns a reusable, concurrency-safe program.
func Compile(script string) (*Program, error)
func MustCompile(script string) *Program

// Program.Run executes the compiled program.
func (p *Program) Run(input io.Reader, output io.Writer, opts ...Option) error
```

This mirrors `regexp.Compile` / `regexp.MustCompile`. The existing `Run`
function stays as a convenience wrapper.

**Impact**: Negligible for single-use CLI invocations. Meaningful for library
consumers or benchmarks that measure hot-loop performance without parse
overhead.

**Note**: The benchmark already pre-compiles via the internal API, so this is
an API ergonomics improvement more than a raw performance one. But it matters
for the public API surface.

## Direction 3: Faster Regexp Engine

This is where the real performance gap lives. Go's `regexp` package is
significantly slower than Rust's `regex` crate and C++ RE2, especially on
larger inputs where DFA caching and SIMD prefilters dominate.

### Option 3a: coregex (pure Go, Rust-inspired)

[coregex](https://github.com/coregx/coregex) is a pure Go engine inspired by
Rust's regex crate architecture. Claims 3–3000x over stdlib on favorable
patterns. Multi-engine (Lazy DFA, PikeVM, OnePass, BoundedBacktracker) with
SIMD prefilters (AVX2/SSSE3).

**Pros**:
- Pure Go, no CGO overhead or cross-compilation pain
- Drop-in `regexp` API compatibility (proven against GoAWK test suite)
- Same O(n) guarantees as stdlib
- Actively maintained (last update Feb 2026)

**Cons**:
- Relatively young project — maturity/edge-case risk
- SIMD prefilters hit Go/assembly call overhead ceiling
- Need to verify RE2 syntax compatibility for sed use cases (backreferences
  in replacement strings, character classes, etc.)

**Verdict**: Most promising option for ripsed. Try as a drop-in swap, run the
full test suite, benchmark. Low integration risk since it's API-compatible.

### Option 3b: grafana/regexp (stdlib fork)

[grafana/regexp](https://github.com/grafana/regexp) is a fork of Go's stdlib
`regexp` with performance patches (better onepass detection, optimized
matching).

**Pros**:
- Minimal integration effort — same API, same semantics
- Battle-tested at Grafana scale

**Cons**:
- Modest gains (typically 1.5–3x, not order-of-magnitude)
- Unclear maintenance trajectory — the `speedup` branch hasn't seen recent
  activity

**Verdict**: Easy win if coregex doesn't pan out. Could be a stepping stone.

### Option 3c: rure-go (Rust regex via CGO)

[rure-go](https://github.com/BurntSushi/rure-go) provides CGO bindings to
Rust's regex crate via its C API.

**Pros**:
- Rust regex is the gold standard for performance
- Maintained by @burntsushi

**Cons**:
- CGO call overhead eats gains on small haystacks (sed processes line-by-line)
- Cross-compilation becomes painful (need Rust toolchain + C compiler)
- Breaks `go install` simplicity — users need librust_regex.a
- Subtle semantic differences between Rust regex and RE2 (Rust regex doesn't
  support some RE2 features; RE2 doesn't support some Rust features)
- rure-go itself appears low-activity

**Verdict**: Poor fit for sed workloads. The per-line CGO overhead would
likely negate the engine speed advantage. Might work if we batch entire input
as one haystack, but that changes the sed execution model fundamentally.

### Option 3d: C++ RE2 via CGO

Same idea as 3c but with Google's C++ RE2 library.

**Pros**:
- Exact semantic match (Go's regexp IS RE2)
- Very mature, well-tested

**Cons**:
- Same CGO overhead problem as 3c
- Same cross-compilation pain
- C++ dependency is heavier than Rust (build system, linking)

**Verdict**: Same problems as 3c. Not worth it unless we can batch matching.

### Option 3e: Write a new pure Go engine

Port the Rust regex crate architecture to Go from scratch.

**Pros**:
- Full control over semantics, API, and optimization
- Could become a standalone project benefiting the Go ecosystem
- Opportunity to tailor for sed-specific patterns

**Cons**:
- Massive undertaking (Rust regex is ~50k lines of highly optimized code)
- Multi-year project to reach production quality
- coregex already exists and is attempting exactly this

**Verdict**: Not practical as a ripsed subproject. If coregex matures, it
renders this moot. If coregex stalls, forking/contributing to it is better
than starting from scratch.

## Direction 4: Algorithmic / Architectural (additional ideas)

### 4a. Literal fast-path bypass

For `s/literal/replacement/g` (no regex metacharacters), skip regexp entirely
and use `strings.ReplaceAll` or a hand-rolled Boyer-Moore. The compiler can
detect literal patterns at compile time. This is what Rust's regex crate does
internally (literal optimization), and it's what makes the biggest difference
on common sed workloads.

**Impact**: Potentially huge — most real-world sed scripts use literal or
near-literal patterns. `strings.ReplaceAll` is heavily optimized in Go's
stdlib (uses Rabin-Karp or platform-specific assembly).

### 4b. Parallel line processing

For scripts that don't use hold space, line numbers, or multi-line commands
(N/P/D), lines are independent. Split input into chunks and process in
parallel with goroutines, merging output in order.

**Pros**: Linear speedup on multi-core for simple scripts
**Cons**: Complex implementation, only helps on large inputs, output ordering
adds synchronization cost. Most sed invocations are I/O-bound anyway.

**Verdict**: Interesting but niche. Not a priority.

### 4c. Address caching / skip optimization

For scripts like `/pattern/d`, if the pattern doesn't match for many
consecutive lines, the engine still runs the regexp on every line. A Bloom
filter or prefix check could skip obviously non-matching lines cheaply.

**Verdict**: Marginal gain, high complexity. The regexp engine itself should
handle this via its own prefilter (which is what coregex's SIMD prefilter
does).

## Recommended Roadmap

1. **Phase 1 — Internal optimizations** (1a–1e): Quick wins, no API changes,
   no new dependencies. Expected: 10–20% improvement.

2. **Phase 2 — Literal fast-path** (4a): Detect literal patterns at compile
   time, use `strings.ReplaceAll`. Expected: 2–5x on literal-heavy scripts
   (the most common case).

3. **Phase 3 — API** (Direction 2): Add `Compile`/`MustCompile` public API.

4. **Phase 4 — Regexp engine swap** (3a or 3b): Try coregex as a drop-in.
   If it passes the test suite and benchmarks well, adopt it. Fall back to
   grafana/regexp if issues arise.

Phase 1 + 2 alone should close most of the gap with GNU sed on typical
workloads. Phase 4 would push ripsed ahead on regex-heavy scripts.
