package ai

import (
	"context"
	"os"
	"strings"
)

// ConfigFromEnvironment reads provider settings from the host environment.
// It reports false when no usable API key is present, so local development
// can fall back to Infisical.
func ConfigFromEnvironment(lookup func(string) string) (Config, bool) {
	apiKey := strings.TrimSpace(lookup(secretAPIKey))
	if apiKey == "" || apiKey == secretPlaceholder {
		return Config{}, false
	}
	config := Config{
		APIKey:  apiKey,
		BaseURL: defaultBaseURL,
		Model:   defaultModel,
	}
	if value := strings.TrimSpace(lookup(secretBaseURL)); value != "" {
		config.BaseURL = value
	}
	if value := strings.TrimSpace(lookup(secretModel)); value != "" {
		config.Model = value
	}
	return config, true
}

// LoadConfig prefers the host environment. Infisical is the local development
// fallback and is not needed on a host that provides the API key.
func LoadConfig(ctx context.Context) (Config, error) {
	if config, ok := ConfigFromEnvironment(os.Getenv); ok {
		return config, nil
	}
	return ConfigFromInfisical(ctx)
}
