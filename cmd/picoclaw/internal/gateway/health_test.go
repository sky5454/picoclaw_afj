//go:build windows || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package gateway

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/sipeed/picoclaw/pkg/gatewayipc"
)

func TestGatewayHealthUsesLocalIPC(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PICOCLAW_HOME", home)
	listener, err := gatewayipc.Listen(home)
	require.NoError(t, err)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
	})}
	t.Cleanup(func() { _ = listener.Close() })
	t.Cleanup(func() { _ = server.Close() })
	go server.Serve(listener)

	cmd := NewGatewayCommand()
	cmd.SetArgs([]string{"health"})
	require.NoError(t, cmd.ExecuteContext(t.Context()))
	require.NoError(t, server.Close())
	cmd = NewGatewayCommand()
	cmd.SetArgs([]string{"health"})
	require.ErrorContains(t, cmd.ExecuteContext(t.Context()), "probe gateway health")
}
