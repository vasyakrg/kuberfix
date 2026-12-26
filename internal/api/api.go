package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/vasyakrg/kuberfix/internal/ai"
	"github.com/vasyakrg/kuberfix/internal/cluster"
)

type SnapshotService interface {
	Contexts() (cluster.ContextsResponse, error)
	Snapshot(ctx context.Context, contextName string) (*cluster.Snapshot, error)
	Research(contextName string) (cluster.Toolbox, error)
}

type AIService interface {
	Status() ai.Status
	Chat(ctx context.Context, request ai.ChatRequest) (ai.ChatResponse, error)
}

type handler struct {
	service   SnapshotService
	assistant AIService
}

func New(service SnapshotService, assistant AIService) http.Handler {
	h := &handler{service: service, assistant: assistant}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/contexts", h.contexts)
	mux.HandleFunc("GET /api/snapshot", h.snapshot)
	mux.HandleFunc("GET /api/ai", h.aiStatus)
	mux.HandleFunc("POST /api/ai/chat", h.aiChat)
	return mux
}

func (h *handler) contexts(w http.ResponseWriter, r *http.Request) {
	response, err := h.service.Contexts()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *handler) snapshot(w http.ResponseWriter, r *http.Request) {
	contextName := r.URL.Query().Get("context")
	if contextName == "" {
		writeError(w, http.StatusBadRequest, errors.New("параметр context обязателен"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	snapshot, err := h.service.Snapshot(ctx, contextName)
	if err != nil {
		if errors.Is(err, cluster.ErrContextNotFound) {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (h *handler) aiStatus(w http.ResponseWriter, _ *http.Request) {
	if h.assistant == nil {
		writeJSON(w, http.StatusOK, ai.Status{})
		return
	}
	writeJSON(w, http.StatusOK, h.assistant.Status())
}

type aiChatRequest struct {
	Context  string       `json:"context"`
	IssueID  string       `json:"issueId"`
	Messages []ai.Message `json:"messages"`
}

func (h *handler) aiChat(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, errors.New("нужен Content-Type: application/json"))
		return
	}
	var request aiChatRequest
	if err := decodeJSONBody(w, r, &request); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeError(w, http.StatusRequestEntityTooLarge, errors.New("тело запроса слишком большое"))
			return
		}
		writeError(w, http.StatusBadRequest, errors.New("некорректный JSON"))
		return
	}
	request.Context = strings.TrimSpace(request.Context)
	request.IssueID = strings.TrimSpace(request.IssueID)
	if request.Context == "" {
		writeError(w, http.StatusBadRequest, errors.New("параметр context обязателен"))
		return
	}
	if err := ai.ValidateMessages(request.Messages); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if h.assistant == nil {
		writeError(w, http.StatusServiceUnavailable, ai.ErrNotConfigured)
		return
	}
	status := h.assistant.Status()
	if !status.Configured {
		message := ai.ErrNotConfigured.Error()
		if status.Detail != "" {
			message += ": " + status.Detail
		}
		writeError(w, http.StatusServiceUnavailable, errors.New(message))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
	defer cancel()
	snapshot, err := h.service.Snapshot(ctx, request.Context)
	if err != nil {
		if errors.Is(err, cluster.ErrContextNotFound) {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeError(w, http.StatusBadGateway, err)
		return
	}
	var issue *cluster.Issue
	if request.IssueID != "" {
		found, ok := findIssue(snapshot, request.IssueID)
		if !ok {
			writeError(w, http.StatusNotFound, errors.New("проблема не найдена в текущем снимке"))
			return
		}
		issue = &found
	}
	toolbox, err := h.service.Research(request.Context)
	if err != nil {
		if errors.Is(err, cluster.ErrContextNotFound) {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeError(w, http.StatusBadGateway, err)
		return
	}

	answer, err := h.assistant.Chat(ctx, ai.ChatRequest{
		Snapshot: snapshot,
		Issue:    issue,
		Messages: request.Messages,
		Tools:    toolbox,
	})
	if err != nil {
		switch {
		case errors.Is(err, ai.ErrNotConfigured):
			writeError(w, http.StatusServiceUnavailable, err)
		case errors.Is(err, ai.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, err)
		case errors.Is(err, context.DeadlineExceeded):
			writeError(w, http.StatusGatewayTimeout, err)
		default:
			writeError(w, http.StatusBadGateway, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

func findIssue(snapshot *cluster.Snapshot, issueID string) (cluster.Issue, bool) {
	if snapshot == nil {
		return cluster.Issue{}, false
	}
	for _, issue := range snapshot.Issues {
		if issue.ID == issueID {
			return issue, true
		}
	}
	return cluster.Issue{}, false
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("в теле запроса несколько JSON-значений")
		}
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
