package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"github.com/sipeed/picoclaw/pkg/channels"
	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/gatewayipc"
	"github.com/sipeed/picoclaw/pkg/health"
	"github.com/sipeed/picoclaw/pkg/pid"
)

func TestGatewayIPCKeepsRoutesAcrossReload(t *testing.T) {
	home := t.TempDir()
	configPath := filepath.Join(home, "config.json")
	// Keep the legacy configured ports busy. Starting or replacing any gateway
	// channel must succeed without trying to bind them.
	port := func() int {
		t.Helper()
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		require.NoError(t, err)
		t.Cleanup(func() { _ = ln.Close() })
		return ln.Addr().(*net.TCPAddr).Port
	}
	cfg := config.DefaultConfig()
	cfg.ModelList = nil
	cfg.Agents.Defaults.ModelName = ""
	cfg.Agents.Defaults.Workspace = filepath.Join(home, "workspace")
	cfg.Gateway.Host = "127.0.0.1"
	cfg.Gateway.Port = port()
	cfg.Gateway.HotReload = false
	cfg.Heartbeat.Enabled = false
	cfg.Devices.Enabled = false
	cfg.Channels = config.ChannelsConfig{
		config.ChannelPico: {
			Type: config.ChannelPico, Enabled: true,
			Settings: config.RawNode(`{"token":"ipc-test-pico"}`),
		},
		config.ChannelA2A: {
			Type: config.ChannelA2A, Enabled: true,
			Settings: config.RawNode(fmt.Sprintf(`{"port":%d,"rate_limit_per_minute":1}`, port())),
		},
	}
	require.NoError(t, config.SaveConfig(configPath, cfg))
	stop := startIPCGatewayHelper(t, home)

	transport := gatewayipc.Transport(home)
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 2 * time.Second}
	require.Eventually(t, func() bool {
		resp, err := client.Get(gatewayipc.BaseURL + "/ready")
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, 15*time.Second, 50*time.Millisecond)

	record := pid.ReadPidFileWithCheck(home)
	require.NotNil(t, record)
	require.Equal(t, pid.TransportIPC, record.Transport)
	require.NotEmpty(t, record.Token)
	raw, err := os.ReadFile(filepath.Join(home, ".picoclaw.pid"))
	require.NoError(t, err)
	var recordFields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &recordFields))
	require.NotContains(t, recordFields, "host")
	require.NotContains(t, recordFields, "port")

	resp, err := client.Get(gatewayipc.BaseURL + "/health")
	require.NoError(t, err)
	var status health.StatusResponse
	err = json.NewDecoder(resp.Body).Decode(&status)
	_ = resp.Body.Close()
	require.NoError(t, err)
	require.Equal(t, record.PID, status.PID)

	dialer := websocket.Dialer{NetDialContext: transport.DialContext, HandshakeTimeout: 2 * time.Second}
	wsURL := "ws" + strings.TrimPrefix(gatewayipc.BaseURL, "http") + "/pico/ws"
	ws, _, err := dialer.Dial(wsURL, http.Header{"Authorization": {"Bearer ipc-test-pico"}})
	require.NoError(t, err)
	require.NoError(t, ws.Close())

	card, err := http.NewRequest(http.MethodGet, gatewayipc.BaseURL+"/.well-known/agent-card.json", nil)
	require.NoError(t, err)
	card.Host = "a2a.example"
	resp, err = client.Do(card)
	require.NoError(t, err)
	cardBody, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, string(cardBody), "http://a2a.example/a2a")

	rpcStatus := func(ip string) int {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, gatewayipc.BaseURL+"/a2a", strings.NewReader(`{"method":"GetTask"}`))
		require.NoError(t, err)
		req.Header.Set(channels.SharedChannelHeader, config.ChannelA2A)
		req.Header.Set(channels.SharedRemoteIPHeader, ip)
		resp, err := client.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	require.Equal(t, http.StatusUnauthorized, rpcStatus(""))
	require.Equal(t, http.StatusUnauthorized, rpcStatus("192.0.2.1"))
	require.Equal(t, http.StatusOK, rpcStatus("127.0.0.1"))
	require.Equal(t, http.StatusTooManyRequests, rpcStatus("127.0.0.1"))
	require.Equal(t, http.StatusOK, rpcStatus("::1"))

	require.NoError(t, os.WriteFile(configPath, []byte("{invalid-json"), 0o600))
	reloadFailure := reloadGatewayOverIPC(t, client, record.Token, 1)
	require.Contains(t, reloadFailure.LastError, "error loading config")

	delete(cfg.Channels, config.ChannelA2A)
	cfg.Channels["side-camera"] = &config.Channel{
		Type: config.ChannelMaixCam, Enabled: true,
		Settings: config.RawNode(fmt.Sprintf(`{"host":"127.0.0.1","port":%d}`, port())),
	}
	require.NoError(t, config.SaveConfig(configPath, cfg))
	require.Empty(t, reloadGatewayOverIPC(t, client, record.Token, 2).LastError)
	require.Equal(t, record, pid.ReadPidFileWithCheck(home))
	resp, err = client.Do(card)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)

	maixRequest, err := http.NewRequest(http.MethodGet, gatewayipc.BaseURL+"/_ipc/maixcam?channel=side-camera", nil)
	require.NoError(t, err)
	maixRequest.Header.Set("Connection", "Upgrade")
	maixRequest.Header.Set("Upgrade", "picoclaw-maixcam")
	// Upgraded device streams have no HTTP client timeout.
	streamClient := &http.Client{Transport: transport}
	resp, err = streamClient.Do(maixRequest.WithContext(t.Context()))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusSwitchingProtocols, resp.StatusCode)
	stream, ok := resp.Body.(io.ReadWriteCloser)
	require.True(t, ok)
	_, err = io.WriteString(stream, `{"type":"heartbeat"}`)
	require.NoError(t, err)
	delete(cfg.Channels, "side-camera")
	require.NoError(t, config.SaveConfig(configPath, cfg))
	require.Empty(t, reloadGatewayOverIPC(t, client, record.Token, 3).LastError)
	done := make(chan error, 1)
	go func() {
		_, err := stream.Read(make([]byte, 1))
		done <- err
	}()
	select {
	case err := <-done:
		require.Error(t, err, "reload should close the retired device stream")
	case <-time.After(3 * time.Second):
		t.Fatal("retired MaixCam connection remained open")
	}
	stop()
	require.Nil(t, pid.ReadPidFileWithCheck(home))
}

