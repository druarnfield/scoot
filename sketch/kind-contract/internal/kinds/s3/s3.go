// SKETCH for #527.
//
// Package s3 is the description of the s3 source kind. It imports no
// DuckDB and no AWS SDK. This file is the WHOLE of what a file kind writes
// before connecting, once the shared value is embedded: four methods of the
// description and the declaration. Everything below `Source` is
// project/s3.go and the S3Source struct of project/schema.go, moved with
// their text unchanged.
//
// local, sftp and ftp differ from this file in their keys and rules, in the
// two words of Wording, and in the two booleans handed to filekind.Of.
// Nothing else.
package s3

import (
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/filekind"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind"
)

// Kind is the s3 source kind: the value the pure list holds.
var Kind sourcekind.Description = kind{filekind.Of(sourcekind.DataFiles{
	InPlace:     false, // fetched to copies
	ListedWhole: true,  // a bucket lists an object only once its upload is whole
})}

// kind gets Reads, Derive, Watermark and OpeningProvesRead from the
// embedded value.
type kind struct{ filekind.Kind }

func (kind) Name() string { return "s3" }

func (kind) Wording() sourcekind.Wording {
	return sourcekind.Wording{A: "an s3", ASource: "an S3 file source"}
}

func (kind) New() sourcekind.Declaration { return &Source{} }

func (kind) Schema() sourcekind.Schema {
	return sourcekind.Schema{Enums: map[string][]string{"TLSMin": sourcekind.TLSVersions}}
}

// Source is a source file whose `type` is s3 (was project.S3Source).
type Source struct {
	sourcekind.Fields `yaml:"-"`

	Type                   string                   `yaml:"type" scoot:"required"`
	Bucket                 sourcekind.Value[string] `yaml:"bucket" scoot:"required"`
	Root                   sourcekind.Value[string] `yaml:"root"`
	Region                 sourcekind.Value[string] `yaml:"region" scoot:"required"`
	Endpoint               sourcekind.Value[string] `yaml:"endpoint"`
	PathStyle              bool                     `yaml:"path_style" default:"false"`
	AccessKeyID            sourcekind.Value[string] `yaml:"access_key_id" scoot:"required"`
	SecretAccessKey        sourcekind.Value[string] `yaml:"secret_access_key" scoot:"required,ref"`
	SessionToken           sourcekind.Value[string] `yaml:"session_token" scoot:"ref"`
	TrustServerCertificate sourcekind.Value[bool]   `yaml:"trust_server_certificate" default:"false"`
	HostNameInCertificate  sourcekind.Value[string] `yaml:"host_name_in_certificate"`
	Certificate            sourcekind.Value[string] `yaml:"certificate"`
	TLSMin                 sourcekind.Value[string] `yaml:"tls_min"`
}

// Check is project/s3.go:17 `check.s3`, with c.add as r.Add.
func (s *Source) Check(r sourcekind.Report) { panic("sketch") }

// Secrets: project/secrets.go:29.
func (s *Source) Secrets() []sourcekind.Value[string] {
	return []sourcekind.Value[string]{s.SecretAccessKey, s.SessionToken}
}

func (s *Source) ResolveProblems(path string, lookup sourcekind.Lookup) []engine.Problem {
	_, problems := s.ResolveAt(path, lookup)
	return problems
}

// Resolved is an s3 source with every value read (was
// project.ResolvedS3Source). Only s3conn reads it.
type Resolved struct {
	Bucket, Root, Region, Endpoint             string
	PathStyle                                  bool
	AccessKeyID, SecretAccessKey, SessionToken string
	TrustServerCertificate                     bool
	HostNameInCertificate, Certificate, TLSMin string
}

func (r Resolved) Unencrypted() bool { panic("sketch") }

// ResolveAt: project/s3.go:159.
func (s *Source) ResolveAt(path string, lookup sourcekind.Lookup) (Resolved, []engine.Problem) {
	panic("sketch")
}
