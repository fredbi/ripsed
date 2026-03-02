package api

import (
	"fmt"
	"io"

	"github.com/fredbi/ripsed/internal/sed"
)

// ExitError is returned when a q/Q command requests a non-zero exit code.
type ExitError struct{ Code int }

func (e *ExitError) Error() string {
	return fmt.Sprintf("exit code %d", e.Code)
}

// Option configures a sed execution.
type Option func(*options)

type options struct {
	quiet bool
}

// Quiet suppresses automatic printing of the pattern space (equivalent to -n).
func Quiet() Option {
	return func(o *options) { o.quiet = true }
}

// Engine holds a compiled sed program and can execute it.
type Engine struct {
	prog *sed.Program
}

// Parse compiles a sed script into an Engine.
func Parse(script string) (*Engine, error) {
	prog, err := sed.Compile(script)
	if err != nil {
		return nil, err
	}

	return &Engine{prog: prog}, nil
}

// MustParse compiles a sed script into an Engine, panicking on error.
func MustParse(script string) *Engine {
	e, err := Parse(script)
	if err != nil {
		panic(fmt.Sprintf("api.MustParse: %v", err))
	}

	return e
}

// Run executes the compiled program, reading from input and writing to output.
// The #n directive in the script is honored (enables quiet mode).
func (e *Engine) Run(input io.Reader, output io.Writer, opts ...Option) error {
	var o options
	for _, fn := range opts {
		fn(&o)
	}

	quiet := o.quiet || e.prog.HashN

	eng := sed.NewEngine(e.prog, output, quiet)
	if err := eng.Run([]io.Reader{input}); err != nil {
		return err
	}

	if code := eng.ExitCode(); code != 0 {
		return &ExitError{Code: code}
	}

	return nil
}

// Comment writes an annotated, commented version of the compiled script to output.
func (e *Engine) Comment(output io.Writer) error {
	return sed.Explain(e.prog, output)
}

// Run compiles and executes a sed script in one shot, reading from input and writing to output.
func Run(script string, input io.Reader, output io.Writer, opts ...Option) error {
	e, err := Parse(script)
	if err != nil {
		return err
	}

	return e.Run(input, output, opts...)
}

// Comment compiles a sed script and writes an annotated, commented version to output.
func Comment(script string, output io.Writer) error {
	e, err := Parse(script)
	if err != nil {
		return err
	}

	return e.Comment(output)
}
