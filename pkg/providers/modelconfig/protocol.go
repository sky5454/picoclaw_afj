package modelconfig

import (
	"strings"

	"github.com/sipeed/picoclaw/pkg/config"
)

// ExtractProtocol extracts the effective protocol and model identifier from a
// model configuration.
//
// The explicit Provider field takes precedence. When Provider is empty, the
// protocol is inferred from Model. Plain model names default to "openai".
// Provider-prefixed models strip the first slash-separated segment from the
// returned model ID.
//
// The returned protocol is normalized to the provider's canonical spelling.
// Examples:
//   - Model "openai/gpt-4o" -> ("openai", "gpt-4o")
//   - Model "nvidia/z-ai/glm-5.1" -> ("nvidia", "z-ai/glm-5.1")
//   - Provider "nvidia", Model "z-ai/glm-5.1" -> ("nvidia", "z-ai/glm-5.1")
//   - Provider "openai", Model "openai/gpt-4o" -> ("openai", "openai/gpt-4o")
//   - Provider "opencode-go", Model "opencode-go/glm-5.3-flash" ->
//     ("opencode-go", "glm-5.3-flash")
//   - Model "gpt-4o" -> ("openai", "gpt-4o")
func ExtractProtocol(cfg *config.ModelConfig) (protocol, modelID string) {
	if cfg == nil {
		return "", ""
	}

	model := strings.TrimSpace(cfg.Model)
	if provider := strings.TrimSpace(cfg.Provider); provider != "" {
		protocol = NormalizeProvider(provider)
		return protocol, normalizeExplicitModelID(protocol, model)
	}
	return SplitModelProviderAndID(model, "openai")
}

// normalizeExplicitModelID keeps the documented "model is sent verbatim with
// an explicit provider" behavior for every provider except OpenCode Go. Its
// model IDs are flat and routing depends on the vendor prefix, so a repeated
// "opencode-go/" segment breaks both endpoint routing and upstream lookup.
func normalizeExplicitModelID(protocol, model string) string {
	if protocol != "opencode-go" {
		return model
	}
	return normalizeOpenCodeGoModelID(model)
}

// ResolveAPIBase returns the configured API base, or the protocol default when
// the model uses an HTTP-based provider family with a known default endpoint.
func ResolveAPIBase(cfg *config.ModelConfig) string {
	if cfg == nil {
		return ""
	}
	if apiBase := strings.TrimSpace(cfg.APIBase); apiBase != "" {
		return strings.TrimRight(apiBase, "/")
	}
	protocol, _ := ExtractProtocol(cfg)
	return strings.TrimRight(getDefaultAPIBase(protocol), "/")
}

// normalizeOpenCodeGoModelID drops a redundant "opencode-go/" segment from a
// model ID. OpenCode Go exposes flat model IDs, so the prefix is never part of
// the upstream name; keeping it also hides the vendor prefix used by
// opencodeGoRoute. Other providers keep their model ID untouched.
func normalizeOpenCodeGoModelID(modelID string) string {
	modelID = strings.TrimSpace(modelID)
	prefix, rest, found := strings.Cut(modelID, "/")
	if !found || NormalizeProvider(prefix) != "opencode-go" {
		return modelID
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return modelID
	}
	return rest
}

func isEmptyAPIKeyAllowed(protocol string) bool {
	option, ok := modelProviderOptionForName(protocol)
	return ok && option.EmptyAPIKeyAllowed
}

// IsEmptyAPIKeyAllowedForProtocol reports whether a protocol allows requests
// without api_key when using its default local endpoint.
func IsEmptyAPIKeyAllowedForProtocol(protocol string) bool {
	protocol = strings.ToLower(strings.TrimSpace(protocol))
	return isEmptyAPIKeyAllowed(protocol)
}

// IsHTTPAPIProtocol reports whether a provider uses an HTTP API base in the
// model configuration path. This excludes providers such as Bedrock, CLI
// bridges, and OAuth-only managed providers even if they do not require an
// explicit api_key field.
func IsHTTPAPIProtocol(protocol string) bool {
	protocol = NormalizeProvider(protocol)
	option, ok := modelProviderOptionsByName[protocol]
	return ok && option.httpAPI
}

// DefaultAPIBaseForProtocol returns the configured default API base for a protocol.
// It returns empty string if the protocol has no default base.
func DefaultAPIBaseForProtocol(protocol string) string {
	protocol = strings.ToLower(strings.TrimSpace(protocol))
	return getDefaultAPIBase(protocol)
}

// getDefaultAPIBase returns the default API base URL for a given protocol.
func getDefaultAPIBase(protocol string) string {
	option, ok := modelProviderOptionForName(protocol)
	if !ok {
		return ""
	}
	return option.DefaultAPIBase
}
