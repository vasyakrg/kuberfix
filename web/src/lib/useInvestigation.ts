import { useCallback, useEffect, useRef, useState } from "react";
import { chatWithAI } from "../api/client";
import type { AIChatMessage, AIStatus, Issue } from "../api/types";

interface InvestigationState {
  issue: Issue | null;
  messages: AIChatMessage[];
  pending: boolean;
  error: string | null;
}

interface InvestigationRequest {
  issue: Issue;
  history: AIChatMessage[];
}

export interface Investigation extends InvestigationState {
  open: (issue: Issue) => void;
  close: () => void;
  send: (content: string) => void;
  retry: () => void;
}

const EMPTY: InvestigationState = { issue: null, messages: [], pending: false, error: null };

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
      setState(() => ({
        issue: request.issue,
        messages: request.history,
        pending: true,
        error: null,
      }));

      chatWithAI(contextId, request.issue.id, request.history, controller.signal)
        .then((response) => {
          if (controller.signal.aborted) return;
          controllerRef.current = null;
          setState((previous) =>
            previous.issue?.id === request.issue.id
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
            previous.issue?.id === request.issue.id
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
        setState({ issue, messages: [], pending: false, error: null });
        return;
      }
      run({ issue, history: [] });
    },
    [abort, aiStatus, run],
  );

  const send = useCallback(
    (content: string) => {
      if (!state.issue || state.pending || aiStatus?.configured === false) return;
      const text = content.trim();
      if (!text) return;
      run({ issue: state.issue, history: [...state.messages, { role: "user", content: text }] });
    },
    [aiStatus, run, state.issue, state.messages, state.pending],
  );

  const retry = useCallback(() => {
    const request = lastRequestRef.current;
    if (!request || aiStatus?.configured === false) return;
    run(request);
  }, [aiStatus, run]);

  const close = useCallback(() => {
    abort();
    lastRequestRef.current = null;
    setState((previous) => (previous.issue ? EMPTY : previous));
  }, [abort]);

  useEffect(
    () => () => {
      abort();
      lastRequestRef.current = null;
    },
    [abort, contextId],
  );

  return { ...state, open, close, send, retry };
}
