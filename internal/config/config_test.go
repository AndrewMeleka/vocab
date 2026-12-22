package config

import (
	"os"
	"strings"
	"testing"
)

// writeConfig points HOME at a temp dir holding a config.toml with content.
func writeConfig(t *testing.T, content string) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadProviderAndHost(t *testing.T) {
	const def = "http://localhost:11434"
	tests := []struct {
		name, content, provider, host string
	}{
		{"old file", "ollama_host = \"http://old:1\"\nmodel = \"m\"\n", ProviderOllama, "http://old:1"},
		{"new file", "provider = \"llama\"\nhost = \"https://new\"\nmodel = \"m\"\n", ProviderLlama, "https://new"},
		{"host wins over ollama_host", "host = \"http://new\"\nollama_host = \"http://old\"\nmodel = \"m\"\n", ProviderOllama, "http://new"},
		{"empty host falls back", "host = \"\"\nollama_host = \"http://old\"\nmodel = \"m\"\n", ProviderOllama, "http://old"},
		{"no host", "model = \"m\"\n", ProviderOllama, def},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			writeConfig(t, tt.content)
			cfg, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Provider != tt.provider || cfg.Host != tt.host || cfg.Model != "m" {
				t.Errorf("got provider=%q host=%q model=%q", cfg.Provider, cfg.Host, cfg.Model)
			}
			if cfg.StoryWordCount != defaults().StoryWordCount {
				t.Errorf("StoryWordCount = %d, want default", cfg.StoryWordCount)
			}
		})
	}
}

func TestLoadInvalidProvider(t *testing.T) {
	writeConfig(t, `provider = "openai"`)
	_, err := Load()
	if err == nil {
		t.Fatal("want error")
	}
	for _, want := range []string{`"openai"`, `"ollama"`, `"llama"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

func TestSaveOmitsDeprecatedKey(t *testing.T) {
	path := writeConfig(t, `ollama_host = "http://old:1"`)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "ollama_host") {
		t.Errorf("saved file contains ollama_host:\n%s", data)
	}
	if got, err := Load(); err != nil || got.Host != "http://old:1" {
		t.Errorf("reload: host=%q err=%v", got.Host, err)
	}
}

func TestLoadFirstRunWritesDefaults(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	first, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	again, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if first.Provider != ProviderOllama || again.Host != first.Host || again.Host != defaults().Host {
		t.Errorf("first=%+v again=%+v", first, again)
	}
}
