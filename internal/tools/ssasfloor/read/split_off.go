//go:build !scoot_readsplit

package main

import "errors"

// The builds the floor's ratio is of measure nothing beside the read: every
// step is empty, and the compiler leaves nothing of a call to one.

const (
	stepConnect = iota + 1
	stepOpen
	stepExtract
	stepDone
)

type measuring struct{}

func measure(r request) (measuring, error) {
	if r.record != "" {
		return measuring{}, errors.New("this build does not record a reply: the one built with the tag scoot_readsplit does")
	}
	return measuring{}, nil
}

func (measuring) step(int) {}

func (measuring) end() {}

func (measuring) result(*result) error { return nil }
