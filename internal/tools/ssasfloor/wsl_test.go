package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// The Linux binaries are started in the distribution that wsl.ps1 made, and
// reach the server at the machine's address as Linux has it, by its port.
func TestALinuxBuildIsStartedUnderWSL(t *testing.T) {
	t.Setenv("SCOOT_TEST_SSAS_WSL_HOST", "172.24.48.1")
	at, err := fromLinux(t.Context(), server{host: "localhost", port: "2383"})
	if err != nil {
		t.Fatal(err)
	}
	cmd := command(t.Context(), "builds", at, line{statement: tabularDense}, releasedLinux, true)
	want := []string{"wsl", "--distribution", "scoot", "--exec", "/opt/ssas-read-floor/read-0.3.2",
		"-host", "172.24.48.1", "-database", "bench", "-language", "mdx", "-port", "2383", "-digest"}
	if !slices.Equal(cmd.Args, want) {
		t.Errorf("it is started by %q, want %q", cmd.Args, want)
	}
	// Windows hands WSL no variable that WSLENV does not name.
	if !slices.Contains(cmd.Env, "WSLENV=SCOOT_TEST_SSAS_USER:SCOOT_TEST_SSAS_PASSWORD") {
		t.Error("the account is not handed to Linux")
	}
}

// Where WSL did not reach the server, the line says so with the reason, the
// others are measured, and the job does not fail.
func TestALineThatWSLCannotReadIsNotMeasuredAndFailsNothing(t *testing.T) {
	linux := line{statement: tabularDense, how: fromWSL, arms: bothLinuxBuilds, rounds: 3, reported: true}
	t.Setenv("SCOOT_TEST_SSAS_WSL_HOST", "")
	for reason, want := range map[string]string{
		"Linux opens no connection to the server": "Linux opens no connection to the server",
		"": "scripts/ssas-runner/wsl.ps1 did not set up WSL 2",
	} {
		t.Setenv("SCOOT_TEST_SSAS_WSL_FAILED", reason)
		f, under := slow(), process(t.Context(), "builds", server{host: "localhost", port: "2383"})
		text, err := floor([]line{linux, grid}, func(l line, a arm, digest bool) (reading, error) {
			if a.kind == wsl {
				return under(l, a, digest)
			}
			return f.read(l, a, digest)
		}, "A Processor 9000", &strings.Builder{})
		if err != nil {
			t.Errorf("the job failed: %v", err)
		}
		for _, w := range []string{"| dense from Linux | | | 0.3.2 on Linux | | | not measured: " + want, "0.70 (0.50 to 0.90)"} {
			if !strings.Contains(text, w) {
				t.Errorf("the summary does not contain %q:\n%s", w, text)
			}
		}
		if strings.Contains(text, "failed") {
			t.Errorf("the summary speaks of a failure:\n%s", text)
		}
	}
}

// A server that Linux reaches and a read that then fails is a fault of scoot's
// Linux build, or of the job: it is not passed by as not measured.
func TestALinuxReadThatFailsFailsTheJob(t *testing.T) {
	linux := line{statement: grid.statement, how: fromWSL, arms: bothLinuxBuilds, rounds: 3, reported: true}
	_, err := floor([]line{linux}, func(line, arm, bool) (reading, error) {
		return reading{}, errors.New("the login was refused")
	}, "A Processor 9000", &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "the login was refused") {
		t.Errorf("the job's error is %v", err)
	}
}

// The ratio is of the two Linux binaries.
func TestTheLinuxLineIsOfTheTwoLinuxBuilds(t *testing.T) {
	linux := line{statement: grid.statement, how: fromWSL, arms: bothLinuxBuilds, rounds: 3, reported: true}
	f := &fake{rows: 10, seconds: map[string][]float64{"0.3.2 on Linux": {9, 10, 10, 10}, "this build on Linux": {9, 6, 6, 6}}}
	text, err := floor([]line{linux}, f.read, "A Processor 9000", &strings.Builder{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"| dense from Linux | 10 | 5 | 0.3.2 on Linux | 10.00 s | 6.00 s | 0.60 (0.60 to 0.60) |",
		"| dense from Linux | this build on Linux | 100 MiB |",
		"- this build on Linux is commit `c0ffee` with DuckDB v9.",
		"under WSL 2",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not contain %q:\n%s", want, text)
		}
	}
}

// A line's last arm is this build's, on Linux too: what the relay carried is
// told of the arms the line has.
func TestTheRelaysNoteIsOfTheLinesOwnArms(t *testing.T) {
	relayed := line{statement: grid.statement, how: throughRelay, arms: bothLinuxBuilds, rounds: 3, mbit: 100, reported: true}
	text, err := floor([]line{relayed}, func(_ line, a arm, _ bool) (reading, error) {
		r := reading{Rows: 10, Columns: 5, Seconds: 12, PeakMemory: 100 << 20, Digest: "same", Carried: 1_250_000_000}
		if a == thisBuildLinux {
			r.Carried = 75_000_000
		}
		return r, nil
	}, "A Processor 9000", &strings.Builder{})
	if err != nil {
		t.Fatal(err)
	}
	if want := "1250 MB for 0.3.2 on Linux and 75 MB for this build on Linux"; !strings.Contains(text, want) {
		t.Errorf("the summary does not contain %q:\n%s", want, text)
	}
}
