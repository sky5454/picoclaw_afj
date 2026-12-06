package dashboard

import "github.com/sipeed/picoclaw/pkg/config"

// ConnectionState is the observable lifecycle state of a configured MCP server.
type ConnectionState string

const (
	ConnectionDisabled     ConnectionState = "disabled"
	ConnectionDisconnected ConnectionState = "disconnected"
	ConnectionConnecting   ConnectionState = "connecting"
	ConnectionConnected    ConnectionState = "connected"
	ConnectionError        ConnectionState = "error"
)

// ServerStatus is a point-in-time runtime snapshot. Config and tool schemas are
// intentionally kept internal to PicoClaw; API layers must convert this value to
// DashboardServer before returning it to a browser.
type ServerStatus[T any] struct {
	Name   string
	Config config.MCPServerConfig
	State  ConnectionState
	Error  string
	Tools  []T
}
