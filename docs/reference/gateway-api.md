---
description: "PicoClaw Gateway HTTP API: local IPC, health and readiness endpoints, the chat WebSocket protocol, and authentication."
---
# Gateway HTTP API

The core gateway serves HTTP over local IPC scoped to the current OS user and PicoClaw home. Windows uses a named pipe. Supported Unix platforms use a Unix domain socket. Go clients connect with `gatewayipc.Transport(home)` and use `gatewayipc.BaseURL` as the HTTP origin for that transport.

The separate workbench owns the dashboard REST API and the browser's authenticated Pico proxy. [Workbench guide](../guides/webui.md)

## Gateway Endpoints

| Method | Path | Purpose | Auth |
| --- | --- | --- | --- |
| `GET` | `/health` | Liveness check; JSON `{status:"ok", uptime, pid}` | None |
| `GET` | `/ready` | Readiness check; returns 503 until the Gateway reports ready | None |
| `POST` | `/reload` | Schedule an asynchronous config reload; returns `202 {"status":"reload scheduled",...}` (503 when reload is unavailable, 405 for other methods) | Bearer token |
| `GET` | `/reload/status` | Latest reload state: `{generation, in_progress, last_error, started_at, finished_at}` (405 for other methods) | Bearer token |
| `GET` | `/pico/ws` | Pico channel WebSocket (only when the `pico` channel is enabled) | Pico token |
| `GET`/`HEAD` | `/pico/media/{id}` | Attachment download (`content-disposition: inline` for images) | Pico token |
| `POST` | `/webhook/line` | LINE channel webhook; path configurable via `LINE.webhook_path` | LINE signature |
| `POST` | `/internal/weixin/qr` | Start or poll WeChat QR binding when Weixin support is built in | Gateway bearer token |

Notes:

- **`/reload` auth**: the Gateway generates a token at startup and stores it in the PID file (`.picoclaw.pid`). Send it as `Authorization: Bearer <token>`. An empty token disables the check. `/reload/status` uses the same token.
- **Reload status**: `generation` increases when a reload starts. Callers that triggered a reload can poll `/reload/status` until `generation` advances and `in_progress` is `false`; a non-empty `last_error` means the reload failed and the previous configuration is still active.
- **Channel handlers**: HTTP-based channels register their own routes on the same server (for example the LINE webhook above). A channel that is not enabled does not expose its routes.
- **Health probe** can run inside the gateway container. Use `picoclaw gateway health` to request `/health` over IPC. [Docker guide](../guides/docker.md)

The workbench backend can send one QR request to `picoclaw auth weixin --json` through stdin when the gateway is stopped. That command and the private IPC handler share the same protocol. A `start` reply supplies QR display content and continuation state. A `poll` request passes that state back unchanged. The backend keeps the continuation outside browser responses. On confirmation the core saves the binding to its configuration and returns the status and account ID. The CLI can still present the interactive QR flow with `picoclaw auth weixin`.

## Pico WebSocket Protocol

`/pico/ws` is the JSON protocol used by the Web UI chat, the `pico` channel clients, and channel proxies. When the `pico` channel is enabled:

- **Authentication**: `Authorization: Bearer <pico-token>`, or `Sec-WebSocket-Protocol: token.<token>` (echoed back on upgrade), or `?token=` only when `allow_token_query` is enabled.
- **Session**: pass `?session_id=<id>` on the URL to continue an existing session; otherwise the server generates one. The channel treats the conversation as `pico:<sessionID>`.
- **All-session observer**: pass `?all_sessions=1` to open a read-only observer connection that receives lightweight `session.activity` events for every session. Observer connections do not receive message content and reject `message.send`/`media.send` frames.
- **Limits**: the endpoint returns 503 when the channel is not running or the connection limit (`max_connections`, default 100) is exceeded.

Every frame is a JSON envelope:

```json
{
  "type": "message.send",
  "id": "optional-frame-id",
  "session_id": "optional-session-id",
  "timestamp": 0,
  "payload": {}
}
```

| Direction | `type` values |
| --- | --- |
| Client → server | `message.send`, `media.send`, `ping` |
| Server → client | `message.create`, `message.update`, `message.delete`, `media.create`, `typing.start`, `typing.stop`, `session.compaction`, `context.usage`, `session.activity`, `error`, `pong` |

Payload keys of interest: `content`, `message_id`, `kind` (`thought`, `tool_calls`, `tool_result`, `tool_feedback`, `approval`, `approval_notice`, `model_failover`), `tool_calls`, `tool_call_id`, `model_name`, `usage`, `final`, and the legacy `thought` boolean. `typing.start` events carry `started_at` (epoch milliseconds) so clients can render an accurate elapsed time. When a client connects while a turn is already running, the server replays the active `typing.start` state with `started_at`; all-session observers receive the equivalent `session.activity` snapshot. `session.compaction` carries `phase: "running"` while the agent is summarizing older context, `phase: "completed"` when a compaction changed the stored context, and `phase: "idle"` when a compaction attempt produced no summary; clients use it to render an in-conversation compaction indicator. `context.usage` is an ephemeral per-session snapshot, sent before each LLM call during a turn, whose `context_usage` payload has the same shape as the one attached to final messages (`used_tokens`, `total_tokens`, `history_tokens`, `compress_at_tokens`, `summarize_at_tokens`, `used_percent`); clients use it to refresh the composer context ring while the turn grows. It is delivered only to the session connection and does not emit `session.activity`. `session.activity` events carry the originating `session_id` and an `event` payload equal to the underlying event type (for example, `typing.start` or `message.create`). The activity payload includes `final: true` when the underlying message is the turn's final response; observers use that flag to set unread state only after a completed answer, while non-final message activity and `typing.start` indicate a running turn. Tool call and tool result card updates are delivered only to their session connection and do not emit `session.activity` events. While a foreground `exec` command is running, the server pushes repeated `tool_result` messages for the same `tool_call_id` (throttled to four per second and deduplicated); clients replace the call's output each time, and the final `tool_result` replaces it with the complete bounded result. Observers never receive message content.
