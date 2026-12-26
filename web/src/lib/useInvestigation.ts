import { useCallback, useEffect, useRef, useState } from "react";
import { chatWithAI } from "../api/client";
import type { AIChatMessage, AIStatus, Issue } from "../api/types";

interface InvestigationState {
  isOpen: boolean;
  activeKey: string | null;
  issue: Issue | null;
  conversations: Record<string, Conversation>;
}

interface Conversation {
  messages: AIChatMessage[];
  pending: boolean;
  error: string | null;
}

export interface Investigation {
  isOpen: boolean;
  issue: Issue | null;
  messages: AIChatMessage[];
  pending: boolean;
  error: string | null;
  open: (issue: Issue) => void;
  openGeneral: () => void;
  close: () => void;
  send: (content: string) => void;
  retry: () => void;
}

const STORAGE_KEY = "kuberfix.ai-conversations";

const EMPTY: InvestigationState = { isOpen: false, activeKey: null, issue: null, conversations: {} };

function scopeKey(issue: Issue | null): string {
  return issue ? issue.id : "__cluster__";
}

function conversationKey(contextId: string, issue: Issue | null): string {
  return encodeURIComponent(contextId) + ":" + encodeURIComponent(scopeKey(issue));
}

function isMessage(value: unknown): value is AIChatMessage {
  if (!value || typeof value !== "object") return false;
  const message = value as Record<string, unknown>;
  return (message.role === "user" || message.role === "assistant") && typeof message.content === "string";
}

function readConversations(): Record<string, Conversation> {
  try {
    const raw = window.sessionStorage.getItem(STORAGE_KEY);
    if (!raw) return {};
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
    const conversations: Record<string, Conversation> = {};
    for (const [key, value] of Object.entries(parsed)) {
      if (!value || typeof value !== "object") continue;
      const stored = (value as { messages?: unknown }).messages;
      if (!Array.isArray(stored)) continue;
      const messages = stored.filter(isMessage);
      if (messages.length > 0) conversations[key] = { messages, pending: false, error: null };
    }
    return conversations;
  } catch {
    return {};
  }
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : "Неизвестная ошибка";
}

export function useInvestigation(contextId: string, aiStatus: AIStatus | null): Investigation {
  const [state, setState] = useState<InvestigationState>(() => ({ ...EMPTY, conversations: readConversations() }));
  const controllersRef = useRef(new Map<string, AbortController>());

  const abortScope = useCallback((key: string) => {
    controllersRef.current.get(key)?.abort();
    controllersRef.current.delete(key);
  }, []);

  const abortAll = useCallback(() => {
    controllersRef.current.forEach((controller) => controller.abort());
    controllersRef.current.clear();
  }, []);

  useEffect(() => {
    const stored: Record<string, { messages: AIChatMessage[] }> = {};
    for (const [key, conversation] of Object.entries(state.conversations)) {
      if (conversation.messages.length > 0) stored[key] = { messages: conversation.messages };
    }
    try {
      window.sessionStorage.setItem(STORAGE_KEY, JSON.stringify(stored));
    } catch {
      // sessionStorage can be full or unavailable; the in-memory history still works.
    }
  }, [state.conversations]);

  const run = useCallback(
    (requestContextId: string, key: string, issue: Issue | null, history: AIChatMessage[]) => {
      abortScope(key);
      const controller = new AbortController();
      controllersRef.current.set(key, controller);
      setState((previous) => ({
        ...previous,
        isOpen: true,
        activeKey: key,
        issue,
        conversations: {
          ...previous.conversations,
          [key]: { messages: history, pending: true, error: null },
        },
      }));

      chatWithAI(requestContextId, issue?.id ?? null, history, controller.signal)
        .then((response) => {
          if (controller.signal.aborted) return;
          if (controllersRef.current.get(key) === controller) controllersRef.current.delete(key);
          setState((previous) => {
            const conversation = previous.conversations[key];
            if (!conversation?.pending) return previous;
            return {
              ...previous,
              conversations: {
                ...previous.conversations,
                [key]: {
                  messages: [...history, { role: "assistant", content: response.answer }],
                  pending: false,
                  error: null,
                },
              },
            };
          });
        })
        .catch((error: unknown) => {
          if (controller.signal.aborted) return;
          if (controllersRef.current.get(key) === controller) controllersRef.current.delete(key);
          setState((previous) => {
            const conversation = previous.conversations[key];
            if (!conversation?.pending) return previous;
            return {
              ...previous,
              conversations: {
                ...previous.conversations,
                [key]: { messages: history, pending: false, error: errorMessage(error) },
              },
            };
          });
        });
    },
    [abortScope],
  );

  const open = useCallback(
    (issue: Issue) => {
      const key = conversationKey(contextId, issue);
      if (state.conversations[key] || aiStatus?.configured === false) {
        setState((previous) => ({
          ...previous,
          isOpen: true,
          activeKey: key,
          issue,
          conversations: previous.conversations[key]
            ? previous.conversations
            : { ...previous.conversations, [key]: { messages: [], pending: false, error: null } },
        }));
        return;
      }
      run(contextId, key, issue, []);
    },
    [aiStatus, contextId, run, state.conversations],
  );

  const openGeneral = useCallback(() => {
    const key = conversationKey(contextId, null);
    setState((previous) => ({
      ...previous,
      isOpen: true,
      activeKey: key,
      issue: null,
      conversations: previous.conversations[key]
        ? previous.conversations
        : { ...previous.conversations, [key]: { messages: [], pending: false, error: null } },
    }));
  }, [contextId]);

  const send = useCallback(
    (content: string) => {
      if (!state.isOpen || !state.activeKey) return;
      const conversation = state.conversations[state.activeKey];
      if (conversation?.pending || aiStatus?.configured === false) return;
      const text = content.trim();
      if (!text) return;
      run(contextId, state.activeKey, state.issue, [
        ...(conversation?.messages ?? []),
        { role: "user", content: text },
      ]);
    },
    [aiStatus, contextId, run, state.activeKey, state.conversations, state.isOpen, state.issue],
  );

  const retry = useCallback(() => {
    if (!state.activeKey || aiStatus?.configured === false) return;
    const conversation = state.conversations[state.activeKey];
    if (!conversation?.error) return;
    run(contextId, state.activeKey, state.issue, conversation.messages);
  }, [aiStatus, contextId, run, state.activeKey, state.conversations, state.issue]);

  const close = useCallback(() => {
    setState((previous) => (previous.isOpen ? { ...previous, isOpen: false } : previous));
  }, []);

  useEffect(() => () => abortAll(), [abortAll]);

  const active = state.activeKey ? state.conversations[state.activeKey] : undefined;
  return {
    isOpen: state.isOpen,
    issue: state.issue,
    messages: active?.messages ?? [],
    pending: active?.pending ?? false,
    error: active?.error ?? null,
    open,
    openGeneral,
    close,
    send,
    retry,
  };
}
