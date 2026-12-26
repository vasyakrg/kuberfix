package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/vasyakrg/kuberfix/internal/cluster"
)

const (
	secretBaseURL     = "KUBERFIX_AI_BASE_URL"
	secretModel       = "KUBERFIX_AI_MODEL"
	secretAPIKey      = "KUBERFIX_AI_API_KEY"
	secretPlaceholder = "CHANGE_ME"

	defaultBaseURL = "https://api.openai.com/v1"
	defaultModel   = "gpt-4o-mini"

	maxMessageBytes         = 8000
	maxAnswerBytes          = maxMessageBytes - 4
	maxHistoryMessages      = 30
	maxHistoryBytes         = 48000
	maxResponseBytes        = 2 << 20
	maxProviderRequestBytes = 2 << 20
	maxToolRounds           = 8
	maxToolCalls            = 12
	maxToolResultBytes      = 64 << 10
)

var (
	// ErrNotConfigured means no provider credentials are available.
	ErrNotConfigured = errors.New("ИИ-провайдер не настроен")
	// ErrInvalidInput means the chat request cannot be sent to a provider.
	ErrInvalidInput = errors.New("некорректный запрос к ИИ")
)

// Config holds the OpenAI-compatible provider settings loaded from the host
// environment or, for local development, from Infisical.
type Config struct {
	BaseURL string
	Model   string
	APIKey  string
	// Detail explains why the provider is unavailable when APIKey is empty.
	Detail string
}

// Status describes provider availability without exposing credentials.
type Status struct {
	Configured bool   `json:"configured"`
	Provider   string `json:"provider"`
	Model      string `json:"model"`
	Detail     string `json:"detail,omitempty"`
}

// Message is one user or assistant turn sent by the browser.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatRequest contains the server-built snapshot context and prior chat turns.
type ChatRequest struct {
	Snapshot *cluster.Snapshot
	Issue    *cluster.Issue
	Messages []Message
	Tools    cluster.Toolbox
}

// ChatResponse is the answer shown in the UI.
type ChatResponse struct {
	Answer string `json:"answer"`
}

// Client calls an OpenAI-compatible Chat Completions endpoint.
type Client struct {
	endpoint   string
	apiKey     string
	model      string
	provider   string
	configured bool
	detail     string
	httpClient *http.Client
}

// New validates configured settings and creates a provider client. A missing
// API key creates a disabled client instead of an error so the UI can explain
// how to configure it.
func New(config Config) (*Client, error) {
	baseURL := strings.TrimSpace(config.BaseURL)
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	model := strings.TrimSpace(config.Model)
	if model == "" {
		model = defaultModel
	}
	apiKey := strings.TrimSpace(config.APIKey)

	client := &Client{
		apiKey:     apiKey,
		model:      model,
		provider:   providerName(baseURL),
		httpClient: &http.Client{Timeout: 60 * time.Second, CheckRedirect: rejectRedirect},
	}
	if apiKey == "" {
		client.detail = config.Detail
		if client.detail == "" {
			client.detail = "секрет " + secretAPIKey + " не заполнен"
		}
		return client, nil
	}

	parsed, err := parseBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	client.endpoint = endpointURL(parsed)
	client.provider = providerNameFromURL(parsed)
	client.configured = true
	return client, nil
}

// Status reports whether requests can be sent and which provider/model serve them.
func (c *Client) Status() Status {
	return Status{
		Configured: c.configured,
		Provider:   c.provider,
		Model:      c.model,
		Detail:     c.detail,
	}
}

// Chat sends the issue context and conversation to the provider.
func (c *Client) Chat(ctx context.Context, request ChatRequest) (ChatResponse, error) {
	if !c.configured {
		return ChatResponse{}, fmt.Errorf("%w: проверьте настройки ИИ-провайдера", ErrNotConfigured)
	}
	if request.Snapshot == nil {
		return ChatResponse{}, fmt.Errorf("%w: нет снимка кластера", ErrInvalidInput)
	}
	if request.Issue != nil && strings.TrimSpace(request.Issue.ID) == "" {
		return ChatResponse{}, fmt.Errorf("%w: не указана проблема", ErrInvalidInput)
	}
	if request.Issue == nil && !hasUserMessage(request.Messages) {
		return ChatResponse{}, fmt.Errorf("%w: не задан вопрос о кластере", ErrInvalidInput)
	}
	if err := ValidateMessages(request.Messages); err != nil {
		return ChatResponse{}, err
	}

	messages, err := c.buildMessages(request)
	if err != nil {
		return ChatResponse{}, err
	}
	return c.chatWithTools(ctx, messages, request.Tools)
}

