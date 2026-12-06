package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sipeed/picoclaw/cmd/picoclaw/internal"
	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/portable"
)

func TestConfigurePortableInstall(t *testing.T) {
	for _, tc := range []struct {
		name       string
		marker     string
		legacyPair bool
		home       bool
		config     bool
		blocked    bool
		wantLocal  bool
	}{
		{name: "marked installation after a profile and cache reset", marker: portable.MarkerContents, wantLocal: true},
		{name: "paired installation before installers wrote the marker", legacyPair: true, wantLocal: true},
		{name: "standalone executable in bin"},
		{name: "standalone executable with an invalid marker", marker: portable.MarkerContents + "additional bytes"},
		{name: "explicit home", marker: portable.MarkerContents, home: true},
		{name: "explicit config", marker: portable.MarkerContents, config: true},
		{name: "portable cache path blocked", marker: portable.MarkerContents, blocked: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, fallback := t.TempDir(), t.TempDir()
			bin := filepath.Join(root, "bin")
			if err := os.Mkdir(bin, 0o700); err != nil {
				t.Fatal(err)
			}
			executable := filepath.Join(bin, "picoclaw.exe")
			if err := os.WriteFile(executable, nil, 0o700); err != nil {
				t.Fatal(err)
			}
			if tc.legacyPair {
				if err := os.WriteFile(filepath.Join(bin, "picoclaw-desktop.exe"), nil, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if tc.marker != "" {
				if err := os.WriteFile(filepath.Join(root, portable.MarkerName), []byte(tc.marker), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.blocked {
				if err := os.WriteFile(filepath.Join(root, "cache"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			home, configPath := "", ""
			if tc.home {
				home = filepath.Join(fallback, "other-home")
			}
			if tc.config {
				configPath = filepath.Join(fallback, "other-config.json")
			}
			t.Setenv("HOME", fallback)
			t.Setenv("USERPROFILE", fallback)
			t.Setenv(config.EnvHome, home)
			t.Setenv(config.EnvConfig, configPath)
			t.Setenv("TEMP", fallback)
			t.Setenv("TMP", fallback)

			if err := configurePortableInstall(executable); (err != nil) != tc.blocked {
				t.Fatalf("configurePortableInstall returned %v", err)
			}
			wantTemp := fallback
			if tc.wantLocal {
				home, wantTemp = filepath.Join(root, "data"), filepath.Join(root, "cache", "tmp")
				for _, dir := range []string{home, wantTemp} {
					if info, err := os.Stat(dir); err != nil || !info.IsDir() {
						t.Fatalf("portable directory %q was not created: %v", dir, err)
					}
				}
			}
			if configPath == "" {
				configHome := home
				if configHome == "" {
					configHome = filepath.Join(fallback, ".picoclaw")
				}
				configPath = filepath.Join(configHome, "config.json")
			}
			if got := internal.GetConfigPath(); got != configPath {
				t.Errorf("config path = %q, want %q", got, configPath)
			}
			if os.Getenv(config.EnvHome) != home || os.Getenv("TEMP") != wantTemp || os.Getenv("TMP") != wantTemp {
				t.Error("portable environment did not preserve or set the expected data and temp paths")
			}
		})
	}
}
