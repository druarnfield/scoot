package project

import "slices"

// The values of a SQL Server connection's `authentication` (ADR 0028,
// amendment of 30 December 2026).
const (
	// AuthenticationPassword logs in with user and password. It is the
	// default.
	AuthenticationPassword = "password"
	// AuthenticationWindows logs in as the Windows account scoot runs as
	// (GLOSSARY: Windows authentication). Only the Windows binary can.
	AuthenticationWindows = "windows"
)

// AuthenticationValues are the values of authentication.
var AuthenticationValues = []string{AuthenticationPassword, AuthenticationWindows}

// sqlServerLogin is the login keys of a SQL Server connection, as an
// environment and a source both have them.
type sqlServerLogin struct {
	authentication, user, password Value[string]
}

func (e *Environment) login() sqlServerLogin {
	return sqlServerLogin{e.Authentication, e.User, e.Password}
}

func (s *SQLServerSource) login() sqlServerLogin {
	return sqlServerLogin{s.Authentication, s.User, s.Password}
}

func (s *SSASSource) login() sqlServerLogin {
	return sqlServerLogin{s.Authentication, s.User, s.Password}
}

// login checks the login keys. fields is the mapping they are in and what
// starts a problem about the mapping as a whole, as the decoder's do. A user
// and a password are required unless the file says windows itself: a
// reference may hold password.
func (c check) login(k sqlServerLogin, fields *Fields, what string) {
	c.oneOf("authentication", k.authentication, AuthenticationValues)
	if k.authentication.IsLiteral() && k.authentication.Literal == AuthenticationWindows {
		for _, key := range []string{"user", "password"} {
			if fields.seen[key] {
				c.add(fields.At(key), "%s: it cannot be combined with authentication: windows, which logs in as the Windows account scoot runs as; remove one of the two", key)
			}
		}
		return
	}
	for _, key := range []string{"user", "password"} {
		switch {
		case fields.seen[key]:
		case k.authentication.IsRef():
			c.add(fields.Pos(), "%smissing required key %q: authentication is the variable %s, which may hold password", what, key, k.authentication.Env)
		default:
			c.add(fields.Pos(), "%smissing required key %q", what, key)
		}
	}
}

// refs adds the variables the login keys refer to.
func (k sqlServerLogin) refs(r *refs) {
	ref(r, k.authentication)
	ref(r, k.user)
	ref(r, k.password)
}

// unneeded are the variables of user and password when a variable gives the
// authentication and does not hold `password`: under windows they are not
// read, and a variable that is unset or holds another word is the one to
// report.
func (k sqlServerLogin) unneeded(lookup Lookup) []string {
	if !k.authentication.IsRef() {
		return nil
	}
	if word, _ := lookup(k.authentication.Env); word == AuthenticationPassword {
		return nil
	}
	var r refs
	ref(&r, k.user)
	ref(&r, k.password)
	return r
}

// needed is the variables referred to without those of unneeded, unless
// another key refers to one of them too.
func needed(all []string, k sqlServerLogin, others func(*refs), lookup Lookup) []string {
	skip := k.unneeded(lookup)
	if len(skip) == 0 {
		return all
	}
	var keep refs
	ref(&keep, k.authentication)
	others(&keep)
	return slices.DeleteFunc(all, func(name string) bool {
		return slices.Contains(skip, name) && !slices.Contains(keep, name)
	})
}

// NeededEnvVars are the variables that must be set to connect to the
// environment, sorted: EnvVars, but for the user's and the password's where
// a variable gives the authentication and does not hold `password`.
func (e *Environment) NeededEnvVars(lookup Lookup) []string {
	return needed(e.EnvVars(), e.login(), func(r *refs) {
		ref(r, e.Host)
		ref(r, e.Port)
		ref(r, e.Database)
		e.encryption().refs(r)
	}, lookup)
}

// NeededEnvVars are the variables that must be set to connect to the source,
// sorted. They are EnvVars for every source but a SQL Server one, for which
// see Environment.NeededEnvVars.
func (s *Source) NeededEnvVars(lookup Lookup) []string {
	all := s.EnvVars()
	if s.Type == SourceSSAS {
		return needed(all, s.SSAS.login(), func(r *refs) {
			ref(r, s.SSAS.Host)
			ref(r, s.SSAS.Port)
			ref(r, s.SSAS.Instance)
			ref(r, s.SSAS.Database)
		}, lookup)
	}
	if s.Type != SourceSQLServer {
		return all
	}
	return needed(all, s.SQLServer.login(), func(r *refs) {
		ref(r, s.SQLServer.Host)
		ref(r, s.SQLServer.Port)
		ref(r, s.SQLServer.Database)
		s.SQLServer.encryption().refs(r)
	}, lookup)
}

// login reads the login keys: the authentication, and the user and password
// it logs in with, which are empty under windows and not read.
func (r *resolver) login(k sqlServerLogin) (authentication, user, password string) {
	authentication = r.oneOf("authentication", k.authentication, AuthenticationValues, AuthenticationPassword)
	if authentication != AuthenticationPassword {
		return authentication, "", ""
	}
	return authentication, resolve(r, "user", k.user, ""), resolve(r, "password", k.password, "")
}
