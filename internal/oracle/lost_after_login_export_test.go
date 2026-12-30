package oracle

// What a test that needs the Oracle test database reaches of a connect:
// connectBy, and the driver's own connect to stand in front of.
var (
	ConnectBy = connectBy
	Open      = open
	// ResetByPeer is a connection the server reset, as this system says it.
	ResetByPeer error = brokenByPeer
)
