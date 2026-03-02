package cmd

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/fredbi/ripsed/internal/sed-engine"
	"golang.org/x/term"
)

// Version is set at build time via ldflags.
var Version = "dev"

// stringSlice implements flag.Value for repeatable string flags (-e, -f).
type stringSlice []string

func (s *stringSlice) String() string { return strings.Join(*s, ", ") }
func (s *stringSlice) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func Run() int {
	var (
		quiet        bool
		silent       bool
		expressions  stringSlice
		scriptFiles  stringSlice
		inPlace      bool
		backupSuffix string
		version      bool
		extendedRE   bool
	)

	flag.BoolVar(&quiet, "n", false, "suppress automatic printing of pattern space")
	flag.BoolVar(&silent, "silent", false, "same as -n")
	flag.Var(&expressions, "e", "add the script to the commands to be executed")
	flag.Var(&scriptFiles, "f", "add the contents of script-file to the commands to be executed")
	flag.BoolVar(&inPlace, "i", false, "edit files in place")
	flag.StringVar(&backupSuffix, "suffix", "", "backup suffix for in-place editing (e.g. .bak)")
	flag.BoolVar(&extendedRE, "E", false, "use extended regular expressions (default, no-op)")
	flag.BoolVar(&version, "version", false, "print version and exit")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: ripsed [options] [script] [file...]\n\n")
		fmt.Fprintf(os.Stderr, "A stream editor inspired by GNU sed, powered by coregex (SIMD-accelerated RE2).\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	if version {
		fmt.Printf("ripsed version %s\n", Version)
		return 0
	}

	if silent {
		quiet = true
	}

	args := flag.Args()

	script, fileArgs, err := collectScript([]string(expressions), []string(scriptFiles), args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ripsed: %v\n", err)
		return 1
	}

	prog, err := engine.Compile(script)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ripsed: compile error: %v\n", err)
		return 1
	}

	// POSIX: #n at start of script enables -n mode
	if prog.HashN {
		quiet = true
	}

	// Hint if reading from terminal with no files
	if len(fileArgs) == 0 && !inPlace {
		if term.IsTerminal(int(os.Stdin.Fd())) {
			fmt.Fprintln(os.Stderr, "ripsed: reading from stdin (use Ctrl+D to end input)")
		}
	}

	if inPlace {
		if err := runInPlace(prog, fileArgs, quiet, backupSuffix); err != nil {
			fmt.Fprintf(os.Stderr, "ripsed: %v\n", err)
			return 1
		}
		return 0
	}

	code, err := runStreaming(prog, fileArgs, quiet)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ripsed: %v\n", err)
		return 1
	}

	return code
}

func collectScript(expressions, scriptFiles, args []string) (string, []string, error) {
	var scripts []string

	for _, e := range expressions {
		scripts = append(scripts, e)
	}

	for _, f := range scriptFiles {
		data, err := os.ReadFile(f)
		if err != nil {
			return "", nil, fmt.Errorf("reading script file %q: %w", f, err)
		}
		scripts = append(scripts, string(data))
	}

	fileArgs := args

	// If no -e or -f was given, first arg is the script
	if len(scripts) == 0 {
		if len(args) == 0 {
			return "", nil, fmt.Errorf("no script specified")
		}
		scripts = append(scripts, args[0])
		fileArgs = args[1:]
	}

	return strings.Join(scripts, "\n"), fileArgs, nil
}

func runStreaming(prog *engine.Program, fileArgs []string, quiet bool) (int, error) {
	var readers []io.Reader

	if len(fileArgs) == 0 {
		readers = []io.Reader{os.Stdin}
	} else {
		for _, name := range fileArgs {
			f, err := os.Open(name)
			if err != nil {
				return 1, fmt.Errorf("opening %q: %w", name, err)
			}
			defer f.Close()
			readers = append(readers, f)
		}
	}

	eng := engine.NewEngine(prog, os.Stdout, quiet)

	if err := eng.Run(readers); err != nil {
		return 1, err
	}

	return eng.ExitCode(), nil
}

func runInPlace(prog *engine.Program, fileArgs []string, quiet bool, suffix string) error {
	if len(fileArgs) == 0 {
		return fmt.Errorf("-i requires at least one file argument")
	}

	for _, name := range fileArgs {
		if err := editInPlace(prog, name, quiet, suffix); err != nil {
			return fmt.Errorf("editing %q: %w", name, err)
		}
	}

	return nil
}

func editInPlace(prog *engine.Program, filename string, quiet bool, suffix string) error {
	// Create temp file in same directory
	dir := filepath.Dir(filename)
	tmp, err := os.CreateTemp(dir, ".ripsed-*")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpName := tmp.Name()

	defer func() {
		tmp.Close()
		// Clean up temp file on error
		if err != nil {
			os.Remove(tmpName)
		}
	}()

	// Open input
	input, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer input.Close()

	// Run sed on input, writing to temp file
	eng := engine.NewEngine(prog, tmp, quiet)
	if err = eng.Run([]io.Reader{input}); err != nil {
		return err
	}

	input.Close()
	tmp.Close()

	// Preserve original permissions
	info, err := os.Stat(filename)
	if err != nil {
		return err
	}
	if err = os.Chmod(tmpName, info.Mode()); err != nil {
		return err
	}

	// Create backup if suffix specified
	if suffix != "" {
		if err = os.Rename(filename, filename+suffix); err != nil {
			return fmt.Errorf("creating backup: %w", err)
		}
	}

	// Replace original with temp
	if err = os.Rename(tmpName, filename); err != nil {
		return err
	}

	return nil
}
