package mssql

import "time"

// KeepAliveEvery makes the transactions begun on the instance from now on
// send their trivial statement at the given interval instead of each minute.
func (s *Server) KeepAliveEvery(d time.Duration) { s.keepAliveEvery = d }
