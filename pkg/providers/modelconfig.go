package providers

import (
	"context"
	"net/http"

	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/providers/modelconfig"
)

type (
	ModelProviderOption = modelconfig.ModelProviderOption
	ModelRef            = modelconfig.ModelRef
	UpstreamModelEntry  = modelconfig.UpstreamModelEntry
)

func ModelProviderOptions() []ModelProviderOption {
	return modelconfig.ModelProviderOptions()
}

func IsSupportedModelProvider(provider string) bool {
	return modelconfig.IsSupportedModelProvider(provider)
}

func IsModelProviderFetchable(provider string) bool {
	return modelconfig.IsModelProviderFetchable(provider)
}

func IsCreatableModelProvider(provider string) bool {
	return modelconfig.IsCreatableModelProvider(provider)
}

func IsDefaultModelProvider(provider string) bool {
	return modelconfig.IsDefaultModelProvider(provider)
}

func SplitModelProviderAndID(model, defaultProvider string) (string, string) {
	return modelconfig.SplitModelProviderAndID(model, defaultProvider)
}

func ParseModelRef(raw, defaultProvider string) *ModelRef {
	return modelconfig.ParseModelRef(raw, defaultProvider)
}

func NormalizeProvider(provider string) string {
	return modelconfig.NormalizeProvider(provider)
}

func ModelKey(provider, model string) string {
	return modelconfig.ModelKey(provider, model)
}

func ExtractProtocol(cfg *config.ModelConfig) (string, string) {
	return modelconfig.ExtractProtocol(cfg)
}

func ResolveAPIBase(cfg *config.ModelConfig) string {
	return modelconfig.ResolveAPIBase(cfg)
}

func ResolveModelConfig(cfg *config.Config, model string) (*config.ModelConfig, error) {
	return modelconfig.ResolveModelConfig(cfg, model)
}

func IsEmptyAPIKeyAllowedForProtocol(protocol string) bool {
	return modelconfig.IsEmptyAPIKeyAllowedForProtocol(protocol)
}

func IsHTTPAPIProtocol(protocol string) bool {
	return modelconfig.IsHTTPAPIProtocol(protocol)
}

func DefaultAPIBaseForProtocol(protocol string) string {
	return modelconfig.DefaultAPIBaseForProtocol(protocol)
}

func ListUpstreamModels(ctx context.Context, fetchURL string, client *http.Client, headers http.Header) ([]UpstreamModelEntry, error) {
	return modelconfig.ListUpstreamModels(ctx, fetchURL, client, headers)
}
