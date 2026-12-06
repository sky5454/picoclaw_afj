package channels

import (
	"context"
	"net/http"
)

const (
	// These headers are set by trusted proxies before requests enter gateway IPC.
	SharedChannelHeader  = "X-Picoclaw-Channel"
	SharedRemoteIPHeader = "X-Picoclaw-Remote-IP"

	LINEWebhookIPCPath = "/_ipc/line"
	MaixCamIPCPath     = "/_ipc/maixcam"
)

// sharedHTTPStarter starts a channel on the manager's existing HTTP server.
type sharedHTTPStarter interface {
	StartOnSharedHTTP(context.Context) error
}

// sharedHTTPChannel exposes method and path patterns keyed by channel instance.
type sharedHTTPChannel interface {
	SharedHTTPRoutes() map[string]http.Handler
}

// WebhookHandler is an optional interface for channels that receive messages
// via HTTP webhooks. Manager discovers channels implementing this interface
// and registers them on the shared HTTP server.
type WebhookHandler interface {
	// WebhookPath returns the path to mount this handler on the shared server.
	// Examples: "/webhook/line", "/webhook/wecom"
	WebhookPath() string
	http.Handler // ServeHTTP(w http.ResponseWriter, r *http.Request)
}
