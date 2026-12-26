package ai

import (
	"context"
	"errors"
	"testing"
)

func TestConfigFromEnvironment(t *testing.T) {
	values := map[string]string{
		secretAPIKey:  "host-key",
		secretBaseURL: "https://example.test/v1",
		secretModel:   "host-model",
	}
	config, ok := ConfigFromEnvironment(func(key string) string { return values[key] })
	if !ok {
		t.Fatal("expected host environment config")
	}
	if config.APIKey != "host-key" || config.BaseURL != "https://example.test/v1" || config.Model != "host-model" {
		t.Fatalf("config = %+v", config)
	}
}

func TestConfigFromEnvironmentDefaults(t *testing.T) {
	config, ok := ConfigFromEnvironment(func(key string) string {
		if key == secretAPIKey {
			return " host-key "
		}
		return ""
	})
	if !ok {
		t.Fatal("expected host environment config")
	}
	if config.APIKey != "host-key" {
		t.Fatalf("APIKey = %q", config.APIKey)
	}
	if config.BaseURL != defaultBaseURL || config.Model != defaultModel {
		t.Fatalf("defaults = %+v", config)
	}
}

func TestConfigFromEnvironmentMissingKey(t *testing.T) {
	for _, value := range []string{"", " ", secretPlaceholder} {
		_, ok := ConfigFromEnvironment(func(key string) string {
			if key == secretAPIKey {
				return value
			}
			return "https://example.test/v1"
		})
		if ok {
			t.Fatalf("configured for API key %q", value)
		}
	}
}

func TestResolveConfigPrefersEnvironment(t *testing.T) {
	called := false
	config, err := resolveConfig(
		context.Background(),
		func(key string) string {
			if key == secretAPIKey {
				return "host-key"
			}
			return ""
		},
		func(context.Context) (Config, error) {
			called = true
			return Config{}, errors.New("infisical unavailable")
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("Infisical was called with an environment key set")
	}
	if config.APIKey != "host-key" {
		t.Fatalf("APIKey = %q", config.APIKey)
	}
}

func TestResolveConfigFallsBackToInfisical(t *testing.T) {
	want := Config{APIKey: "infisical-key"}
	config, err := resolveConfig(
		context.Background(),
		func(string) string { return "" },
		func(context.Context) (Config, error) { return want, nil },
	)
	if err != nil {
		t.Fatal(err)
	}
	if config.APIKey != want.APIKey {
		t.Fatalf("config = %+v", config)
	}
}
