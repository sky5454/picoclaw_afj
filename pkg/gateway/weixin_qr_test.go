//go:build !custom_channels || channel_weixin

package gateway

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/sipeed/picoclaw/pkg/channels/weixin"
	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/health"
)

func TestWeixinQRRequiresGatewayBearer(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, config.SaveConfig(configPath, config.DefaultConfig()))
	server := health.NewServer("fixture-gateway-secret")
	registerWeixinQR(server, configPath)
	mux := http.NewServeMux()
	server.RegisterOnMux(mux)
	const expired = `{"action":"poll","state":{"code":"fixture","status":"wait","expires_at":"2001-01-01T00:00:00Z"}}`
	post := func(token, expectedConfig, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, weixin.QRProtocolPath, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if expectedConfig != "" {
			r.Header.Set("X-PicoClaw-Config-Path", expectedConfig)
		}
		mux.ServeHTTP(w, r)
		return w
	}
	require.Equal(t, http.StatusUnauthorized, post("", "", expired).Code)
	require.Equal(t, http.StatusConflict, post("fixture-gateway-secret", "different-config.json", expired).Code)
	reply := post("fixture-gateway-secret", configPath, expired)
	require.Equal(t, http.StatusOK, reply.Code)
	require.JSONEq(t, `{"status":"expired"}`, reply.Body.String())
	require.Equal(t, "no-store", reply.Header().Get("Cache-Control"))

	const info = `{"action":"info"}`
	require.Equal(t, http.StatusUnauthorized, post("", "", info).Code)
	reply = post("fixture-gateway-secret", configPath, info)
	require.Equal(t, http.StatusOK, reply.Code)
	require.JSONEq(t, `{"status":"ok","adapter":{"id":"native"}}`, reply.Body.String())
	require.Equal(t, "no-store", reply.Header().Get("Cache-Control"))
}
