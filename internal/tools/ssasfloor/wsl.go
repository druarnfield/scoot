package main

import (
	"context"
	"net"
	"os"
	"os/exec"
)

// notMeasured is why a line has no figures though nothing is wrong with
// scoot: WSL 2 did not come up on this machine, or Linux did not reach the
// server. It fails no job (the SSAS reader spec, section 11).
type notMeasured string

func (why notMeasured) Error() string { return "not measured: " + string(why) }

// fromLinux is the server as Linux reaches it: the address that
// scripts/ssas-runner/wsl.ps1 found and tried, and the server's port, which
// stands for an instance's name too.
func fromLinux(ctx context.Context, direct server) (server, error) {
	host := os.Getenv("SCOOT_TEST_SSAS_WSL_HOST")
	if host == "" {
		why := os.Getenv("SCOOT_TEST_SSAS_WSL_FAILED")
		if why == "" {
			why = "scripts/ssas-runner/wsl.ps1 did not set up WSL 2"
		}
		return server{}, notMeasured(why)
	}
	address, err := direct.address(ctx)
	if err != nil {
		return server{}, err
	}
	_, port, err := net.SplitHostPort(address)
	return server{host: host, port: port}, err
}

// underWSL starts a program that floor.sh put into the distribution wsl.ps1
// made, with the reader's account.
func underWSL(ctx context.Context, program string, arguments []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "wsl", append([]string{"--distribution", "scoot", "--exec", "/opt/ssas-read-floor/" + program}, arguments...)...)
	// Windows hands over the variables WSLENV names. WSL's own messages are
	// UTF-16 unless WSL_UTF8 is set.
	cmd.Env = append(os.Environ(), "WSLENV=SCOOT_TEST_SSAS_USER:SCOOT_TEST_SSAS_PASSWORD", "WSL_UTF8=1")
	return cmd
}
