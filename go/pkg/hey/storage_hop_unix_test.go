//go:build unix

package hey

import (
	"net"
	"syscall"
	"testing"
)

// smallWindowListener listens on loopback with every accepted connection's receive buffer
// fixed at size, set before the handshake so the window it advertises stays small and the
// kernel doesn't autotune it.
func smallWindowListener(t *testing.T, size int) net.Listener {
	t.Helper()
	lc := net.ListenConfig{Control: func(_, _ string, rc syscall.RawConn) error {
		var serr error
		if err := rc.Control(func(fd uintptr) {
			serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, size)
		}); err != nil {
			return err
		}
		return serr
	}}
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}
