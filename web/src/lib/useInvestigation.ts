import { useCallback, useEffect, useRef, useState } from "react";
import { chatWithAI } from "../api/client";
import type { AIChatMessage, AIStatus, Issue } from "../api/types";

interface InvestigationState {
  isOpen: boolean;
  issue: Issue | null;
  messages: AIChatMessage[];
  pending: boolean;
  error: string | null;
}

interface InvestigationRequest {
  issue: Issue | null;
  history: AIChatMessage[];
}

export interface Investigation extends InvestigationState {
  open: (issue: Issue) => void;
  openGeneral: () => void;
  close: () => void;
  send: (content: string) => void;
  retry: () => void;
}

const EMPTY: InvestigationState = { isOpen: false, issue: null, messages: [], pending: false, error: null };

function scopeKey(issue: Issue | null): string {
  return issue ? issue.id : "__cluster__";
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : "Неизвестная ошибка";
}

export function useInvestigation(contextId: string, aiStatus: AIStatus | null): Investigation {
  const [state, setState] = useState<InvestigationState>(EMPTY);
  const controllerRef = useRef<AbortController | null>(null);
  const lastRequestRef = useRef<InvestigationRequest | null>(null);

  const abort = useCallback(() => {
    controllerRef.current?.abort();
    controllerRef.current = null;
  }, []);

  const run = useCallback(
    (request: InvestigationRequest) => {
      abort();
      const controller = new AbortController();
      controllerRef.current = controller;
      lastRequestRef.current = request;
      const key = scopeKey(request.issue);
      setState(() => ({
        isOpen: true,
        issue: request.issue,
        messages: request.history,
        pending: true,
        error: null,
      }));

      chatWithAI(contextId, request.issue?.id ?? null, request.history, controller.signal)
        .then((response) => {
          if (controller.signal.aborted) return;
          controllerRef.current = null;
          setState((previous) =>
            previous.isOpen && scopeKey(previous.issue) === key
              ? {
                  ...previous,
                  messages: [...request.history, { role: "assistant", content: response.answer }],
                  pending: false,
                  error: null,
                }
              : previous,
          );
        })
        .catch((error: unknown) => {
          if (controller.signal.aborted) return;
          controllerRef.current = null;
          setState((previous) =>
            previous.isOpen && scopeKey(previous.issue) === key
              ? { ...previous, pending: false, error: errorMessage(error) }
              : previous,
          );
        });
    },
    [abort, contextId],
  );

  const open = useCallback(
    (issue: Issue) => {
      abort();
      lastRequestRef.current = null;
      if (aiStatus?.configured === false) {
        setState({ isOpen: true, issue, messages: [], pending: false, error: null });
        return;
      }
      run({ issue, history: [] });
    },
    [abort, aiStatus, run],
  );

  const openGeneral = useCallback(() => {
    abort();
    lastRequestRef.current = null;
    setState({ isOpen: true, issue: null, messages: [], pending: false, error: null });
  }, [abort]);

  const send = useCallback(
    (content: string) => {
      if (!state.isOpen || state.pending || aiStatus?.configured === false) return;
      const text = content.trim();
      if (!text) return;
      run({ issue: state.issue, history: [...state.messages, { role: "user", content: text }] });
    },
    [aiStatus, run, state.isOpen, state.issue, state.messages, state.pending],
  );

  const retry = useCallback(() => {
    const request = lastRequestRef.current;
    if (!request || aiStatus?.configured === false) return;
    run(request);
  }, [aiStatus, run]);

  const close = useCallback(() => {
    abort();
    lastRequestRef.current = null;
    setState(EMPTY);
  }, [abort]);

  useEffect(
    () => () => {
      abort();
      lastRequestRef.current = null;
    },
    [abort, contextId],
  );

  return { ...state, open, openGeneral, close, send, retry };
}
