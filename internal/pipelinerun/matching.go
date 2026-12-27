package pipelinerun

import (
	"context"

	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/state"
)

// OpenListing opens the source query of a pipeline that reads data files for
// its listing alone: the matching files a run would find now, which can then
// be hashed. No row is read. The caller closes it.
func OpenListing(ctx context.Context, conn *extract.Connection, p *project.Pipeline) (*extract.SourceQuery, error) {
	return conn.Open(ctx, queryOf(p), extract.Options{Once: true})
}

// FilesSource is the record beside a target's list of loaded files: where the
// data files are and how the pipeline reads them.
func FilesSource(address extract.Address, p *project.Pipeline) *state.FilesSource {
	return &state.FilesSource{Kind: address.Kind, Host: address.Host, Root: address.Root, Reading: p.ReadingSHA256()}
}
