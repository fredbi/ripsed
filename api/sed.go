package api

import (
	"fmt"
	"io"

	ised "github.com/fredbi/ripsed/internal/sed"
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

// Run compiles and executes a sed script, reading from input and writing to output.
// The #n directive in the script is honored (enables quiet mode).
func Run(script string, input io.Reader, output io.Writer, opts ...Option) error {
	var o options
	for _, fn := range opts {
		fn(&o)
	}

	prog, err := ised.Compile(script)
	if err != nil {
		return err
	}

	quiet := o.quiet || prog.HashN

	engine := ised.NewEngine(prog, output, quiet)
	if err := engine.Run([]io.Reader{input}); err != nil {
		return err
	}

	if code := engine.ExitCode(); code != 0 {
		return &ExitError{Code: code}
	}

	return nil
}
