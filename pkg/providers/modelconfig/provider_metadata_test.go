package modelconfig

import (
	"strings"
	"testing"
)

// TestProviderMetadataDerivedFields verifies that init() correctly populates
// fields derived from the map literal: ID matches the map key, DefaultModelAllowed
// is the inverse of NoDefaultModel, and IsCreatableModelProvider ≡ IsSupportedModelProvider.
func TestProviderMetadataDerivedFields(t *testing.T) {
	for key, opt := range modelProviderOptionsByName {
		if opt.ID != key {
			t.Errorf("provider %q: ID = %q, want %q", key, opt.ID, key)
		}
		want := !opt.NoDefaultModel
		if opt.DefaultModelAllowed != want {
			t.Errorf("provider %q: DefaultModelAllowed = %v, want %v (NoDefaultModel=%v)",
				key, opt.DefaultModelAllowed, want, opt.NoDefaultModel)
		}
		if got, want := IsCreatableModelProvider(key), IsSupportedModelProvider(key); got != want {
			t.Errorf("provider %q: IsCreatableModelProvider=%v != IsSupportedModelProvider=%v",
				key, got, want)
		}
	}

	// elevenlabs is the one exception: NoDefaultModel must be true.
	el, ok := modelProviderOptionsByName["elevenlabs"]
	if !ok {
		t.Fatal("elevenlabs entry missing from catalog")
	}
	if !el.NoDefaultModel {
		t.Error("elevenlabs: NoDefaultModel should be true")
	}
	if el.DefaultModelAllowed {
		t.Error("elevenlabs: DefaultModelAllowed should be false")
	}

	// All other providers must have DefaultModelAllowed = true.
	for key, opt := range modelProviderOptionsByName {
		if key == "elevenlabs" {
			continue
		}
		if !opt.DefaultModelAllowed {
			t.Errorf("provider %q: DefaultModelAllowed should be true", key)
		}
	}
}

func TestBuildModelProviderAliasMap(t *testing.T) {
	aliases := buildModelProviderAliasMap()
	if len(aliases) == 0 {
		t.Fatal("buildModelProviderAliasMap() returned empty map")
	}

	seenAliases := make(map[string]string, len(aliases))
	for _, option := range ModelProviderOptions() {
		provider := option.ID
		got, ok := aliases[provider]
		if !ok {
			t.Fatalf("canonical provider %q missing from alias map", provider)
		}
		if got != provider {
			t.Fatalf("canonical provider %q mapped to %q", provider, got)
		}
		if existing, ok := seenAliases[provider]; ok {
			t.Fatalf("canonical provider key %q collides with provider %q", provider, existing)
		}
		seenAliases[provider] = provider
		for _, alias := range option.Aliases {
			normalized := strings.ToLower(strings.TrimSpace(alias))
			if normalized == "" {
				t.Fatalf("provider %q includes empty alias", provider)
			}
			if existing, ok := seenAliases[normalized]; ok && existing != provider {
				t.Fatalf("alias %q for provider %q collides with provider %q", alias, provider, existing)
			}
			seenAliases[normalized] = provider
			got, ok := aliases[normalized]
			if !ok {
				t.Fatalf("alias %q for provider %q missing from alias map", alias, provider)
			}
			if got != provider {
				t.Fatalf("alias %q normalized to %q, want %q", alias, got, provider)
			}
		}
	}
}
