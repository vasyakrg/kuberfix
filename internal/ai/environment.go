package ai

import (
	"context"
	"os"
	"strings"
)

// ConfigFromEnvironment reads provider settings from the environment. It
// reports false when no usable API key is present, so development can fall
// back to Infisical.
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

// LoadConfig prefers the environment in every mode. Infisical is an optional
// fallback and is never called when the API key is set.
func LoadConfig(ctx context.Context) (Config, error) {
	return resolveConfig(ctx, os.Getenv, ConfigFromInfisical)
}

func resolveConfig(
	ctx context.Context,
	lookup func(string) string,
	loadInfisical func(context.Context) (Config, error),
) (Config, error) {
	if config, ok := ConfigFromEnvironment(lookup); ok {
		return config, nil
	}
	return loadInfisical(ctx)
}
