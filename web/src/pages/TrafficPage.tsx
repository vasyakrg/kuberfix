import { useMemo, useState } from "react";
import { useOutletContext } from "react-router-dom";
import { ArrowRight, Search, X } from "lucide-react";
import { PageHead } from "../components/PageHead";
import { PanelHeader } from "../components/PanelHeader";
import type { Flow, Verdict } from "../api/types";
import { cn, formatBytes, formatClock } from "../lib/format";
import type { ShellContext } from "../lib/shell";

const ALL_NAMESPACES = "Все";

export function TrafficPage() {
  const { context, snapshot } = useOutletContext<ShellContext>();
  const [namespace, setNamespace] = useState(ALL_NAMESPACES);
  const [verdict, setVerdict] = useState<"ALL" | Verdict>("ALL");
  const [query, setQuery] = useState("");
  const flows = snapshot.flows;

  const namespaces = useMemo(() => {
    const items = new Set<string>();
    flows.forEach((flow) => {
      items.add(flow.sourceNs);
      items.add(flow.destinationNs);
    });
    return [ALL_NAMESPACES, ...Array.from(items).sort()];
  }, [flows]);

  const normalizedQuery = query.trim().toLowerCase();
  const filtered = useMemo(
    () =>
      flows.filter((flow) => {
        const namespaceMatch =
          namespace === ALL_NAMESPACES || flow.sourceNs === namespace || flow.destinationNs === namespace;
        const verdictMatch = verdict === "ALL" || flow.verdict === verdict;
        const queryMatch =
          normalizedQuery.length === 0 ||
          flow.sourcePod.toLowerCase().includes(normalizedQuery) ||
          flow.destinationPod.toLowerCase().includes(normalizedQuery) ||
          flow.destinationNs.toLowerCase().includes(normalizedQuery) ||
          flow.l7.toLowerCase().includes(normalizedQuery);
        return namespaceMatch && verdictMatch && queryMatch;
      }),
    [flows, namespace, verdict, normalizedQuery],
  );

  const resetFilters = () => {
    setNamespace(ALL_NAMESPACES);
    setVerdict("ALL");
    setQuery("");
  };

  return (
    <>
      <PageHead
        kicker={"Cilium / Hubble Relay / " + context.name}
        title="Трафик приложений"
        description="Потоки между сервисами из Hubble. Данные не сохраняются приложением."
        aside={
          <div className="traffic-head-status">
            <span className="page-meta page-meta--plain">Cilium {context.ciliumVersion}</span>
          </div>
        }
      />

      {!snapshot.trafficAvailable ? (
        <section className="panel panel--empty-problems" aria-label="Hubble недоступен">
          <div className="empty-state">
            <span className="empty-state__mark">NET</span>
            <h3>Hubble не подключён</h3>
            <p>
              {snapshot.warnings.length > 0
                ? snapshot.warnings[0]
                : "Бинарь не получает потоки Cilium. Нули и сгенерированные строки не показываем."}
            </p>
          </div>
        </section>
      ) : (
        <>
          <div className="traffic-toolbar">
            <div className="traffic-toolbar__left">
              <label className="search traffic-search">
                <Search size={15} aria-hidden="true" />
                <span className="sr-only">Найти поток</span>
                <input
                  value={query}
                  onChange={(event) => setQuery(event.target.value)}
                  placeholder="Сервис, namespace, L7"
                  spellCheck={false}
                />
                {query ? (
                  <button type="button" className="search__clear" onClick={() => setQuery("")} aria-label="Очистить поиск">
                    <X size={13} aria-hidden="true" />
                  </button>
                ) : null}
              </label>
              <label className="select-wrap">
                <span className="select-wrap__label">Namespace</span>
                <select value={namespace} onChange={(event) => setNamespace(event.target.value)}>
                  {namespaces.map((item) => (
                    <option key={item} value={item}>{item}</option>
                  ))}
                </select>
              </label>
              <div className="segmented segmented--verdict" role="group" aria-label="Фильтр по вердикту Cilium">
                {(["ALL", "ALLOWED", "DROPPED"] as const).map((item) => (
                  <button
                    key={item}
                    type="button"
                    className={cn("segmented__item", verdict === item && "is-active", item === "DROPPED" && verdict === item && "is-danger")}
                    aria-pressed={verdict === item}
                    onClick={() => setVerdict(item)}
                  >
                    {item === "ALL" ? "Все" : item}
                  </button>
                ))}
              </div>
            </div>
          </div>

          <section className="panel panel--flows" aria-label="Потоки">
            <PanelHeader
              title="Потоки"
              aside={
                <span className="flow-buffer">
                  <span className="flow-buffer__count">{filtered.length}</span>
                  <span>в буфере</span>
                </span>
              }
            />
            <div className="table-scroll">
              <table className="flow-table">
                <thead>
                  <tr>
                    <th scope="col">Время</th>
                    <th scope="col">Вердикт</th>
                    <th scope="col">Отправитель</th>
                    <th scope="col" className="flow-arrow-col"><span className="sr-only">Направление</span></th>
                    <th scope="col">Получатель</th>
                    <th scope="col">L7</th>
                    <th scope="col">Объём</th>
                    <th scope="col">Задержка</th>
                  </tr>
                </thead>
                <tbody>
                  {filtered.map((flow: Flow) => (
                    <tr className={cn("flow-row", flow.verdict === "DROPPED" && "flow-row--dropped")} key={flow.id}>
                      <td><time className="flow-time">{formatClock(flow.time)}</time></td>
                      <td>
                        <span className={cn("verdict", flow.verdict === "DROPPED" ? "verdict--dropped" : "verdict--allowed")}>
                          <i aria-hidden="true" />
                          {flow.verdict}
                        </span>
                      </td>
                      <td>
                        <div className="flow-endpoint">
                          <code>{flow.sourcePod}</code>
                          <small>{flow.sourceNs}</small>
                        </div>
                      </td>
                      <td className="flow-arrow-col"><ArrowRight size={14} aria-hidden="true" /></td>
                      <td>
                        <div className="flow-endpoint flow-endpoint--dest">
                          <code>{flow.destinationPod}<span>:{flow.port}</span></code>
                          <small className={cn(flow.verdict === "DROPPED" && "flow-endpoint__reason")}>
                            {flow.destinationNs}{flow.reason ? " · " + flow.reason : ""}
                          </small>
                        </div>
                      </td>
                      <td>
                        <div className="flow-l7">
                          <span>{flow.l7}</span>
                          <small>{flow.protocol}</small>
                        </div>
                      </td>
                      <td><span className="flow-bytes">{flow.verdict === "DROPPED" ? "—" : formatBytes(flow.bytes)}</span></td>
                      <td><span className="flow-latency">{flow.verdict === "DROPPED" ? "—" : flow.latencyMs + " ms"}</span></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {filtered.length === 0 ? (
              <div className="empty-state empty-state--table">
                <span className="empty-state__mark empty-state__mark--small">0</span>
                <h3>В этом окне потоков нет</h3>
                <p>Измените фильтр или дождитесь следующего потока от Hubble.</p>
                {namespace !== ALL_NAMESPACES || verdict !== "ALL" || query.length > 0 ? (
                  <button className="button button--ghost" type="button" onClick={resetFilters}>
                    Сбросить фильтры
                  </button>
                ) : null}
              </div>
            ) : null}
            <div className="panel-note panel-note--table">
              <span>Буфер браузера: последние {flows.length} потоков</span>
              <span>данные не сохраняются</span>
            </div>
          </section>
        </>
      )}
    </>
  );
}
