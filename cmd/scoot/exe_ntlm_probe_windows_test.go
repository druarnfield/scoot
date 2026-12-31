package main_test

// [DEBUG-519] A probe, taken out again once it has answered: which part of
// the driver's own NTLM login the Windows server refuses.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"database/sql"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Azure/go-ntlmssp"
	mssqldb "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/integratedauth"
	drivers "github.com/microsoft/go-mssqldb/integratedauth/ntlm"
	"github.com/microsoft/go-mssqldb/msdsn"
	"golang.org/x/crypto/md4"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

func probeUTF16(s string) []byte {
	var out []byte
	for _, u := range utf16.Encode([]rune(s)) {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}

func probeHMAC(key []byte, parts ...[]byte) []byte {
	h := hmac.New(md5.New, key)
	for _, p := range parts {
		h.Write(p)
	}
	return h.Sum(nil)
}

// probeField is where a field of a message is.
func probeField(m []byte, at int) []byte {
	length, offset := int(binary.LittleEndian.Uint16(m[at:])), int(binary.LittleEndian.Uint32(m[at+4:]))
	return m[offset : offset+length]
}

func probeFileTime(t time.Time) []byte {
	return binary.LittleEndian.AppendUint64(nil, uint64(t.UnixNano())/100+116444736000000000)
}

// probePatched is the driver's own login with one thing of its last message
// changed and the proof made again over it.
type probePatched struct {
	integratedauth.IntegratedAuthenticator
	password string
	change   func(challenge, authenticate []byte)
}

func (p probePatched) NextBytes(challenge []byte) ([]byte, error) {
	m, err := p.IntegratedAuthenticator.NextBytes(challenge)
	if err != nil {
		return nil, err
	}
	h := md4.New()
	h.Write(probeUTF16(p.password))
	user, domain, nt := probeField(m, 36), probeField(m, 28), probeField(m, 20)
	units := make([]uint16, len(user)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(user[2*i:])
	}
	ntowf := probeHMAC(h.Sum(nil), probeUTF16(strings.ToUpper(string(utf16.Decode(units)))), domain)
	prove := func() []byte { return probeHMAC(ntowf, challenge[24:32], nt[16:]) }
	if !bytes.Equal(prove(), nt[:16]) {
		return nil, errors.New("the probe does not make the driver's own proof")
	}
	p.change(challenge, m)
	copy(nt[:16], prove())
	return m, nil
}

// probeAzure is the login of the NTLM client scoot reads SSAS with.
type probeAzure struct {
	user, password string
	mic            bool
	negotiate      []byte
}

func (p *probeAzure) InitialBytes() (b []byte, err error) {
	p.negotiate, err = ntlmssp.NewNegotiateMessage("", "")
	return p.negotiate, err
}

func (p *probeAzure) NextBytes(challenge []byte) ([]byte, error) {
	options := &ntlmssp.AuthenticateMessageOptions{}
	if p.mic {
		options.NegotiateMessage = p.negotiate
	}
	return ntlmssp.NewAuthenticateMessage(challenge, p.user, p.password, options)
}

func (p *probeAzure) Free() {}

func TestExeProbeOfTheDriversNTLM(t *testing.T) {
	account, password := windowsUser(t, envWindowsUser)
	f := testdb.New(t)
	cfg, _ := testdb.MSSQL("master")
	host, _ := os.Hostname()
	powershell := func(script string) {
		out, err := exec.Command("pwsh", "-NoProfile", "-Command", script).CombinedOutput()
		t.Logf("[DEBUG-519] %v\n%s", err, bytes.TrimSpace(out))
	}
	powershell(`auditpol /set /subcategory:"Logon" /failure:enable /success:enable
[Environment]::OSVersion.VersionString
Get-ItemProperty HKLM:\SYSTEM\CurrentControlSet\Control\Lsa | Format-List LmCompatibilityLevel, DisableLoopbackCheck, SuppressExtendedProtection, RestrictReceivingNTLMTraffic
Get-ItemProperty HKLM:\SYSTEM\CurrentControlSet\Control\Lsa\MSV1_0 | Format-List *
Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Microsoft SQL Server\MSSQL16.MSSQLSERVER\MSSQLServer\SuperSocketNetLib' | Format-List ExtendedProtection`)

	patched := func(change func(challenge, m []byte)) integratedauth.Provider {
		return integratedauth.ProviderFunc(func(c msdsn.Config) (integratedauth.IntegratedAuthenticator, error) {
			own, err := drivers.AuthProvider.GetIntegratedAuthenticator(c)
			return probePatched{own, c.Password, change}, err
		})
	}
	azure := func(mic bool) integratedauth.Provider {
		return integratedauth.ProviderFunc(func(c msdsn.Config) (integratedauth.IntegratedAuthenticator, error) {
			return &probeAzure{user: c.User, password: c.Password, mic: mic}, nil
		})
	}
	stamp := func(m, at []byte) { copy(probeField(m, 20)[24:32], at) }
	serverTime := func(challenge []byte) []byte {
		for info := probeField(challenge, 40); len(info) >= 4; {
			id, n := binary.LittleEndian.Uint16(info), int(binary.LittleEndian.Uint16(info[2:]))
			if id == 7 {
				return info[4 : 4+n]
			}
			info = info[4+n:]
		}
		t.Log("[DEBUG-519] the challenge has no timestamp")
		return probeFileTime(time.Now())
	}
	for name, p := range map[string]integratedauth.Provider{
		"probe-same":        patched(func(_, _ []byte) {}),
		"probe-filetime":    patched(func(_, m []byte) { stamp(m, probeFileTime(time.Now())) }),
		"probe-server-time": patched(func(c, m []byte) { stamp(m, serverTime(c)) }),
		"probe-no-lm":       patched(func(_, m []byte) { clear(probeField(m, 12)) }),
		"probe-both":        patched(func(c, m []byte) { stamp(m, serverTime(c)); clear(probeField(m, 12)) }),
		"probe-azure-mic":   azure(true),
		"probe-azure":       azure(false),
	} {
		if err := integratedauth.SetIntegratedAuthenticationProvider(name, p); err != nil {
			t.Fatal(err)
		}
	}
	try := func(what, provider, workstation string) {
		tls, err := msdsn.SetupTLS("", "", true, cfg.Host, "")
		if err != nil {
			t.Fatal(err)
		}
		db := sql.OpenDB(mssqldb.NewConnectorConfig(msdsn.Config{
			Host: cfg.Host, Port: uint64(cfg.Port), Database: cfg.Database, User: account, Password: password, Workstation: workstation,
			Encryption: msdsn.EncryptionRequired, TLSConfig: tls, TrustServerCertificate: true, Protocols: []string{"tcp"},
			Parameters: map[string]string{"authenticator": provider}, DialTimeout: 15 * time.Second,
		}))
		defer db.Close()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var as, scheme string
		err = db.QueryRowContext(ctx, "SELECT SUSER_SNAME(), auth_scheme FROM sys.dm_exec_connections WHERE session_id = @@SPID").Scan(&as, &scheme)
		if err == nil {
			t.Logf("[DEBUG-519] PASSED %s (workstation %q): %s over %s", what, workstation, as, scheme)
			return
		}
		t.Logf("[DEBUG-519] REFUSED %s (workstation %q): %v", what, workstation, err)
		time.Sleep(500 * time.Millisecond)
		for _, row := range f.Query("EXEC master.sys.xp_readerrorlog 0, 1, N'SSPI'") {
			if line := mssql.String(row[2]); row[0] != nil {
				t.Logf("[DEBUG-519]   the server's log: %s", line)
			}
		}
		f.Exec("EXEC master.sys.sp_cycle_errorlog")
		powershell(`Get-WinEvent -FilterHashtable @{LogName='Security'; Id=4625} -MaxEvents 1 -ErrorAction SilentlyContinue | ForEach-Object { $_.TimeCreated; ([xml]$_.ToXml()).Event.EventData.Data | Where-Object Name -in 'TargetUserName','TargetDomainName','Status','SubStatus','FailureReason','LmPackageName','AuthenticationPackageName','WorkstationName','LogonType' | ForEach-Object { "$($_.Name)=$($_.'#text')" } }`)
	}
	try("the driver's", "ntlm", "")
	try("the driver's, as scoot sends it", "ntlm", host)
	try("the driver's, from another machine's name", "ntlm", "linuxbox")
	try("the driver's through the probe", "probe-same", "linuxbox")
	try("with the time as a FILETIME", "probe-filetime", "linuxbox")
	try("with the server's own time", "probe-server-time", "linuxbox")
	try("with no LM response", "probe-no-lm", "linuxbox")
	try("with the server's own time and no LM response", "probe-both", "linuxbox")
	try("go-ntlmssp with a MIC", "probe-azure-mic", "")
	try("go-ntlmssp without a MIC", "probe-azure", "")

	powershell(`New-ItemProperty HKLM:\SYSTEM\CurrentControlSet\Control\Lsa -Name DisableLoopbackCheck -Value 1 -PropertyType DWord -Force | Out-Null`)
	try("the driver's, with the loopback check off", "ntlm", host)
	try("go-ntlmssp with a MIC, with the loopback check off", "probe-azure-mic", "")
	powershell(`Remove-ItemProperty HKLM:\SYSTEM\CurrentControlSet\Control\Lsa -Name DisableLoopbackCheck`)
}
