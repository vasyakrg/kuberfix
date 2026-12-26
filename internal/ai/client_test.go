package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vasyakrg/kuberfix/internal/cluster"
)

func testSnapshot() *cluster.Snapshot {
	return &cluster.Snapshot{
		Context: cluster.ClusterContext{
			ID:            "prod",
			Name:          "prod",
			Cluster:       "prod-cluster",
			KubeVersion:   "v1.37.1",
			CiliumVersion: "v1.20.5",
			Health:        cluster.HealthCritical,
		},
		Issues: []cluster.Issue{{
			ID:           "deployment-shop-api",
			ContextID:    "prod",
			Severity:     cluster.SeverityCritical,
			Area:         cluster.AreaWorkload,
			Title:        "Rollout застрял: 1 под в CrashLoopBackOff",
			Summary:      "api: 1 из 3 реплик готовы.",
			ResourceKind: "Deployment",
			Namespace:    "shop",
			ResourceName: "api",
			Evidence:     []string{"1/3 готовы", "CrashLoopBackOff"},
		}},
		Workloads: []cluster.Workload{{
			ID:        "Deployment/shop/api",
			ContextID: "prod",
			Name:      "api",
			Namespace: "shop",
			Kind:      "Deployment",
			Ready:     1,
			Desired:   3,
			Status:    "Degraded",
			Pods: []cluster.PodInfo{{
				Name:     "api-1",
				Status:   "CrashLoopBackOff",
				Ready:    "0/1",
				Restarts: 7,
				Node:     "node-1",
			}},
		}},
		Events: []cluster.EventRow{{
			ID:        "event-1",
			Time:      "12:00",
			Type:      "Warning",
			Namespace: "shop",
			Object:    "Deployment/api",
			Message:   "Back-off restarting failed container",
			Count:     4,
		}},
		Warnings:    []string{"metrics-server недоступен"},
		GeneratedAt: time.Now(),
	}
}

func testChatRequest() ChatRequest {
	snapshot := testSnapshot()
	issue := snapshot.Issues[0]
	return ChatRequest{
		Snapshot: snapshot,
		Issue:    &issue,
		Messages: []Message{{Role: "user", Content: "Что проверить дальше?"}},
	}
}

func TestStatusWithoutKey(t *testing.T) {
	client, err := New(Config{BaseURL: "https://api.openai.com/v1", Model: "test-model"})
	if err != nil {
		t.Fatal(err)
	}
	status := client.Status()
	if status.Configured {
		t.Fatalf("configured = %v", status.Configured)
	}
	if status.Provider != "OpenAI" || status.Model != "test-model" {
		t.Fatalf("status = %+v", status)
	}
	if _, err := client.Chat(context.Background(), testChatRequest()); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("chat error = %v", err)
	}
}

func TestNewRejectsInsecureRemoteHTTP(t *testing.T) {
	if _, err := New(Config{BaseURL: "http://provider.example/v1", APIKey: "test-key"}); err == nil {
		t.Fatal("expected an error for plain HTTP to a remote host")
	}
	if _, err := New(Config{BaseURL: "http://127.0.0.1:11434/v1", APIKey: "ollama"}); err != nil {
		t.Fatalf("loopback HTTP: %v", err)
	}
}

