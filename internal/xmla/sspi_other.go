//go:build !windows

package xmla

import (
	"fmt"
	"runtime"
)

// newWindowsMechanism: only the Windows binary has Windows' security
// interface. A caller refuses before it dials; this is the last line.
func newWindowsMechanism(*WindowsLogin) (mechanism, error) {
	return nil, fmt.Errorf("Windows authentication needs the Windows binary; this binary is for %s", runtime.GOOS)
}
