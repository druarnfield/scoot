// Ssasfloor measures the SSAS read floor (docs/maintainers/benchmarks.md) for
// one server mode: each line of lines.go, a statement read by two arms, a
// process for each read, on one machine. An arm is the extract stage of this
// build or of 0.3.2, on Windows or on Linux under WSL 2, or Microsoft's .NET
// driver. Run by make test-ssas-floor, in the workflow "SSAS read floor".
//
// The server is the one SCOOT_TEST_SSAS_* name, which
// scripts/ssas-runner/setup.ps1 sets, with the databases
// floor-databases.ps1 makes.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func main() {
	mode := flag.String("mode", "", "the server mode: tabular or multidimensional")
	part := flag.String("part", "", "floor, for the floor's own statements, or reported, for what is held to nothing; empty measures both")
	programs := flag.String("programs", "", "the folder of the builds of read")
	only := flag.String("only", "", "the one line to measure, by its name in lines.go, such as dense, or dense at 100 Mbit/s")
	flag.Parse()
	if err := run(*mode, *part, *programs, *only); err != nil {
		fmt.Fprintln(os.Stderr, "ssasfloor:", err)
		os.Exit(1)
	}
}

// limit is how long the lines may take together. The workflow stops a job after
// 60 minutes, and a job it stops in the middle of a read can leave no log and
// no summary. This comes before it, and leaves both.
const limit = 45 * time.Minute

var errLimit = fmt.Errorf("the measuring was stopped at its limit of %v", limit)

func run(mode, part, programs, only string) error {
	of := chosen(mode, part, only)
	if len(of) == 0 {
		return fmt.Errorf("no line is %q in the part %q of the mode %q", only, part, mode)
	}
	ctx, stop := context.WithTimeoutCause(context.Background(), limit, errLimit)
	defer stop()
	at, err := findServer(mode)
	if err != nil {
		return err
	}
	chip, err := processor(ctx)
	if err != nil {
		return err
	}
	read := withCPU(process(ctx, programs, at), func() (float64, error) { return cpuUsed(serverProgram) })
	read = withKernel(read, func() (float64, error) { return kernelUsed(serverProgram) })
	summary, failed := floor(of, read, chip, os.Stdout)
	fmt.Println("\n" + summary)
	if file := os.Getenv("GITHUB_STEP_SUMMARY"); file != "" {
		if err := os.WriteFile(file, []byte(summary), 0o644); err != nil {
			return errors.Join(failed, err)
		}
	}
	return failed
}

// server is where the mode's server is: its port, or the instance that the
// SQL Server Browser gives the port of.
type server struct{ host, port, instance string }

func findServer(mode string) (server, error) {
	at, variable := server{host: os.Getenv("SCOOT_TEST_SSAS_HOST")}, "SCOOT_TEST_SSAS_TABULAR_PORT"
	where := &at.port
	if mode == multidimensional {
		where, variable = &at.instance, "SCOOT_TEST_SSAS_MULTIDIMENSIONAL_INSTANCE"
	}
	if *where = os.Getenv(variable); at.host == "" || *where == "" {
		return at, fmt.Errorf("SCOOT_TEST_SSAS_HOST and %s are not both set: the floor is measured on a runner that scripts/ssas-runner/setup.ps1 set up", variable)
	}
	return at, nil
}

// address is the server's host and port, for a relay to forward to. A named
// instance's port is the one its process listens on.
func (s server) address(ctx context.Context) (string, error) {
	if s.port != "" {
		return net.JoinHostPort(s.host, s.port), nil
	}
	port, err := powershell(ctx, `Get-NetTCPConnection -State Listen -OwningProcess (Get-Process msmdsrv).Id | Where-Object LocalAddress -in '0.0.0.0', '::' | Sort-Object LocalPort | Select-Object -First 1 -ExpandProperty LocalPort`)
	if err != nil {
		return "", fmt.Errorf("the port of the instance %s: %w", s.instance, err)
	}
	return net.JoinHostPort(s.host, port), nil
}

