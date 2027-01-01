package ssas

// Windows authentication to SSAS (#552): the login is the Windows account
// scoot runs as, through Windows' own security interface, with no password
// held and no fall to one. A prototype for #563, never merged.
//
// Four environment variables are switches of the trace and of nothing else:
//
//	SCOOT_SSPI_LOG      a file the handshake's lines are added to
//	SCOOT_SSPI_TARGET   the target name to ask for in place of the default;
//	                    "none" asks for none
//	SCOOT_SSPI_CHUNK    the plaintext per sealed frame, in place of the
//	                    security context's size
//	SCOOT_SSPI_PADDING  "append" sends returned padding after the data
//	SCOOT_SSPI_TAMPER   "flip" or "swap" spoils the first frame received

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
)

const authenticationWindows = "windows"

// targetName is the name Windows is asked for a ticket to: the service class
// of Analysis Services and the host as the source writes it, with the
// instance after a colon when the source names one. A source that gives a
// named instance by its port can only ask for the default instance's name.
func targetName(cfg Config) string {
	name := "MSOLAPSvc.3/" + cfg.Host
	if cfg.Instance != "" {
		name += ":" + cfg.Instance
	}
	return name
}

func windowsLogin(cfg Config) (*xmla.WindowsLogin, error) {
	if runtime.GOOS != "windows" {
		return nil, &failure{text: fmt.Sprintf("could not connect to the Analysis Services server at %s: Windows authentication needs the Windows binary, scoot.exe; this binary is for %s", cfg.Host, runtime.GOOS)}
	}
	w := &xmla.WindowsLogin{Target: targetName(cfg), Log: sspiLog()}
	switch given := os.Getenv("SCOOT_SSPI_TARGET"); given {
	case "":
	case "none":
		w.Target = ""
	default:
		w.Target = given
	}
	if n, err := strconv.Atoi(os.Getenv("SCOOT_SSPI_CHUNK")); err == nil && n > 0 {
		w.Chunk = n
	}
	w.AppendPadding = os.Getenv("SCOOT_SSPI_PADDING") == "append"
	w.Tamper = os.Getenv("SCOOT_SSPI_TAMPER")
	if w.Log != nil {
		w.Log(fmt.Sprintf("RESULT open %s port %d instance %q database %q as %s; target name asked %q; switches: chunk %d, append padding %v, tamper %q",
			cfg.Host, cfg.Port, cfg.Instance, cfg.Database, account(), w.Target, w.Chunk, w.AppendPadding, w.Tamper))
	}
	return w, nil
}

var (
	sspiLogOnce sync.Once
	sspiLogFile *os.File
	sspiLogLock sync.Mutex
)

// sspiLog is the handshake log of SCOOT_SSPI_LOG, or nil.
func sspiLog() func(string) {
	sspiLogOnce.Do(func() {
		if path := os.Getenv("SCOOT_SSPI_LOG"); path != "" {
			sspiLogFile, _ = os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		}
	})
	if sspiLogFile == nil {
		return nil
	}
	return func(line string) {
		sspiLogLock.Lock()
		defer sspiLogLock.Unlock()
		fmt.Fprintf(sspiLogFile, "%s %s\n", time.Now().UTC().Format("15:04:05.000"), line)
	}
}

// account names the Windows account the process runs as.
func account() string {
	if current, err := user.Current(); err == nil && current.Username != "" {
		return "the Windows account " + current.Username
	}
	return "the Windows account scoot runs as, whose name could not be read"
}

// windowsOpenFailure words a failed login as the running account. It says
// which target name was asked for, because a refusal by a closed connection
// cannot tell a wrong name from an account the server does not admit.
func windowsOpenFailure(w *xmla.WindowsLogin, addr string, connected bool, err error) error {
	var e *xmla.Error
	if !errors.As(err, &e) || !connected {
		return openFailure(Config{}, addr, connected, err)
	}
	asked := "no target name"
	if w.Target != "" {
		asked = "the target name " + w.Target
	}
	if w.Log != nil {
		w.Log(fmt.Sprintf("RESULT the login failed: kind %v: %v", e.Kind, err))
	}
	if e.Kind == xmla.Refused && e.Unwrap() != nil {
		return &failure{err: err, text: fmt.Sprintf("%s closed the connection during login with Windows authentication as %s, having asked Windows for %s. The server gives no reason. "+
			"Check that the account may connect to this server, and that the server's name in the source is the name its service is registered under.", addr, account(), asked)}
	}
	return &failure{err: err, text: fmt.Sprintf("the login to %s with Windows authentication as %s, asking Windows for %s, failed: %v", addr, account(), asked, err)}
}

// WindowsNote is what doctor says of a login as the running account: the
// account as the server names it, and the package Windows chose. Empty for a
// login with a password.
func (c *Connection) WindowsNote(ctx context.Context, limit time.Duration) string {
	info := c.conn.WindowsLogin()
	if info.Package == "" {
		return ""
	}
	who, err := c.who(ctx, limit)
	if err != nil || who == "" {
		who = info.Account + " (as Windows names it; the server did not say)"
	}
	if log := sspiLog(); log != nil {
		log(fmt.Sprintf("RESULT the server says the login is %q (error %v); package %s", who, err, info.Package))
	}
	return fmt.Sprintf("Windows authentication as %s, by %s", who, info.Package)
}

// who asks the server which account the connection is logged in as.
func (c *Connection) who(ctx context.Context, limit time.Duration) (string, error) {
	st, err := c.Query(ctx, `EVALUATE ROW("who", USERNAME())`, limit)
	if err != nil {
		return "", err
	}
	defer st.Close()
	who := ""
	for st.rows.Next() {
		if row := st.rows.Row(); len(row) > 0 && who == "" {
			who = row[0].Str
		}
	}
	return who, st.rows.Err()
}