func (c *Client) chatWithTools(ctx context.Context, messages []apiMessage, toolbox cluster.Toolbox) (ChatResponse, error) {
	var available []chatTool
	if toolbox != nil {
		for _, definition := range toolbox.Definitions() {
			available = append(available, chatTool{
				Type: "function",
				Function: chatToolFunction{
					Name:        definition.Name,
					Description: definition.Description,
					Parameters:  definition.Parameters,
				},
			})
		}
	}
	if len(available) == 0 {
		message, err := c.complete(ctx, messages, nil)
		if err != nil {
			return ChatResponse{}, err
		}
		return answerFromMessage(message)
	}

	totalCalls := 0
	for round := 0; round < maxToolRounds; round++ {
		if totalCalls >= maxToolCalls {
			break
		}
		message, err := c.complete(ctx, messages, available)
		if err != nil {
			return ChatResponse{}, err
		}
		if len(message.ToolCalls) == 0 {
			return answerFromMessage(message)
		}
		if totalCalls+len(message.ToolCalls) > maxToolCalls {
			break
		}
		for index := range message.ToolCalls {
			call := &message.ToolCalls[index]
			if call.ID == "" {
				call.ID = fmt.Sprintf("call_%d_%d", round, index)
			}
			if call.Type == "" {
				call.Type = "function"
			}
		}
		messages = append(messages, message)
		for _, call := range message.ToolCalls {
			totalCalls++
			result, executeErr := toolbox.Execute(ctx, call.Function.Name, json.RawMessage(call.Function.Arguments))
			messages = append(messages, apiMessage{
				Role:       "tool",
				ToolCallID: call.ID,
				Content:    toolResultContent(result, executeErr),
			})
		}
	}

	messages = append(messages, apiMessage{
		Role:    "user",
		Content: "Лимит исследовательских вызовов исчерпан. Сформулируй итоговый ответ только по уже полученным данным и явно назови оставшиеся пробелы.",
	})
	message, err := c.complete(ctx, messages, nil)
	if err != nil {
		return ChatResponse{}, err
	}
	return answerFromMessage(message)
}

func answerFromMessage(message apiMessage) (ChatResponse, error) {
	answer := strings.TrimSpace(message.Content)
	if answer == "" {
		return ChatResponse{}, errors.New("ИИ-провайдер вернул пустой ответ")
	}
	if len(answer) > maxAnswerBytes {
		answer = truncateText(answer, maxAnswerBytes)
	}
	return ChatResponse{Answer: answer}, nil
}

func toolResultContent(result string, executeErr error) string {
	if executeErr != nil {
		encoded, _ := json.Marshal(map[string]any{"ok": false, "error": truncateText(executeErr.Error(), 2000)})
		return string(encoded)
	}
	var content string
	if !json.Valid([]byte(result)) {
		encoded, _ := json.Marshal(map[string]any{"ok": true, "data": result})
		content = string(encoded)
	} else {
		content = `{"ok":true,"data":` + result + `}`
	}
	if len(content) > maxToolResultBytes {
		encoded, _ := json.Marshal(map[string]any{"ok": false, "error": "результат инструмента больше лимита"})
		return string(encoded)
	}
	return content
}

func (c *Client) complete(ctx context.Context, messages []apiMessage, tools []chatTool) (apiMessage, error) {
	request := chatCompletionRequest{Model: c.model, Messages: messages, Stream: false, Tools: tools}
	if len(tools) > 0 {
		request.ToolChoice = "auto"
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return apiMessage{}, fmt.Errorf("собрать запрос к ИИ: %w", err)
	}
	if len(payload) > maxProviderRequestBytes {
		return apiMessage{}, fmt.Errorf("запрос к ИИ больше %d байт", maxProviderRequestBytes)
	}

	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return apiMessage{}, fmt.Errorf("создать запрос к ИИ: %w", err)
	}
	httpRequest.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "application/json")
	httpRequest.Header.Set("User-Agent", "kuberfix")

	response, err := c.httpClient.Do(httpRequest)
	if err != nil {
		return apiMessage{}, fmt.Errorf("запрос к ИИ-провайдеру: %w", err)
	}
	defer response.Body.Close()

	body, err := readLimited(response.Body, maxResponseBytes)
	if err != nil {
		return apiMessage{}, fmt.Errorf("ответ ИИ-провайдера: %w", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return apiMessage{}, fmt.Errorf("ИИ-провайдер вернул HTTP %d: %s", response.StatusCode, c.safeText(string(body)))
	}

	var result chatCompletionResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return apiMessage{}, fmt.Errorf("некорректный ответ ИИ-провайдера: %w", err)
	}
	if len(result.Error) > 0 && string(result.Error) != "null" {
		return apiMessage{}, fmt.Errorf("ИИ-провайдер вернул ошибку: %s", c.safeText(string(result.Error)))
	}
	if len(result.Choices) == 0 {
		return apiMessage{}, errors.New("ИИ-провайдер вернул пустой список ответов")
	}
	message := result.Choices[0].Message
	message.Role = "assistant"
	return message, nil
}

