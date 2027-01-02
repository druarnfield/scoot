// Ssasfloor measures the SSAS read floor (docs/maintainers/benchmarks.md) for
// one server mode: each statement of lines.go through the extract stage of
// this build and of 0.3.2, a process for each read, on one machine. Run by
// make test-ssas-floor, in the workflow "SSAS read floor".
//
// The server is the one SCOOT_TEST_SSAS_* name, which
// scripts/ssas-runner/setup.ps1 sets, with the databases
// floor-databases.ps1 makes.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func main() {
	mode := flag.String("mode", "", "the server mode: tabular or multidimensional")
	programs := flag.String("programs", "", "the folder of the builds of read")
	only := flag.String("only", "", "the one statement to read, by its name: dense, or mostly empty")
	flag.Parse()
	if err := run(*mode, *programs, *only); err != nil {
		fmt.Fprintln(os.Stderr, "ssasfloor:", err)
		os.Exit(1)
	}
}

func run(mode, programs, only string) error {
	of := chosen(mode, only)
	if len(of) == 0 {
		return fmt.Errorf("no statement is %q in the mode %q", only, mode)
	}
	server, err := server(mode)
	if err != nil {
		return err
	}
	chip, err := processor()
	if err != nil {
		return err
	}
	summary, failed := floor(of, process(programs, server), chip, os.Stdout)
	fmt.Println("\n" + summary)
	if file := os.Getenv("GITHUB_STEP_SUMMARY"); file != "" {
		if err := os.WriteFile(file, []byte(summary), 0o644); err != nil {
			return errors.Join(failed, err)
		}
	}
	return failed
}

// server is where the mode's server is, as the program read takes it.
func server(mode string) ([]string, error) {
	flag, variable := "-port", "SCOOT_TEST_SSAS_TABULAR_PORT"
	if mode == multidimensional {
		flag, variable = "-instance", "SCOOT_TEST_SSAS_MULTIDIMENSIONAL_INSTANCE"
	}
	host, where := os.Getenv("SCOOT_TEST_SSAS_HOST"), os.Getenv(variable)
	if host == "" || where == "" {
		return nil, fmt.Errorf("SCOOT_TEST_SSAS_HOST and %s are not both set: the floor is measured on a runner that scripts/ssas-runner/setup.ps1 set up", variable)
	}
	return []string{"-host", host, flag, where}, nil
}

// process reads through the program of an arm, in a process of its own.
func process(programs string, server []string) reader {
	return func(a arm, s statement, digest bool) (reading, error) {
		var r reading
		text, err := s.text()
		if err != nil {
			return r, err
		}
		arguments := append([]string{"-database", s.database}, server...)
		if digest {
			arguments = append(arguments, "-digest")
		}
		program := filepath.Join(programs, a.program)
		if runtime.GOOS == "windows" {
			program += ".exe"
		}
		cmd := exec.Command(program, arguments...)
		var said bytes.Buffer
		cmd.Stdin, cmd.Stderr = strings.NewReader(text), &said
		out, err := cmd.Output()
		if err != nil {
			return r, fmt.Errorf("%w: %s", err, strings.TrimSpace(said.String()))
		}
		return r, json.Unmarshal(out, &r)
	}
}

// processor is the processor's name: a ratio moves little with it, a time
// much.
func processor() (string, error) {
	var name string
	if runtime.GOOS == "windows" {
		out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", "(Get-CimInstance Win32_Processor | Select-Object -First 1).Name").Output()
		if err != nil {
			return "", fmt.Errorf("the processor's name: %w", err)
		}
		name = string(out)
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