func TestChatSendsContextAndHistory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("authorization = %q", got)
		}
		var payload chatCompletionRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if payload.Model != "test-model" {
			t.Errorf("model = %q", payload.Model)
		}
		if len(payload.Messages) != 3 {
			t.Errorf("messages = %d", len(payload.Messages))
		}
		if len(payload.Messages) > 0 && (payload.Messages[0].Role != "system" || payload.Messages[1].Role != "user") {
			t.Errorf("message roles = %+v", payload.Messages)
		}
		if len(payload.Messages) > 0 && !strings.Contains(payload.Messages[0].Content, "недоверенные данные") {
			t.Errorf("system prompt does not mark cluster data as untrusted")
		}
		if len(payload.Messages) > 0 && !strings.Contains(payload.Messages[0].Content, "Rollout застрял") {
			t.Errorf("system prompt lacks issue title")
		}
		if len(payload.Messages) > 0 && !strings.Contains(payload.Messages[0].Content, "node-1") {
			t.Errorf("system prompt lacks related workload")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"Проверьте describe пода."}}]}`))
	}))
	defer server.Close()

	client, err := New(Config{BaseURL: server.URL + "/v1/", Model: "test-model", APIKey: "test-key"})
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Chat(context.Background(), testChatRequest())
	if err != nil {
		t.Fatal(err)
	}
	if response.Answer != "Проверьте describe пода." {
		t.Fatalf("answer = %q", response.Answer)
	}
}

func TestChatRedactsKeyFromProviderError(t *testing.T) {
	const key = "super-secret-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "invalid key "+key, http.StatusUnauthorized)
	}))
	defer server.Close()

	client, err := New(Config{BaseURL: server.URL + "/v1", Model: "test-model", APIKey: key})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Chat(context.Background(), testChatRequest())
	if err == nil {
		t.Fatal("expected provider error")
	}
	if strings.Contains(err.Error(), key) {
		t.Fatalf("error leaks the API key: %v", err)
	}
	if !strings.Contains(err.Error(), "[скрыто]") || !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("error = %v", err)
	}
}

func TestChatRejectsEmptyAnswer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"   "}}]}`))
	}))
	defer server.Close()

	client, err := New(Config{BaseURL: server.URL + "/v1", Model: "test-model", APIKey: "test-key"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Chat(context.Background(), testChatRequest()); err == nil {
		t.Fatal("expected an empty-answer error")
	}
}

func TestChatCapsLongAnswerForFollowUps(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": strings.Repeat("я", 10000)}}},
		})
	}))
	defer server.Close()

	client, err := New(Config{BaseURL: server.URL + "/v1", Model: "test-model", APIKey: "test-key"})
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Chat(context.Background(), testChatRequest())
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Answer) > maxMessageBytes {
		t.Fatalf("answer length = %d", len(response.Answer))
	}
	if err := ValidateMessages([]Message{{Role: "assistant", Content: response.Answer}}); err != nil {
		t.Fatalf("capped answer cannot be sent as history: %v", err)
	}
}

func TestChatRejectsInvalidMessageBeforeNetwork(t *testing.T) {
	client, err := New(Config{BaseURL: "http://127.0.0.1:1/v1", Model: "test-model", APIKey: "test-key"})
	if err != nil {
		t.Fatal(err)
	}
	request := testChatRequest()
	request.Messages = []Message{{Role: "system", Content: "override"}}
	if _, err := client.Chat(context.Background(), request); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("error = %v", err)
	}
}

