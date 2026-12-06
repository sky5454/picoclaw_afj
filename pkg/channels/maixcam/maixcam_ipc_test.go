package maixcam

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/sipeed/picoclaw/pkg/bus"
	"github.com/sipeed/picoclaw/pkg/channels"
	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/gatewayipc"
)

func TestSharedHTTPUpgradePreservesDeviceBytes(t *testing.T) {
	home := t.TempDir()
	listener, err := gatewayipc.Listen(home)
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	messageBus := bus.NewMessageBus()
	t.Cleanup(messageBus.Close)
	channel, err := NewMaixCamChannel(&config.Channel{}, &config.MaixCamSettings{}, messageBus)
	require.NoError(t, err)
	require.NoError(t, channel.StartOnSharedHTTP(t.Context()))
	t.Cleanup(func() { _ = channel.Stop(t.Context()) })
	mux := http.NewServeMux()
	for pattern, handler := range channel.SharedHTTPRoutes() {
		mux.Handle(pattern, handler)
	}
	server := &http.Server{Handler: mux}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })

	conn, err := gatewayipc.Transport(home).DialContext(t.Context(), "tcp", "gateway.local:80")
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.SetDeadline(time.Now().Add(3*time.Second)))

	_, err = io.WriteString(conn, "GET "+channels.MaixCamIPCPath+" HTTP/1.1\r\n"+
		"Host: gateway.local\r\nConnection: Upgrade\r\nUpgrade: picoclaw-maixcam\r\n\r\n"+
		`{"type":"person_detected","data":{"class_name":"IPC test"}}`)
	require.NoError(t, err)
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, &http.Request{Method: http.MethodGet})
	require.NoError(t, err)
	_ = response.Body.Close()
	require.Equal(t, http.StatusSwitchingProtocols, response.StatusCode)

	select {
	case message := <-messageBus.InboundChan():
		require.Contains(t, message.Content, "IPC test")
	case <-time.After(3 * time.Second):
		t.Fatal("pre-buffered JSON was not delivered to the channel")
	}
	sent := make(chan error, 1)
	go func() {
		_, err := channel.Send(t.Context(), bus.OutboundMessage{Content: "reply", ChatID: "default"})
		sent <- err
	}()
	var responseBody map[string]any
	require.NoError(t, json.NewDecoder(reader).Decode(&responseBody))
	require.NoError(t, <-sent)
	require.Equal(t, "command", responseBody["type"])
	require.Equal(t, "reply", responseBody["message"])
}
