package sed

import (
	"fmt"
	"io"
	"sync"

	engine "github.com/fredbi/ripsed/internal/sed-engine"
)

// Engine holds a compiled sed program and can execute it.
//
// An Engine may be used concurrently from multiple goroutines,
// but callers who need ExitCode must not overlap Run and ExitCode calls.
type Engine struct {
	mu       sync.Mutex
	prog     *engine.Program
	exitCode int
}

// Parse compiles a sed script into an Engine.
func Parse(script string) (*Engine, error) {
	prog, err := engine.Compile(script)
	if err != nil {
		return nil, err
	}

	return &Engine{prog: prog}, nil
}

// MustParse compiles a sed script into an Engine, panicking on error.
func MustParse(script string) *Engine {
	e, err := Parse(script)
	if err != nil {
		panic(fmt.Sprintf("sed.MustParse: %v", err))
	}

	return e
}

// ExitCode returns the exit code requested by the last q/Q command,
// or 0 if no explicit exit code was set. Call this after Run returns.
func (e *Engine) ExitCode() int {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.exitCode
}

// Run executes the compiled program, reading from input and writing to output.
// The #n directive in the script is honored (enables quiet mode).
//
// If the script uses q/Q with a non-zero exit code, Run still returns nil.
// Use ExitCode to retrieve the value after Run returns.
func (e *Engine) Run(input io.Reader, output io.Writer, opts ...Option) error {
	var o options
	for _, fn := range opts {
		fn(&o)
	}

	quiet := o.quiet || e.prog.HashN

	eng := engine.NewEngine(e.prog, output, quiet)
	if err := eng.Run([]io.Reader{input}); err != nil {
		return err
	}

	e.mu.Lock()
	e.exitCode = eng.ExitCode()
	e.mu.Unlock()

	return nil
}

// Explain writes an annotated, commented version of the compiled script to output.
func (e *Engine) Explain(output io.Writer) error {
	return engine.Explain(e.prog, output)
}

// Run compiles and executes a sed script in one shot, reading from input and writing to output.
func Run(script string, input io.Reader, output io.Writer, opts ...Option) error {
	e, err := Parse(script)
	if err != nil {
		return err
	}

	return e.Run(input, output, opts...)
}

// Explain compiles a sed script and writes an annotated, commented version to output.
func Explain(script string, output io.Writer) error {
	e, err := Parse(script)
	if err != nil {
		return err
	}

	return e.Explain(output)
}