func reloadGatewayOverIPC(t *testing.T, client *http.Client, token string, generation uint64) health.ReloadStatus {
	t.Helper()
	do := func(method, path string, token string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, gatewayipc.BaseURL+path, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		require.NoError(t, err)
		return resp
	}
	resp := do(http.MethodPost, "/reload", "wrong-token")
	_ = resp.Body.Close()
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	resp = do(http.MethodPost, "/reload", token)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusAccepted, resp.StatusCode)
	var status health.ReloadStatus
	require.Eventually(t, func() bool {
		resp := do(http.MethodGet, "/reload/status", token)
		defer resp.Body.Close()
		err := json.NewDecoder(resp.Body).Decode(&status)
		return err == nil && resp.StatusCode == http.StatusOK && status.Generation == generation && !status.InProgress
	}, 10*time.Second, 50*time.Millisecond)
	return status
}

func startIPCGatewayHelper(t *testing.T, home string) func() {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestIPCGatewayHelper$")
	cmd.Env = append(os.Environ(), "PICOCLAW_HOME="+home, "PICOCLAW_IPC_TEST_HOME="+home, "GORACE=log_path=stdout")
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	var logs bytes.Buffer
	cmd.Stdout = &logs
	cmd.Stderr = &logs
	require.NoError(t, cmd.Start())
	result := make(chan error, 1)
	go func() { result <- cmd.Wait() }()
	stopped := false
	stop := func() {
		t.Helper()
		if stopped {
			return
		}
		stopped = true
		_ = stdin.Close()
		select {
		case err := <-result:
			require.NoError(t, err, "%s", logs.String())
			if t.Failed() {
				t.Log(logs.String())
			}
		case <-time.After(15 * time.Second):
			_ = cmd.Process.Kill()
			<-result
			t.Fatalf("gateway failed to stop:\n%s", logs.String())
		}
	}
	t.Cleanup(stop)
	return stop
}

func TestIPCGatewayHelper(t *testing.T) {
	home := os.Getenv("PICOCLAW_IPC_TEST_HOME")
	if home == "" {
		return
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		cancel()
	}()
	require.NoError(t, run(ctx, false, home, filepath.Join(home, "config.json"), true))
}
