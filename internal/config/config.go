package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Supported values for Config.Provider.
const (
	ProviderOllama = "ollama"
	ProviderLlama  = "llama" // any OpenAI-compatible server: llama.cpp, llama-swap
)

type Config struct {
	Provider         string `toml:"provider"`
	Host             string `toml:"host"`
	Model            string `toml:"model"`
	SuggestWordCount int    `toml:"suggest_word_count"`
	StoryWordCount   int    `toml:"story_word_count"`
	BoxIntervalDays  []int  `toml:"box_interval_days"`
}

// ProviderLabel is the human-readable name of the active provider.
func (c Config) ProviderLabel() string {
	if c.Provider == ProviderLlama {
		return "llama.cpp"
	}
	return "Ollama"
}

func defaults() Config {
	return Config{
		Provider:         ProviderOllama,
		Host:             "http://localhost:11434",
		Model:            "llama3.2",
		SuggestWordCount: 3,
		StoryWordCount:   5,
		BoxIntervalDays:  []int{1, 3, 7, 14, 30},
	}
}

// Dir returns ~/.config/vocab, creating it if missing.
func Dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".config", "vocab")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.toml"), nil
}

func HistoryPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "history.json"), nil
}

func DBPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "vocab.db"), nil
}

// Load reads config.toml, writing defaults on first run.
func Load() (Config, error) {
	path, err := Path()
	if err != nil {
		return Config{}, err
	}
	cfg := defaults()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := Save(cfg); err != nil {
			return cfg, err
		}
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	// ollama_host is the deprecated name of host: still read, never written.
	file := struct {
		Config
		OllamaHost string `toml:"ollama_host"`
	}{Config: cfg}
	file.Host = "" // so an absent host can fall back to ollama_host
	if _, err := toml.Decode(string(data), &file); err != nil {
		return cfg, fmt.Errorf("decode %s: %w", path, err)
	}
	cfg = file.Config
	if cfg.Host == "" {
		cfg.Host = file.OllamaHost
	}
	if cfg.Host == "" {
		cfg.Host = defaults().Host
	}
	switch cfg.Provider {
	case "":
		cfg.Provider = ProviderOllama
	case ProviderOllama, ProviderLlama:
	default:
		return cfg, fmt.Errorf("%s: invalid provider %q (must be %q or %q)",
			path, cfg.Provider, ProviderOllama, ProviderLlama)
	}
	if cfg.Model == "" {
		cfg.Model = defaults().Model
	}
	if cfg.SuggestWordCount <= 0 {
		cfg.SuggestWordCount = defaults().SuggestWordCount
	}
	if cfg.StoryWordCount <= 0 {
		cfg.StoryWordCount = defaults().StoryWordCount
	}
	if len(cfg.BoxIntervalDays) == 0 {
		cfg.BoxIntervalDays = defaults().BoxIntervalDays
	}
	return cfg, nil
}

func Save(cfg Config) error {
	path, err := Path()
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := toml.NewEncoder(f)
	return enc.Encode(cfg)
}
