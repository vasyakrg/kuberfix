import { useCallback, useEffect, useState } from "react";
import { BrowserRouter, Navigate, Route, Routes, useParams } from "react-router-dom";
import { fetchContexts, fetchSnapshot } from "./api/client";
import type { ContextSummary, Snapshot } from "./api/types";
import { AppShell } from "./components/AppShell";
import { OverviewPage } from "./pages/OverviewPage";
import { WorkloadsPage } from "./pages/WorkloadsPage";
import { TrafficPage } from "./pages/TrafficPage";
import { ProblemsPage } from "./pages/ProblemsPage";

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : "Неизвестная ошибка";
}

function BootScreen({ label, error, onRetry }: { label?: string; error?: string | null; onRetry?: () => void }) {
  return (
    <div className="boot-screen" role="status">
      <div className="boot-screen__card">
        <span className="boot-screen__mark">{error ? "!" : "K"}</span>
        <h1>{error ? "Нет данных кластера" : "Загрузка"}</h1>
        <p>{error ?? label ?? "Читаю Kubernetes API..."}</p>
        {error && onRetry ? (
          <button className="button button--ghost" type="button" onClick={onRetry}>
            Повторить
          </button>
        ) : null}
      </div>
    </div>
  );
}

function RootRedirect() {
  const [contexts, setContexts] = useState<ContextSummary[] | null>(null);
  const [current, setCurrent] = useState("");
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    fetchContexts(controller.signal)
      .then((response) => {
        setContexts(response.contexts);
        setCurrent(response.current);
      })
      .catch((reason) => {
        if (!controller.signal.aborted) setError(errorMessage(reason));
      });
    return () => controller.abort();
  }, []);

  if (error) return <BootScreen error={error} onRetry={() => window.location.reload()} />;
  if (!contexts) return <BootScreen />;
  if (contexts.length === 0) return <BootScreen error="В kubeconfig нет контекстов." />;
  const target = contexts.find((item) => item.id === current) ?? contexts[0];
  return <Navigate to={"/c/" + encodeURIComponent(target.id) + "/overview"} replace />;
}

function ContextGate() {
  const { contextId = "" } = useParams<{ contextId: string }>();
  const [contexts, setContexts] = useState<ContextSummary[] | null>(null);
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError(null);
    setSnapshot(null);
    Promise.all([fetchContexts(controller.signal), fetchSnapshot(contextId, controller.signal)])
      .then(([contextResponse, snapshotResponse]) => {
        setContexts(contextResponse.contexts);
        setSnapshot(snapshotResponse);
      })
      .catch((reason) => {
        if (!controller.signal.aborted) setError(errorMessage(reason));
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [contextId]);

  const refresh = useCallback(async () => {
    try {
      const response = await fetchSnapshot(contextId);
      setSnapshot(response);
      setError(null);
    } catch (reason) {
      setError(errorMessage(reason));
    }
  }, [contextId]);

  if (error && !snapshot) return <BootScreen error={error} onRetry={() => window.location.reload()} />;
  if (loading || !snapshot || !contexts) return <BootScreen />;
  return <AppShell context={snapshot.context} contexts={contexts} snapshot={snapshot} onRefresh={refresh} />;
}

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<RootRedirect />} />
        <Route path="/c/:contextId" element={<ContextGate />}>
          <Route index element={<Navigate to="overview" replace />} />
          <Route path="overview" element={<OverviewPage />} />
          <Route path="workloads" element={<WorkloadsPage />} />
          <Route path="traffic" element={<TrafficPage />} />
          <Route path="problems" element={<ProblemsPage />} />
        </Route>
        <Route path="*" element={<RootRedirect />} />
      </Routes>
    </BrowserRouter>
  );
}
