// PicoClaw - Ultra-lightweight personal AI agent
// License: MIT
//
// Copyright (c) 2026 PicoClaw contributors

package providers

import (
	"fmt"
	"strings"

	"github.com/sipeed/picoclaw/pkg/config"
)

// DefaultModelRef returns what Agents.Defaults.ModelName should hold once
// CreateProvider has returned modelID. A name that matches a model_list entry
// is an alias and must survive: replacing it with the upstream model ID hides
// the entry from the agent, which then loses its per-model settings (streaming,
// thinking level) and resolves the model under the default provider. Raw
// references that name no entry are replaced by modelID, as before.
func DefaultModelRef(cfg *config.Config, modelID string) string {
	name := strings.TrimSpace(cfg.Agents.Defaults.GetModelName())
	if modelID == "" {
		return name
	}
	for _, m := range cfg.ModelList {
		if m != nil && name != "" && m.ModelName == name {
			return name
		}
	}
	return modelID
}

// CreateProvider creates a provider based on the configuration.
// It uses the model_list configuration (new format) to create providers.
// The old providers config is automatically converted to model_list during config loading.
// Returns the provider, the model ID to use, and any error.
func CreateProvider(cfg *config.Config) (LLMProvider, string, error) {
	model := cfg.Agents.Defaults.GetModelName()

	// Must have model_list at this point
	if len(cfg.ModelList) == 0 {
		return nil, "", fmt.Errorf("no providers configured. Please add entries to model_list in your config")
	}

	modelCfg, err := ResolveModelConfig(cfg, model)
	if err != nil {
		return nil, "", fmt.Errorf("model %q not found in model_list: %w", model, err)
	}

	// Inject global workspace if not set in model config
	if modelCfg.Workspace == "" {
		modelCfg.Workspace = cfg.WorkspacePath()
	}

	// Use factory to create provider
	provider, modelID, err := CreateProviderFromConfig(modelCfg)
	if err != nil {
		return nil, "", fmt.Errorf("failed to create provider for model %q: %w", model, err)
	}

	return provider, modelID, nil
}