func hasUserMessage(messages []Message) bool {
	for _, message := range messages {
		if message.Role == "user" && strings.TrimSpace(message.Content) != "" {
			return true
		}
	}
	return false
}

// ValidateMessages checks the untrusted browser conversation before it reaches
// a provider and bounds both the number and size of turns.
func ValidateMessages(messages []Message) error {
	if len(messages) > maxHistoryMessages {
		return fmt.Errorf("%w: не больше %d сообщений", ErrInvalidInput, maxHistoryMessages)
	}
	total := 0
	for index, message := range messages {
		if message.Role != "user" && message.Role != "assistant" {
			return fmt.Errorf("%w: роль сообщения %d должна быть user или assistant", ErrInvalidInput, index+1)
		}
		content := strings.TrimSpace(message.Content)
		if content == "" {
			return fmt.Errorf("%w: сообщение %d пустое", ErrInvalidInput, index+1)
		}
		if len(content) > maxMessageBytes {
			return fmt.Errorf("%w: сообщение %d длиннее %d байт", ErrInvalidInput, index+1, maxMessageBytes)
		}
		total += len(content)
	}
	if total > maxHistoryBytes {
		return fmt.Errorf("%w: диалог длиннее %d байт", ErrInvalidInput, maxHistoryBytes)
	}
	return nil
}

func (c *Client) safeText(value string) string {
	if c.apiKey != "" {
		value = strings.ReplaceAll(value, c.apiKey, "[скрыто]")
	}
	value = strings.Join(strings.Fields(value), " ")
	return truncateText(value, 600)
}

func parseBaseURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("%s: некорректный URL", secretBaseURL)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("%s: нужна схема http или https", secretBaseURL)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("%s: учётные данные в URL не допускаются", secretBaseURL)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fmt.Errorf("%s: query и fragment в URL не допускаются", secretBaseURL)
	}
	if parsed.Scheme == "http" && !isLoopbackHost(parsed.Hostname()) {
		return nil, fmt.Errorf("%s: HTTP разрешён только для loopback; используйте HTTPS", secretBaseURL)
	}
	return parsed, nil
}

func endpointURL(base *url.URL) string {
	endpoint := *base
	endpoint.Path = strings.TrimRight(endpoint.Path, "/")
	endpoint.RawPath = ""
	if !strings.HasSuffix(endpoint.Path, "/chat/completions") {
		endpoint.Path += "/chat/completions"
	}
	return endpoint.String()
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func rejectRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

func providerName(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return providerNameFromURL(parsed)
}

func providerNameFromURL(parsed *url.URL) string {
	switch strings.ToLower(parsed.Hostname()) {
	case "api.openai.com":
		return "OpenAI"
	case "openrouter.ai":
		return "OpenRouter"
	case "api.deepseek.com":
		return "DeepSeek"
	case "api.groq.com":
		return "Groq"
	case "localhost", "127.0.0.1", "::1":
		return "Local"
	default:
		return parsed.Host
	}
}

func readLimited(reader io.Reader, limit int64) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("ответ больше %d байт", limit)
	}
	return body, nil
}

type apiMessage struct {
	Role       string        `json:"role"`
	Content    string        `json:"content"`
	ToolCalls  []apiToolCall `json:"tool_calls,omitempty"`
	ToolCallID string        `json:"tool_call_id,omitempty"`
}

type chatCompletionRequest struct {
	Model      string       `json:"model"`
	Messages   []apiMessage `json:"messages"`
	Stream     bool         `json:"stream"`
	Tools      []chatTool   `json:"tools,omitempty"`
	ToolChoice string       `json:"tool_choice,omitempty"`
}

type chatTool struct {
	Type     string           `json:"type"`
	Function chatToolFunction `json:"function"`
}

type chatToolFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type apiToolCall struct {
	ID       string              `json:"id"`
	Type     string              `json:"type"`
	Function apiToolCallFunction `json:"function"`
}

type apiToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type chatCompletionResponse struct {
	Choices []struct {
		Message apiMessage `json:"message"`
	} `json:"choices"`
	Error json.RawMessage `json:"error"`
}
