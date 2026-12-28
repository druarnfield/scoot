package fakesource_test

import (
	"context"
	"testing"

	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/filesource/drivertest"
	"github.com/druarnfield/scoot/internal/filesource/fakesource"
)

// The fake is a driver as any kind's is, before it is made to misbehave.
func TestTheFakePassesTheSuiteOfTheKinds(t *testing.T) {
	drivertest.Run(t, func(t *testing.T, files []drivertest.Seed) filesource.Driver {
		server := fakesource.New()
		for _, f := range files {
			server.Put(f.Name, f.Content, f.Modified)
		}
		driver, err := server.Connect(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = driver.Close() })
		return driver
	}, drivertest.NoFolders{})
}
