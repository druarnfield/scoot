package project

import "fmt"

// A secret is a key whose value is only ever an {env: NAME} reference, and
// is redacted. The functions below are the lists of them, one for each kind
// of thing a file declares: a new secret key is added to its list and
// nowhere else.

func (e *Environment) secrets() []Value[string] {
	return []Value[string]{e.Password}
}

// secrets are the secret keys of the source's kind. It panics on a kind it
// does not name, because the secrets of one left out would be printed.
func (s *Source) secrets() []Value[string] {
	switch s.Type {
	case SourceSQLServer:
		return []Value[string]{s.SQLServer.Password}
	case SourceOracle:
		return []Value[string]{s.Oracle.Password}
	case SourceSSAS:
		return []Value[string]{s.SSAS.Password}
	case SourceLocal: // a folder is reached with no secret
		return nil
	case SourceSFTP:
		return []Value[string]{s.SFTP.Password, s.SFTP.PrivateKey, s.SFTP.PrivateKeyPassphrase}
	case SourceFTP:
		return []Value[string]{s.FTP.Password}
	case SourceS3: // the key's id is treated as a user is
		return []Value[string]{s.S3.SecretAccessKey, s.S3.SessionToken}
	case "": // the file's type could not be read, so it declares nothing
		return nil
	}
	panic(fmt.Sprintf("project: no list of secret keys for a source of type %q", s.Type))
}

// secrets are the pipeline file's own: the password of an encrypted
// workbook.
func (f *PipelineFile) secrets() []Value[string] {
	if f.Excel == nil {
		return nil
	}
	return []Value[string]{f.Excel.Password}
}

// WorkbookPassword is the password the pipeline declares for an encrypted
// workbook, read from its variable; empty where it declares none. A run
// refuses the variable unset before it reads anything.
func (p *Pipeline) WorkbookPassword(lookup Lookup) string {
	block := p.File.Excel
	if block == nil || p.File.Format != FormatExcel || !block.Password.IsRef() {
		return ""
	}
	value, _ := lookup(block.Password.Env)
	return value
}

// EnvVars are the variables the pipeline file refers to, sorted. Only a
// secret of its own is one.
func (p *Pipeline) EnvVars() []string {
	var r refs
	r.all(p.Secrets)
	return r.sorted()
}

// SecretEnvVars are the variables any secret key of the project refers to,
// in every environment, source and pipeline, sorted. Their values are what
// the engine redacts.
func (p *Project) SecretEnvVars() []string {
	var r refs
	for _, e := range p.File.Environments {
		r.all(e.secrets())
	}
	for _, s := range p.Sources {
		r.all(s.secrets())
	}
	for _, pl := range p.Pipelines {
		r.all(pl.Secrets)
	}
	return r.sorted()
}

func (r *refs) all(values []Value[string]) {
	for _, v := range values {
		ref(r, v)
	}
}
