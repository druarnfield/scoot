package state_test

import (
	"context"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The record beside a list of loaded files is replaced alone: the target's
// other load state, and another target's record, stay (issue #408).
func TestReplacingWhereTheFilesAreLeavesOtherLoadStateAlone(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	server := srv.Server()
	const first, second = "01890000-0000-7000-8000-000000000001", "01890000-0000-7000-8000-000000000002"
	value := "7"
	old, moved := state.FilesSource{Kind: "local", Root: "/mnt/old", Reading: "a"}, state.FilesSource{Kind: "local", Root: "/mnt/new", Reading: "b"}
	for _, target := range []string{"dw.stg.orders", "dw.stg.other"} {
		w := &source.Watermark{Column: "id", SourceType: "int", Family: source.FamilyNumber, Value: &value}
		if err := state.ReplaceLoadState(ctx, server, "p", target, "orders", first, w, &old); err != nil {
			t.Fatal(err)
		}
	}
	if err := state.ReplaceFilesSource(ctx, server, "p", "DW.stg.Orders", "orders", second, moved); err != nil {
		t.Fatal(err)
	}
	for target, want := range map[string]state.FilesSource{"dw.stg.orders": moved, "dw.stg.other": old} {
		got, err := state.ReadAllLoadState(ctx, server, "p", target)
		if err != nil {
			t.Fatal(err)
		}
		if got.Damage != "" || got.Files == nil || *got.Files != want || got.Watermark == nil || got.Watermark.Column != "id" || got.Watermark.RunID != first {
			t.Errorf("the load state of %s is %+v, files %+v, watermark %+v; want the files at %s and the watermark as it was", target, got, got.Files, got.Watermark, want.Root)
		}
	}
}
