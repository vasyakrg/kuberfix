package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const (
	infisicalProjectSlug = "kuberfix"
	infisicalEnvironment = "dev"
	infisicalSecretPath  = "/"
	infisicalPlaceholder = "CHANGE_ME"
	infisicalTimeout     = 15 * time.Second
)

type commandRunner func(context.Context, ...string) ([]byte, error)

type infisicalProject struct {
	ID string `json:"id"`
}

type infisicalSecret struct {
	SecretKey   string `json:"secretKey"`
	SecretValue string `json:"secretValue"`
}

// ConfigFromInfisical reads provider settings from the kuberfix project using
// the active Infisical CLI profile. Secret values are never read from the
// process environment, logged, or written to disk by kuberfix.
func ConfigFromInfisical(ctx context.Context) (Config, error) {
	ctx, cancel := context.WithTimeout(ctx, infisicalTimeout)
	defer cancel()

	config, err := loadInfisical(ctx, runInfisicalCommand)
	if errors.Is(err, context.DeadlineExceeded) {
		return Config{}, errors.New("Infisical не ответил вовремя")
	}
	return config, err
}

func loadInfisical(ctx context.Context, run commandRunner) (Config, error) {
	projectJSON, err := run(ctx, "secrets-manager", "projects", "get", infisicalProjectSlug, "--output", "json", "--silent")
	if err != nil {
		return Config{}, err
	}
	var project infisicalProject
	if err := json.Unmarshal(projectJSON, &project); err != nil || strings.TrimSpace(project.ID) == "" {
		return Config{}, errors.New("Infisical вернул некорректные данные проекта")
	}

	secretsJSON, err := run(ctx, "secrets-manager", "secrets", "get",
		"--projectId", project.ID,
		"--env", infisicalEnvironment,
		"--path", infisicalSecretPath,
		"--output", "json",
		"--expand=false",
		"--silent",
	)
	if err != nil {
		return Config{}, err
	}
	var secrets []infisicalSecret
	if err := json.Unmarshal(secretsJSON, &secrets); err != nil {
		return Config{}, errors.New("Infisical вернул некорректный список секретов")
	}

	config := Config{BaseURL: defaultBaseURL, Model: defaultModel}
	for _, secret := range secrets {
		switch secret.SecretKey {
		case secretAPIKey:
			config.APIKey = strings.TrimSpace(secret.SecretValue)
		case secretBaseURL:
			if value := strings.TrimSpace(secret.SecretValue); value != "" {
				config.BaseURL = value
			}
		case secretModel:
			if value := strings.TrimSpace(secret.SecretValue); value != "" {
				config.Model = value
			}
		}
	}
	if config.APIKey == infisicalPlaceholder {
		config.APIKey = ""
	}
	if config.APIKey == "" {
		config.Detail = fmt.Sprintf("секрет %s не заполнен в Infisical (проект %s, %s, %s)", secretAPIKey, infisicalProjectSlug, infisicalEnvironment, infisicalSecretPath)
	}
	return config, nil
}

func runInfisicalCommand(ctx context.Context, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, "infisical", args...)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err == nil {
		return output, nil
	}
	if contextErr := ctx.Err(); contextErr != nil {
		return nil, contextErr
	}
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("Infisical CLI не найден в PATH")
	}
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		detail := strings.Join(strings.Fields(stderr.String()), " ")
		if detail != "" {
			return nil, fmt.Errorf("Infisical CLI: %s", truncateText(detail, 300))
		}
		return nil, fmt.Errorf("Infisical CLI завершился с кодом %d", exitError.ExitCode())
	}
	return nil, fmt.Errorf("запуск Infisical CLI: %w", err)
}