// process reads through the program of an arm, in a process of its own.
func process(ctx context.Context, programs string, direct server) reader {
	kept := &recordings{folder: programs}
	return func(l line, a arm, digest bool) (r reading, err error) {
		defer func() {
			if err != nil && ctx.Err() != nil {
				err = context.Cause(ctx)
			}
		}()
		text, err := l.text()
		if err != nil {
			return r, err
		}
		at := direct
		if a.kind == wsl {
			if at, err = fromLinux(ctx, direct); err != nil {
				return r, err
			}
		}
		if l.mbit > 0 {
			address, err := direct.address(ctx)
			if err != nil {
				return r, err
			}
			through, err := startRelay(address, l.mbit)
			if err != nil {
				return r, err
			}
			defer func() { r.Carried = through.stop() }()
			// The address and not a name: a name's other address, where the
			// relay does not listen, costs a second or more to find closed.
			at = server{host: "127.0.0.1", port: through.port()}
		}
		if a.played {
			if at, err = kept.play(l, text); err != nil {
				return r, err
			}
		}
		cmd := command(ctx, programs, at, l, a, digest)
		if a.splits && !a.played && digest {
			cmd.Args = append(cmd.Args, "-record", kept.file(l))
		}
		if a.played {
			cmd.Env = append(os.Environ(), senderAccount()...)
		}
		// A program it started in its turn may hold its output open.
		cmd.WaitDelay = 10 * time.Second
		var said bytes.Buffer
		cmd.Stdin, cmd.Stderr = strings.NewReader(text), &said
		out, err := cmd.Output()
		if err != nil {
			return r, fmt.Errorf("%w: %s", err, strings.TrimSpace(said.String()))
		}
		return r, json.Unmarshal(out, &r)
	}
}

// command starts an arm's read: the statement comes on its standard input,
// and it writes one line of JSON (reading).
func command(ctx context.Context, programs string, at server, l line, a arm, digest bool) *exec.Cmd {
	if a.kind == dotnet {
		where := at.host + `\` + at.instance
		if at.instance == "" {
			where = net.JoinHostPort(at.host, at.port)
		}
		return exec.CommandContext(ctx, "pwsh", "-NoProfile", "-NonInteractive", "-File", "scripts/ssas-runner/floor-driver.ps1", "-Server", where, "-Database", l.database)
	}
	arguments := []string{"-host", at.host, "-database", l.database, "-language", l.language()}
	if at.instance != "" {
		arguments = append(arguments, "-instance", at.instance)
	} else {
		arguments = append(arguments, "-port", at.port)
	}
	if digest {
		arguments = append(arguments, "-digest")
	}
	if a.asks != "" {
		arguments = append(arguments, "-response-encoding", a.asks)
	}
	if a.kind == wsl {
		return underWSL(ctx, a.program, arguments)
	}
	program := filepath.Join(programs, a.program)
	if runtime.GOOS == "windows" {
		program += ".exe"
	}
	return exec.CommandContext(ctx, program, arguments...)
}

// powershell gives what a command writes, which is something or an error.
func powershell(ctx context.Context, command string) (string, error) {
	out, err := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", command).Output()
	if err != nil {
		return "", err
	}
	said := strings.TrimSpace(string(out))
	if said == "" {
		return "", errors.New("PowerShell gave nothing")
	}
	return said, nil
}

// processor is the processor's name: a ratio moves little with it, a time
// much.
func processor(ctx context.Context) (string, error) {
	var name string
	if runtime.GOOS == "windows" {
		out, err := powershell(ctx, "(Get-CimInstance Win32_Processor | Select-Object -First 1).Name")
		if err != nil {
			return "", fmt.Errorf("the processor's name: %w", err)
		}
		name = out
	} else {
		text, err := os.ReadFile("/proc/cpuinfo")
		if err != nil {
			return "", fmt.Errorf("the processor's name: %w", err)
		}
		_, rest, _ := strings.Cut(string(text), "model name")
		name, _, _ = strings.Cut(rest, "\n")
		name = strings.TrimLeft(name, "\t :")
	}
	if name = strings.TrimSpace(name); name == "" {
		return "", errors.New("the processor has no name")
	}
	return name, nil
}
