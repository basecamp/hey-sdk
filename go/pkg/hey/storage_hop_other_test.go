//go:build !unix

package hey

import (
	"net"
	"testing"
)

// smallWindowListener is a plain loopback listener where the receive buffer can't be set.
func smallWindowListener(t *testing.T, _ int) net.Listener {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}
