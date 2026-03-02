package sed

// Option configures a sed execution.
type Option func(*options)

type options struct {
	quiet bool
}

// Quiet suppresses automatic printing of the pattern space (equivalent to -n).
func Quiet() Option {
	return func(o *options) { o.quiet = true }
}