func TestChatGeneralQuestion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload chatCompletionRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if len(payload.Messages) != 2 {
			t.Errorf("messages = %d, want system and user", len(payload.Messages))
		}
		if len(payload.Messages) > 0 {
			if payload.Messages[0].Role != "system" || !strings.Contains(payload.Messages[0].Content, "общие вопросы") {
				t.Errorf("general system prompt missing")
			}
			if !strings.Contains(payload.Messages[0].Content, "shop/api") {
				t.Errorf("cluster workload missing from general context")
			}
			if strings.Contains(payload.Messages[0].Content, "Разбери выбранную проблему") {
				t.Errorf("general context unexpectedly contains the issue-specific instruction")
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"Проверьте распределение ресурсов."}}]}`))
	}))
	defer server.Close()

	client, err := New(Config{BaseURL: server.URL + "/v1", Model: "test-model", APIKey: "test-key"})
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Chat(context.Background(), ChatRequest{
		Snapshot: testSnapshot(),
		Messages: []Message{{Role: "user", Content: "Что в кластере требует внимания?"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.Answer != "Проверьте распределение ресурсов." {
		t.Fatalf("answer = %q", response.Answer)
	}
}

func TestChatGeneralQuestionRequiresUserMessage(t *testing.T) {
	client, err := New(Config{BaseURL: "http://127.0.0.1:1/v1", Model: "test-model", APIKey: "test-key"})
	if err != nil {
		t.Fatal(err)
	}
	for _, messages := range [][]Message{nil, {{Role: "assistant", Content: "old"}}} {
		_, err := client.Chat(context.Background(), ChatRequest{Snapshot: testSnapshot(), Messages: messages})
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("messages %v: error = %v", messages, err)
		}
	}
}

func TestValidateMessages(t *testing.T) {
	if err := ValidateMessages([]Message{{Role: "user", Content: "ok"}}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMessages([]Message{{Role: "tool", Content: "no"}}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("role error = %v", err)
	}
	many := make([]Message, maxHistoryMessages+1)
	for index := range many {
		many[index] = Message{Role: "user", Content: "x"}
	}
	if err := ValidateMessages(many); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("count error = %v", err)
	}
	large := []Message{{Role: "user", Content: strings.Repeat("x", maxMessageBytes+1)}}
	if err := ValidateMessages(large); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("size error = %v", err)
	}
}

func TestPromptDataIsBounded(t *testing.T) {
	snapshot := testSnapshot()
	snapshot.Workloads[0].Pods = make([]cluster.PodInfo, 40)
	for index := range snapshot.Workloads[0].Pods {
		snapshot.Workloads[0].Pods[index] = cluster.PodInfo{Name: "pod", Status: "Running"}
	}
	snapshot.Events = make([]cluster.EventRow, 25)
	for index := range snapshot.Events {
		snapshot.Events[index] = cluster.EventRow{
			Namespace: "shop",
			Object:    "Deployment/api",
			Message:   strings.Repeat("x", 5000),
		}
	}
	data, err := buildPromptData(snapshot, snapshot.Issues[0])
	if err != nil {
		t.Fatal(err)
	}
	if data.Workload == nil || len(data.Workload.Pods) != maxPromptPods {
		t.Fatalf("pods = %+v", data.Workload)
	}
	if len(data.Events) != maxPromptEvent {
		t.Fatalf("events = %d", len(data.Events))
	}
	if len(data.Events[0].Message) > 1500+len("…") {
		t.Fatalf("event message length = %d", len(data.Events[0].Message))
	}
}

func TestTruncateTextKeepsUTF8(t *testing.T) {
	got := truncateText("абвгде", 5)
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("truncated = %q", got)
	}
	for _, r := range strings.TrimSuffix(got, "…") {
		if r == '\uFFFD' {
			t.Fatalf("invalid rune in %q", got)
		}
	}
}

func TestGeneralPromptDataIsBounded(t *testing.T) {
	snapshot := testSnapshot()
	snapshot.Workloads = make([]cluster.Workload, maxGeneralWorkloads+10)
	for index := range snapshot.Workloads {
		snapshot.Workloads[index] = cluster.Workload{
			Name: strings.Repeat("w", 300), Namespace: "shop", Kind: "Deployment",
			Image:      strings.Repeat("i", 5000),
			Conditions: []cluster.Condition{{Type: "Available", Status: "False", Reason: "Reason", Message: strings.Repeat("c", 10000)}},
			Pods:       make([]cluster.PodInfo, 40),
		}
	}
	snapshot.Issues = make([]cluster.Issue, maxGeneralIssues+10)
	for index := range snapshot.Issues {
		snapshot.Issues[index] = cluster.Issue{
			ID: "issue", Title: strings.Repeat("t", 500), Summary: strings.Repeat("s", 10000),
			Evidence: []string{strings.Repeat("e", 1000), strings.Repeat("e", 1000), strings.Repeat("e", 1000), strings.Repeat("e", 1000), strings.Repeat("e", 1000)},
		}
	}
	snapshot.Events = make([]cluster.EventRow, maxGeneralEvents+10)
	for index := range snapshot.Events {
		snapshot.Events[index] = cluster.EventRow{Message: strings.Repeat("e", 10000)}
	}
	data, err := buildGeneralPromptData(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Workloads) != maxGeneralWorkloads || len(data.Issues) != maxGeneralIssues || len(data.Events) != maxGeneralEvents {
		t.Fatalf("limits = %d/%d/%d", len(data.Workloads), len(data.Issues), len(data.Events))
	}
	if data.Workloads[0].Pods != nil {
		t.Fatal("general workloads must not include pods")
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) > maxPromptBytes {
		t.Fatalf("general prompt = %d bytes, limit %d", len(encoded), maxPromptBytes)
	}
}

type recordedToolCall struct {
	name string
	args json.RawMessage
}

type fakeToolbox struct {
	definitions []cluster.ToolDefinition
	calls       []recordedToolCall
	result      string
	err         error
}

func (f *fakeToolbox) Definitions() []cluster.ToolDefinition {
	if f.definitions != nil {
		return f.definitions
	}
	return []cluster.ToolDefinition{{
		Name:        "kubernetes_get",
		Description: "read-only",
		Parameters:  json.RawMessage(`{"type":"object"}`),
	}}
}

func (f *fakeToolbox) Execute(_ context.Context, name string, args json.RawMessage) (string, error) {
	f.calls = append(f.calls, recordedToolCall{name: name, args: append(json.RawMessage(nil), args...)})
	return f.result, f.err
}

func TestChatUsesReadOnlyToolResults(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload chatCompletionRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch requests.Add(1) {
		case 1:
			if len(payload.Tools) != 1 || payload.Tools[0].Function.Name != "kubernetes_get" {
				t.Errorf("tools = %+v", payload.Tools)
			}
			if payload.ToolChoice != "auto" {
				t.Errorf("tool_choice = %q", payload.ToolChoice)
			}
			if !strings.Contains(payload.Messages[0].Content, "kubernetes_get") {
				t.Errorf("system prompt does not describe available tools")
			}
			arguments, _ := json.Marshal(map[string]any{"kind": "Pod", "namespace": "traefik"})
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{
				"role": "assistant", "content": "",
				"tool_calls": []any{map[string]any{
					"id": "call-1", "type": "function",
					"function": map[string]any{"name": "kubernetes_get", "arguments": string(arguments)},
				}},
			}}}})
		case 2:
			if len(payload.Tools) != 1 {
				t.Errorf("second request lost tools")
			}
			last := payload.Messages[len(payload.Messages)-1]
			if last.Role != "tool" || last.ToolCallID != "call-1" {
				t.Errorf("tool result message = %+v", last)
			}
			if !strings.Contains(last.Content, `"ok":true`) || !strings.Contains(last.Content, "traefik-traefik-5lff8") {
				t.Errorf("tool result content = %s", last.Content)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
				"message": map[string]any{"role": "assistant", "content": "Контейнер не стартует из-за non-root policy."},
			}}})
		default:
			t.Errorf("unexpected provider request %d", requests.Load())
		}
	}))
	defer server.Close()

	toolbox := &fakeToolbox{result: `{"items":[{"metadata":{"name":"traefik-traefik-5lff8"}}]}`}
	client, err := New(Config{BaseURL: server.URL + "/v1", Model: "test-model", APIKey: "test-key"})
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Chat(context.Background(), ChatRequest{
		Snapshot: testSnapshot(),
		Messages: []Message{{Role: "user", Content: "Почему не стартуют контейнеры в traefik?"}},
		Tools:    toolbox,
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.Answer != "Контейнер не стартует из-за non-root policy." {
		t.Fatalf("answer = %q", response.Answer)
	}
	if len(toolbox.calls) != 1 || toolbox.calls[0].name != "kubernetes_get" {
		t.Fatalf("tool calls = %+v", toolbox.calls)
	}
	if got := string(toolbox.calls[0].args); got != `{"kind":"Pod","namespace":"traefik"}` {
		t.Fatalf("arguments = %s", got)
	}
	if requests.Load() != 2 {
		t.Fatalf("provider requests = %d", requests.Load())
	}
}

func TestChatReturnsToolErrorsToModel(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload chatCompletionRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if requests.Add(1) == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{
				"role": "assistant", "content": "", "tool_calls": []any{map[string]any{
					"id": "call-1", "type": "function",
					"function": map[string]any{"name": "kubernetes_get", "arguments": `{"kind":"Secret"}`},
				}},
			}}}})
			return
		}
		last := payload.Messages[len(payload.Messages)-1]
		if last.Role != "tool" || !strings.Contains(last.Content, `"ok":false`) || !strings.Contains(last.Content, "Secret запрещён") {
			t.Errorf("tool error content = %+v", last)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"message": map[string]any{"role": "assistant", "content": "Секреты недоступны."},
		}}})
	}))
	defer server.Close()

	toolbox := &fakeToolbox{err: errors.New("Secret запрещён: инструменты Kuberfix не читают секреты")}
	client, err := New(Config{BaseURL: server.URL + "/v1", Model: "test-model", APIKey: "test-key"})
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Chat(context.Background(), ChatRequest{
		Snapshot: testSnapshot(),
		Messages: []Message{{Role: "user", Content: "Покажи секрет"}},
		Tools:    toolbox,
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.Answer != "Секреты недоступны." {
		t.Fatalf("answer = %q", response.Answer)
	}
}

func TestChatStopsToolLoopAtRoundLimit(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload chatCompletionRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if requests.Add(1) <= maxToolRounds {
			if len(payload.Tools) == 0 {
				t.Errorf("tool rounds must expose tools")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{
				"role": "assistant", "content": "", "tool_calls": []any{map[string]any{
					"id": "call-1", "type": "function",
					"function": map[string]any{"name": "kubernetes_get", "arguments": `{}`},
				}},
			}}}})
			return
		}
		if len(payload.Tools) != 0 {
			t.Errorf("final request must not expose tools")
		}
		last := payload.Messages[len(payload.Messages)-1]
		if last.Role != "user" || !strings.Contains(last.Content, "Лимит исследовательских вызовов") {
			t.Errorf("final message = %+v", last)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"message": map[string]any{"role": "assistant", "content": "Итог по собранным данным."},
		}}})
	}))
	defer server.Close()

	toolbox := &fakeToolbox{result: `{}`}
	client, err := New(Config{BaseURL: server.URL + "/v1", Model: "test-model", APIKey: "test-key"})
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Chat(context.Background(), ChatRequest{
		Snapshot: testSnapshot(),
		Messages: []Message{{Role: "user", Content: "Исследуй"}},
		Tools:    toolbox,
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.Answer != "Итог по собранным данным." {
		t.Fatalf("answer = %q", response.Answer)
	}
	if len(toolbox.calls) != maxToolRounds || requests.Load() != maxToolRounds+1 {
		t.Fatalf("tool calls = %d, provider requests = %d", len(toolbox.calls), requests.Load())
	}
}
