package mssql

import "time"

// KeepAliveEvery makes the transactions begun on the instance from now on
// send their trivial statement at the given interval instead of each minute.
func (s *Server) KeepAliveEvery(d time.Duration) { s.keepAliveEvery = d }

// EndWait makes the transactions begun on the instance from now on wait the
// given time for the server to answer a Commit or a Rollback, instead of
// ten seconds, before the connection is closed under it.
func (s *Server) EndWait(d time.Duration) { s.endWait = d }
