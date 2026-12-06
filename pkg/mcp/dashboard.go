package mcp

import (
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/mcp/dashboard"
)

const RedactedValue = dashboard.RedactedValue

type (
	DashboardResponse  = dashboard.DashboardResponse
	DashboardServer    = dashboard.DashboardServer
	DashboardTool      = dashboard.DashboardTool
	DashboardParameter = dashboard.DashboardParameter
)

func BuildDashboardResponse(globalEnabled, discoveryEnabled, runtimeAvailable bool, statuses map[string]ServerStatus) DashboardResponse {
	return dashboard.BuildDashboardResponse(globalEnabled, discoveryEnabled, runtimeAvailable, statuses,
		func(tool *sdkmcp.Tool) (string, string, any) {
			if tool == nil {
				return "", "", nil
			}
			return tool.Name, tool.Description, tool.InputSchema
		})
}

func SanitizeDashboardResponse(response *DashboardResponse) {
	dashboard.SanitizeDashboardResponse(response)
}

func SanitizeDashboardResponseWithServers(response *DashboardResponse, servers map[string]config.MCPServerConfig) {
	dashboard.SanitizeDashboardResponseWithServers(response, servers)
}

func RedactServerConfig(cfg config.MCPServerConfig) config.MCPServerConfig {
	return dashboard.RedactServerConfig(cfg)
}

func RestoreServerConfigRedactions(incoming, existing config.MCPServerConfig) config.MCPServerConfig {
	return dashboard.RestoreServerConfigRedactions(incoming, existing)
}

func RedactText(value string, knownValues []string) string {
	return dashboard.RedactText(value, knownValues)
}
