//go:build !windows

package oracle

import "syscall"

// brokenByPeer is the error of a connection the other side reset.
const brokenByPeer = syscall.ECONNRESET
