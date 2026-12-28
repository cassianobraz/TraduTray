package config

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultAPIURL  = "https://api-free.deepl.com/v2/translate"
	keyEnvironment = "DEEPL_AUTH_KEY"
)

type Settings struct {
	DeepLAuthKey string
	DeepLAPIURL  string
}

func Load() Settings {
	loadDotEnv()
	key := strings.TrimSpace(os.Getenv(keyEnvironment))
	return Settings{DeepLAuthKey: key, DeepLAPIURL: defaultAPIURL}
}

// loadDotEnv reads a small KEY=VALUE subset without introducing a dependency.
// Environment variables already set by the process take precedence.
func loadDotEnv() {
	paths := []string{".env"}
	if executable, err := os.Executable(); err == nil {
		executableDirectory := filepath.Dir(executable)
		paths = append(paths,
			filepath.Join(executableDirectory, ".env"),
			filepath.Join(executableDirectory, "..", ".env"),
		)
	}
	var data []byte
	for _, path := range paths {
		loaded, err := os.ReadFile(path)
		if err == nil {
			data = loaded
			break
		}
	}
	if data == nil {
		return
	}
	for _, line := range strings.Split(strings.TrimPrefix(string(data), "\uFEFF"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(os.Getenv(strings.TrimSpace(name))) != "" {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		_ = os.Setenv(strings.TrimSpace(name), value)
	}
}
