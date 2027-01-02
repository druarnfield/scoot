package xmla

// Binary reports whether the rows' reply came as binary XML. It says what
// the server sent, which is not always what was asked: a server with binary
// XML switched off answers a binary ask in text. From a binary XML reply a
// cell of an undeclared column has no printed text (Value.Text).
func (r *Rows) Binary() bool { return r.bin != nil }
