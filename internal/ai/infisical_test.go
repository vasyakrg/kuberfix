package ai

import (
	"context"
	"strings"
	"testing"
)

func TestLoadInfisicalConfig(t *testing.T) {
	var calls [][]string
	run := func(_ context.Context, args ...string) ([]byte, error) {
		calls = append(calls, append([]string(nil), args...))
		switch args[1] {
		case "projects":
			return []byte(`{"id":"project-id","slug":"kuberfix"}`), nil
		case "secrets":
			return []byte(`[
				{"secretKey":"KUBERFIX_AI_API_KEY","secretValue":" provider-key "},
				{"secretKey":"KUBERFIX_AI_BASE_URL","secretValue":"https://example.test/v1"},
				{"secretKey":"KUBERFIX_AI_MODEL","secretValue":"custom-model"}
			]`), nil
		default:
			t.Fatalf("unexpected command: %v", args)
			return nil, nil
		}
	}

	config, err := loadInfisical(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	if config.APIKey != "provider-key" || config.BaseURL != "https://example.test/v1" || config.Model != "custom-model" {
		t.Fatalf("config = %+v", config)
	}
	if config.Detail != "" {
		t.Fatalf("detail = %q", config.Detail)
	}
	if len(calls) != 2 {
		t.Fatalf("calls = %d", len(calls))
	}
	second := strings.Join(calls[1], " ")
	for _, want := range []string{"--projectId project-id", "--env dev", "--path /", "--expand=false"} {
		if !strings.Contains(second, want) {
			t.Fatalf("secret lookup lacks %q: %s", want, second)
		}
	}
}

func TestLoadInfisicalConfigMissingKey(t *testing.T) {
	for _, value := range []string{"", "CHANGE_ME"} {
		run := func(_ context.Context, args ...string) ([]byte, error) {
			if args[1] == "projects" {
				return []byte(`{"id":"project-id"}`), nil
			}
			return []byte(`[{"secretKey":"KUBERFIX_AI_API_KEY","secretValue":"` + value + `"}]`), nil
		}
		config, err := loadInfisical(context.Background(), run)
		if err != nil {
			t.Fatal(err)
		}
		if config.APIKey != "" {
			t.Fatalf("APIKey = %q for value %q", config.APIKey, value)
		}
		if !strings.Contains(config.Detail, "не заполнен") {
			t.Fatalf("detail = %q", config.Detail)
		}
		if config.BaseURL != defaultBaseURL || config.Model != defaultModel {
			t.Fatalf("defaults = %+v", config)
		}
	}
}

func TestLoadInfisicalDoesNotEchoOutputOnParseError(t *testing.T) {
	run := func(_ context.Context, args ...string) ([]byte, error) {
		return []byte(`{"secretValue":"do-not-leak"}`), nil
	}
	_, err := loadInfisical(context.Background(), run)
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "do-not-leak") {
		t.Fatalf("error leaks CLI stdout: %v", err)
	}
}
