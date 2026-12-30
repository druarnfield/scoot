package oracle

import "syscall"

// brokenByPeer is the error of a connection the other side reset. On
// Windows a socket gives Winsock's own number, 10054: syscall.ECONNRESET is
// there a number Go made up, which no call returns.
const brokenByPeer = syscall.WSAECONNRESET
