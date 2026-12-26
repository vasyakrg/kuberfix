import { Link, useOutletContext } from "react-router-dom";
import { ArrowRight, ArrowUpRight, ShieldCheck } from "lucide-react";
import { PageHead } from "../components/PageHead";
import { PanelHeader } from "../components/PanelHeader";
import { PulseGauge } from "../components/PulseGauge";
import { Sparkline } from "../components/Sparkline";
import { IssueList } from "../components/IssueList";
import { EventFeed } from "../components/EventFeed";
import { HistoryPanel } from "../components/HistoryPanel";
import { plural } from "../lib/format";
import type { ShellContext } from "../lib/shell";

function criticalPhrase(count: number): string {
  if (count === 0) return "Критических сигналов нет.";
  const noun = plural(count, ["критический сигнал", "критических сигнала", "критических сигналов"]);
  return count + " " + noun + (count === 1 ? " требует" : " требуют") + " внимания.";
}

export function OverviewPage() {
  const { context, snapshot, onInvestigate } = useOutletContext<ShellContext>();
  const contextIssues = snapshot.issues;
  const contextEvents = snapshot.events;
  const criticalCount = contextIssues.filter((issue) => issue.severity === "critical").length;
  const base = "/c/" + encodeURIComponent(context.id);
  const nodesOffline = context.nodesTotal - context.nodesReady;
  const nodesSentence =
    nodesOffline === 0
      ? "Все " + context.nodesTotal + " " + plural(context.nodesTotal, ["узел", "узла", "узлов"]) + " в сети."
      : "В сети " + context.nodesReady + " из " + context.nodesTotal + " " + plural(context.nodesTotal, ["узла", "узлов", "узлов"]) + ".";
  const summary = nodesSentence + " " + context.podsReady + " из " + context.podsTotal + " подов готовы. " + criticalPhrase(criticalCount);

  return (
    <>
      <PageHead
        kicker={"Кластер / " + context.name + " / " + context.cluster}
        title="Пульс кластера"
        description="Текущее состояние, нагрузка и сигналы, которым нужен человек. Всё на одном экране."
        aside={
          <div className="page-meta" aria-label="Версии компонентов">
            <span>Cilium <b>{context.ciliumVersion}</b></span>
            <span>K8s <b>{context.kubeVersion}</b></span>
          </div>
        }
      />

      <section className="signal-board" aria-labelledby="signal-board-title">
        <div className="signal-board__copy">
          <div className="signal-board__kicker">
            <span className="live-mark" aria-hidden="true" />
            Состояние сейчас
          </div>
          <h2 className="signal-board__title" id="signal-board-title">
            <span className="signal-board__word">Требуют<br />внимания</span>
            <span className="signal-board__number">{contextIssues.length}</span>
          </h2>
          <p className="signal-board__lead">{summary}</p>
          <div className="signal-board__actions">
            <Link className="text-link" to={base + "/problems"}>
              Все сигналы
              <ArrowUpRight size={15} aria-hidden="true" />
            </Link>
          </div>
        </div>

        <div className="signal-board__gauge">
          <PulseGauge context={context} />
        </div>

        <dl className="signal-stats">
          <div>
            <dt>Узлы</dt>
            <dd>
              {context.nodesReady}
              <small>/{context.nodesTotal}</small>
            </dd>
            <span>{nodesOffline === 0 ? "все в сети" : nodesOffline + " не в сети"}</span>
          </div>
          <div>
            <dt>Поды</dt>
            <dd>
              {context.podsReady}
              <small>/{context.podsTotal}</small>
            </dd>
            <span>{context.podsTotal - context.podsReady} не готовы</span>
          </div>
              <div>
                <dt>Трафик</dt>
                <dd>
                  {snapshot.trafficAvailable ? context.rps : "—"}
                  <small>{snapshot.trafficAvailable ? " req/s" : ""}</small>
                </dd>
                <span>{snapshot.trafficAvailable ? context.droppedPerMin + " drop/мин" : "Hubble не подключён"}</span>
              </div>
          <div>
            <dt>Cilium</dt>
            <dd>
              {context.ciliumVersion}
            </dd>
            <span>eBPF на {context.nodesTotal} узлах</span>
          </div>
        </dl>
      </section>

      <div className="overview-grid">
        <div className="stack">
          <section className="panel panel--issues" aria-label="Сигналы проблем">
            <PanelHeader
              index="01"
              title="Сигналы проблем"
              aside={
                <Link className="text-link text-link--small" to={base + "/problems"}>
                  Все
                  <ArrowRight size={13} aria-hidden="true" />
                </Link>
              }
            />
            {contextIssues.length > 0 ? (
              <IssueList issues={contextIssues} onInvestigate={onInvestigate} />
            ) : (
              <div className="empty-state">
                <span className="empty-state__mark">OK</span>
                <h3>Сигналов нет</h3>
                <p>Kubernetes API не показывает проблемных состояний в этом контексте.</p>
              </div>
            )}
            <div className="panel-note">
              <span>Снимок Kubernetes API</span>
              <span>{contextIssues.length} сигналов</span>
            </div>
          </section>

          <section className="panel panel--events" aria-label="Последние события">
            <PanelHeader index="02" title="Последние события" />
            <EventFeed events={contextEvents} limit={5} />
            <div className="panel-note">
              <span>Kubernetes events</span>
              <span>окно retention кластера</span>
            </div>
          </section>
        </div>

        <div className="stack">
          <section className="panel panel--traffic" aria-label="Контур трафика">
            <PanelHeader
              index="03"
              title="Контур трафика"
              aside={
                snapshot.trafficAvailable ? (
                  <span className="data-source"><i className="live-mark" aria-hidden="true" />Hubble</span>
                ) : (
                  <span className="data-source data-source--quiet">Hubble не подключён</span>
                )
              }
            />
            {snapshot.trafficAvailable ? (
              <>
                <div className="traffic-metric">
                  <div>
                    <strong>{context.rps}</strong>
                    <span>req/s сейчас</span>
                  </div>
                  <span className="traffic-metric__denied"><i aria-hidden="true" />{context.droppedPerMin} drop/мин</span>
                </div>
                <Sparkline
                  values={context.trafficSeries.allowed}
                  secondary={context.trafficSeries.dropped}
                  height={144}
                  tone="green"
                  label={"Пропускная способность " + context.name + " за последние 30 минут"}
                />
                <div className="chart-axis" aria-hidden="true">
                  <span>−30 мин</span>
                  <span>−15</span>
                  <span>сейчас</span>
                </div>
                <div className="chart-legend">
                  <span><i className="legend-line legend-line--green" aria-hidden="true" />Разрешено</span>
                  <span><i className="legend-line legend-line--amber" aria-hidden="true" />Отклонено</span>
                  <span className="chart-legend__extra">L7 видимость вкл.</span>
                </div>
              <Link className="panel-link" to={base + "/traffic"}>
                  Открыть поток
                  <ArrowUpRight size={14} aria-hidden="true" />
                </Link>
              </>
            ) : (
              <div className="empty-state empty-state--traffic">
                <span className="empty-state__mark">NET</span>
                <h3>Hubble не подключён</h3>
                <p>Потоки Cilium появятся после подключения Hubble Relay. Показывать нули вместо данных не будем.</p>
              </div>
            )}
          </section>

          <section className="panel panel--capacity" aria-label="Ёмкость">
            <PanelHeader
              index="04"
              title="Ёмкость"
              aside={<span className="data-source data-source--quiet">metrics-server</span>}
            />
            <div className="gauge-list">
              {[
                { label: "CPU", value: context.capacity.cpu, note: context.capacity.cpu + "% requests" },
                { label: "Память", value: context.capacity.memory, note: context.capacity.memory + "% requests" },
                { label: "Диск", value: context.capacity.storage, note: context.capacity.storage + "% PVC" },
              ].map((item) => (
                <div className="gauge-row" key={item.label}>
                  <div className="gauge-row__top">
                    <span>{item.label}</span>
                    <strong>{item.value}<small>%</small></strong>
                  </div>
                  <div className="bar" aria-hidden="true">
                    <i style={{ width: item.value + "%" }} />
                  </div>
                  <span className="gauge-row__note">{item.note}</span>
                </div>
              ))}
            </div>
            <div className="capacity-meta">
              <span><ShieldCheck size={13} aria-hidden="true" />eBPF на всех узлах</span>
              <span>{context.ciliumVersion}</span>
            </div>
          </section>

          <HistoryPanel history={context.history} />

          <section className="panel panel--inventory" aria-label="Инвентарь кластера">
            <PanelHeader
              index="06"
              title="Инвентарь"
              aside={<span className="data-source data-source--quiet">discovery</span>}
            />
            <dl className="inventory-grid">
              <div>
                <dt>Namespaces</dt>
                <dd>{context.inventory.namespaces}</dd>
              </div>
              <div>
                <dt>Services</dt>
                <dd>{context.inventory.services}</dd>
              </div>
              <div>
                <dt>Ingress</dt>
                <dd>{context.inventory.ingresses}</dd>
              </div>
              <div>
                <dt>PVC</dt>
                <dd>{context.inventory.pvcs}</dd>
              </div>
              <div>
                <dt>Cilium policies</dt>
                <dd>{context.inventory.policies}</dd>
              </div>
              <div>
                <dt>CRD</dt>
                <dd>{context.inventory.crds}</dd>
              </div>
            </dl>
          </section>
        </div>
      </div>
    </>
  );
}
