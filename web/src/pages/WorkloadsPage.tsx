import { Fragment, useMemo, useState } from "react";
import { useOutletContext } from "react-router-dom";
import { ChevronDown, Search, Sparkles, X } from "lucide-react";
import { PageHead } from "../components/PageHead";
import type { Issue, Workload } from "../api/types";
import { cn } from "../lib/format";
import type { ShellContext } from "../lib/shell";

function workloadTone(status: Workload["status"]): "healthy" | "warning" | "critical" {
  if (status === "Healthy") return "healthy";
  if (status === "Progressing") return "warning";
  return "critical";
}

function podTone(status: Workload["pods"][number]["status"]): "healthy" | "warning" | "critical" | "neutral" {
  if (status === "Running" || status === "Succeeded") return "healthy";
  if (status === "Pending" || status === "ImagePullBackOff") return "warning";
  if (status === "CrashLoopBackOff" || status === "Failed") return "critical";
  return "neutral";
}

export function WorkloadsPage() {
  const { snapshot, onInvestigate } = useOutletContext<ShellContext>();
  const workloads = snapshot.workloads;
  const issues = snapshot.issues;
  const [namespace, setNamespace] = useState("Все");
  const [query, setQuery] = useState("");
  const [expandedId, setExpandedId] = useState<string | null>(null);

  const namespaces = useMemo(
    () => Array.from(new Set(workloads.map((workload) => workload.namespace))).sort(),
    [workloads],
  );
  const normalizedQuery = query.trim().toLowerCase();
  const filtered = workloads.filter((workload) => {
    const namespaceMatch = namespace === "Все" || workload.namespace === namespace;
    const queryMatch =
      normalizedQuery.length === 0 ||
      workload.name.toLowerCase().includes(normalizedQuery) ||
      workload.namespace.toLowerCase().includes(normalizedQuery) ||
      workload.image.toLowerCase().includes(normalizedQuery);
    return namespaceMatch && queryMatch;
  });

  const statusCounts = workloads.reduce(
    (accumulator, workload) => {
      accumulator[workload.status] += 1;
      return accumulator;
    },
    { Healthy: 0, Degraded: 0, Progressing: 0 } as Record<Workload["status"], number>,
  );
  const unhealthy = statusCounts.Degraded + statusCounts.Progressing;
  const issueById = new Map<string, Issue>(issues.map((issue) => [issue.id, issue]));

  const resetFilters = () => {
    setNamespace("Все");
    setQuery("");
  };

  return (
    <>
      <PageHead
        kicker="Kubernetes / Workloads"
        title="Workloads"
        description="Деплойменты, StatefulSet и Job. Раскройте имя, чтобы увидеть условия, поды и сигналы проблемы."
        aside={
          <div className="page-meta" aria-label="Сводка">
            <span>{workloads.length} workloads</span>
            <span>{namespaces.length} namespace</span>
          </div>
        }
      />

      <section className="workload-board" aria-label="Состояние workloads">
        <div className="workload-board__count">
          <span className="workload-board__eyebrow">Под наблюдением</span>
          <strong>{workloads.length}</strong>
          <span>{unhealthy === 0 ? "все в норме" : unhealthy + " требуют внимания"}</span>
        </div>
        <div className="workload-board__health">
          <div className="workload-board__health-head">
            <span>Распределение</span>
            <span>{statusCounts.Healthy} healthy · {statusCounts.Degraded} degraded · {statusCounts.Progressing} progressing</span>
          </div>
          <div className="stack-bar" role="img" aria-label="Распределение статусов workloads">
            {workloads.map((workload) => (
              <i
                key={workload.id}
                className={cn("stack-bar__seg", "stack-bar__seg--" + workloadTone(workload.status))}
                style={{ flexGrow: 1 }}
              />
            ))}
          </div>
          <div className="stack-legend">
            <span><i className="legend-dot legend-dot--green" />Healthy {statusCounts.Healthy}</span>
            <span><i className="legend-dot legend-dot--amber" />Progressing {statusCounts.Progressing}</span>
            <span><i className="legend-dot legend-dot--red" />Degraded {statusCounts.Degraded}</span>
          </div>
        </div>
      </section>

      <div className="toolbar">
        <div className="segmented" role="group" aria-label="Фильтр по namespace">
          {["Все", ...namespaces].map((item) => (
            <button
              key={item}
              className={cn("segmented__item", namespace === item && "is-active")}
              type="button"
              aria-pressed={namespace === item}
              onClick={() => setNamespace(item)}
            >
              {item}
            </button>
          ))}
        </div>
        <label className="search">
          <Search size={15} aria-hidden="true" />
          <span className="sr-only">Найти workload</span>
          <input
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Имя, namespace или образ"
            spellCheck={false}
          />
          {query ? (
            <button type="button" className="search__clear" onClick={() => setQuery("")} aria-label="Очистить поиск">
              <X size={13} aria-hidden="true" />
            </button>
          ) : null}
        </label>
      </div>

      <section className="panel panel--table" aria-label="Список workloads">
        <div className="table-scroll">
          <table className="workload-table">
            <thead>
              <tr>
                <th scope="col">Workload</th>
                <th scope="col">Готовность</th>
                <th scope="col" className="col-image">Образ</th>
                <th scope="col">CPU</th>
                <th scope="col">Память</th>
                <th scope="col" className="col-restarts">Рестарты</th>
                <th scope="col" className="col-updated">Обновлён</th>
                <th scope="col">Статус</th>
              </tr>
            </thead>
            <tbody>
              {filtered.map((workload) => {
                const expanded = expandedId === workload.id;
                const tone = workloadTone(workload.status);
                const issue = workload.issueId ? issueById.get(workload.issueId) : undefined;
                return (
                  <Fragment key={workload.id}>
                    <tr className={cn("workload-row", expanded && "is-expanded", "workload-row--" + tone)}>
                      <td>
                        <button
                          type="button"
                          className="workload-toggle"
                          aria-expanded={expanded}
                          aria-controls={"workload-detail-" + workload.id}
                          onClick={() => setExpandedId(expanded ? null : workload.id)}
                        >
                          <span className={cn("status-dot", "status-dot--" + tone)} aria-hidden="true" />
                          <span className="workload-toggle__copy">
                            <strong>{workload.name}</strong>
                            <small>{workload.namespace} · {workload.kind}</small>
                          </span>
                          <ChevronDown className="workload-toggle__chevron" size={15} aria-hidden="true" />
                        </button>
                      </td>
                      <td>
                        <div className="readiness">
                          <div className="seg-bar" aria-hidden="true">
                            {Array.from({ length: workload.desired }, (_, index) => (
                              <i key={index} className={index < workload.ready ? "is-ready" : "is-empty"} />
                            ))}
                          </div>
                          <span className="readiness__text">{workload.ready}/{workload.desired}</span>
                        </div>
                      </td>
                      <td className="col-image">
                        <code className="image-ref" title={workload.image}>{workload.image}</code>
                      </td>
                      <td>
                        <div className="metric-cell">
                          <span className="metric-cell__value">{workload.cpu}</span>
                          <div className="micro-bar" aria-hidden="true"><i style={{ width: workload.cpuPct + "%" }} /></div>
                        </div>
                      </td>
                      <td>
                        <div className="metric-cell">
                          <span className="metric-cell__value">{workload.memory}</span>
                          <div className="micro-bar micro-bar--memory" aria-hidden="true"><i style={{ width: workload.memoryPct + "%" }} /></div>
                        </div>
                      </td>
                      <td className="col-restarts">
                        <span className={cn("restart-count", workload.restarts > 0 && "restart-count--active")}>{workload.restarts}</span>
                      </td>
                      <td className="col-updated"><span className="muted-nowrap">{workload.updated}</span></td>
                      <td>
                        <div className="workload-status">
                          <span className={cn("status-badge", "status-badge--" + tone)}>{workload.status}</span>
                        </div>
                      </td>
                    </tr>
                    {expanded ? (
                      <tr className="workload-detail-row">
                        <td colSpan={8}>
                          <div className="workload-detail" id={"workload-detail-" + workload.id}>
                            <div className="workload-detail__col">
                              <div className="detail-label">Условия</div>
                              <ul className="condition-list">
                                {workload.conditions.map((condition) => (
                                  <li key={condition.type}>
                                    <div className="condition-list__head">
                                      <span>{condition.type}</span>
                                      <span className={cn("cond-state", condition.status === "True" ? "cond-state--true" : "cond-state--false")}>{condition.status}</span>
                                    </div>
                                    <div className="condition-list__reason">{condition.reason}</div>
                                    <p>{condition.message}</p>
                                  </li>
                                ))}
                              </ul>
                            </div>
                            <div className="workload-detail__col workload-detail__col--pods">
                              <div className="detail-label">Поды <span>{workload.pods.length}</span></div>
                              <ul className="pod-list">
                                {workload.pods.map((pod) => (
                                  <li key={pod.name}>
                                    <span className={cn("status-dot", "status-dot--" + podTone(pod.status))} aria-hidden="true" />
                                    <div className="pod-list__copy">
                                      <code>{pod.name}</code>
                                      <small>{pod.status} · {pod.ready} · node {pod.node}</small>
                                    </div>
                                    <span className={cn("pod-restarts", pod.restarts > 0 && "is-hot")}>{pod.restarts} ↺</span>
                                  </li>
                                ))}
                              </ul>
                            </div>
                            <div className="workload-detail__col workload-detail__col--signal">
                              <div className="detail-label">Сигнал</div>
                              {issue ? (
                                <div className="detail-signal">
                                  <span className={cn("sev-pill", "sev-pill--" + issue.severity)}>{issue.severity === "critical" ? "критично" : "внимание"}</span>
                                  <h4>{issue.title}</h4>
                                  <p>{issue.summary}</p>
                                  <button
                                    className="issue__action detail-signal__action"
                                    type="button"
                                    onClick={() => onInvestigate(issue)}
                                    aria-label={"Разобрать проблему: " + issue.title}
                                    title="ИИ-разбор: контекст проблемы уходит провайдеру"
                                  >
                                    <Sparkles size={13} aria-hidden="true" />
                                    Разобрать
                                  </button>
                                </div>
                              ) : (
                                <div className="detail-clear">
                                  <span className="empty-state__mark empty-state__mark--small">OK</span>
                                  <p>Сигналов для этого workload нет.</p>
                                </div>
                              )}
                            </div>
                          </div>
                        </td>
                      </tr>
                    ) : null}
                  </Fragment>
                );
              })}
            </tbody>
          </table>
        </div>
        {filtered.length === 0 ? (
          <div className="empty-state empty-state--table">
            <span className="empty-state__mark empty-state__mark--small">0</span>
            <h3>Ничего не нашлось</h3>
            <p>Попробуйте другой namespace или строку поиска.</p>
            <button className="button button--ghost" type="button" onClick={resetFilters}>Сбросить фильтры</button>
          </div>
        ) : null}
        <div className="panel-note panel-note--table">
          <span>Показано {filtered.length} из {workloads.length}</span>
          <span>строки обновляются по данным Kubernetes API</span>
        </div>
      </section>
    </>
  );
}
