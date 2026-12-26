import type { AIChatMessage, AIChatResponse, AIStatus, ContextsResponse, Snapshot } from "./types";

async function request<T>(url: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (!headers.has("Accept")) headers.set("Accept", "application/json");
  const response = await fetch(url, {
    cache: "no-store",
    ...init,
    headers,
  });
  const text = await response.text();
  let payload: unknown = null;
  if (text.length > 0) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = null;
    }
  }
  if (!response.ok) {
    const message =
      payload && typeof payload === "object" && "error" in payload && typeof payload.error === "string"
        ? payload.error
        : "HTTP " + response.status;
    throw new Error(message);
  }
  return payload as T;
}

export function fetchContexts(signal?: AbortSignal): Promise<ContextsResponse> {
  return request<ContextsResponse>("/api/contexts", { signal });
}

export function fetchSnapshot(contextId: string, signal?: AbortSignal): Promise<Snapshot> {
  const query = new URLSearchParams({ context: contextId });
  return request<Snapshot>("/api/snapshot?" + query.toString(), { signal });
}

export function fetchAIStatus(signal?: AbortSignal): Promise<AIStatus> {
  return request<AIStatus>("/api/ai", { signal });
}

export function chatWithAI(
  contextId: string,
  issueId: string | null,
  messages: AIChatMessage[],
  signal?: AbortSignal,
): Promise<AIChatResponse> {
  const body: { context: string; issueId?: string; messages: AIChatMessage[] } = {
    context: contextId,
    messages,
  };
  if (issueId) body.issueId = issueId;
  return request<AIChatResponse>("/api/ai/chat", {
    method: "POST",
    signal,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}
