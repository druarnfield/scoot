// Command parity compares scoot's SSAS source with the xmla extension it
// replaces, our fork: the parity harness of the SSAS source spec
// (druarnfield/scoot#123, acceptance bar 1). See README.md.
//
// It is the only program that loads the unsigned extension, and is deleted
// with the fork's build when the fork is retired.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

// The exit codes: every query passed, one did not, and nothing was compared.
const (
	exitPass = iota
	exitFail
	exitSetup
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Getenv, os.Stdout))
}

// options are the command line's.
type options struct {
	queries, fork string
	verdict       bool
	timed         bool
	profile       string
}

// run is the command: it returns the exit code, and writes everything it has
// to say to out.
func run(ctx context.Context, args []string, getenv func(string) string, out io.Writer) int {
	var opts options
	flags := flag.NewFlagSet("parity", flag.ContinueOnError)
	flags.SetOutput(out)
	flags.StringVar(&opts.queries, "queries", "", "the directory of the query set")
	flags.StringVar(&opts.fork, "fork", defaultForkDir(), "the directory fetch-fork.sh filled")
	flags.BoolVar(&opts.verdict, "verdict", false, "print pass or fail for each query by its number, and nothing else")
	flags.BoolVar(&opts.timed, "timed", false, "run the timed queries, three times each, in place of the others")
	flags.StringVar(&opts.profile, "profile", "", "with -timed, read each query through scoot once more, under a CPU profile written to this file")
	if err := flags.Parse(args); err != nil {
		return exitSetup
	}
	if opts.queries == "" || flags.NArg() > 0 || opts.profile != "" && !opts.timed {
		flags.Usage()
		return exitSetup
	}
	code, err := runSet(ctx, opts, getenv, out)
	switch {
	case err == nil:
		return code
	case opts.verdict:
		fmt.Fprintln(out, "nothing was compared: run without -verdict to see why")
	default:
		fmt.Fprintf(out, "parity: %v\n", err)
	}
	return exitSetup
}

func runSet(ctx context.Context, opts options, getenv func(string) string, out io.Writer) (int, error) {
	set, err := readSet(opts.queries, opts.timed, getenv)
	if err != nil {
		return 0, err
	}
	if opts.profile != "" && len(set) > 1 {
		return 0, fmt.Errorf("a profile is of one query, and the set has %d timed", len(set))
	}
	if err := useForkLibraries(opts.fork); err != nil {
		return 0, err
	}
	dir, remove, err := scratch()
	if err != nil {
		return 0, err
	}
	defer remove()

	h := comparer{extension: filepath.Join(opts.fork, extensionFile), dir: dir}
	code := exitPass
	for i, q := range set {
		var res result
		if opts.timed {
			res = h.timed(ctx, q, opts.profile)
		} else {
			res = h.once(ctx, q)
		}
		if res.failed() {
			code = exitFail
		}
		if opts.verdict {
			fmt.Fprintln(out, i+1, verdict(res.failed()))
		} else {
			res.print(out, q)
		}
	}
	if opts.verdict {
		fmt.Fprintln(out, verdict(code != exitPass))
	}
	return code, nil
}

func verdict(failed bool) string {
	if failed {
		return "fail"
	}
	return "pass"
}

// scratch is a directory for what DuckDB spills and for the fork's table on
// its way to the comparison. What is in it came from the server, so it goes
// when the run is interrupted too.
func scratch() (dir string, remove func(), err error) {
	dir, err = os.MkdirTemp("", "scoot-parity-")
	if err != nil {
		return "", nil, err
	}
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt, syscall.SIGTERM)
	go func() {
		if _, ok := <-interrupted; ok {
			_ = os.RemoveAll(dir)
			os.Exit(exitSetup)
		}
	}()
	return dir, func() {
		signal.Stop(interrupted)
		close(interrupted)
		_ = os.RemoveAll(dir)
	}, nil
}
