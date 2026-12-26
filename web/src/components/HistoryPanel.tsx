import type { MetricsHistory } from "../api/types";
import { Sparkline } from "./Sparkline";
import { PanelHeader } from "./PanelHeader";

interface HistoryPanelProps {
  history: MetricsHistory;
}

function currentValue(values: number[]): number {
  return values.length > 0 ? values[values.length - 1] : 0;
}

function maxValue(values: number[]): number {
  return values.length > 0 ? Math.max(...values) : 0;
}

function formatPercent(value: number): string {
  return value.toFixed(1);
}

function HistoryMetric({
  label,
  values,
  tone,
  windowHours,
}: {
  label: string;
  values: number[];
  tone: "green" | "blue";
  windowHours: number;
}) {
  const current = currentValue(values);
  const peak = maxValue(values);
  return (
    <div className="history-metric">
      <div className="history-metric__head">
        <span>{label}</span>
        <strong>
          {formatPercent(current)}
          <small>%</small>
        </strong>
      </div>
      <span className="history-metric__meta">максимум {formatPercent(peak)}%</span>
      <Sparkline
        values={values}
        height={88}
        tone={tone}
        label={label + " за " + windowHours + " ч"}
      />
    </div>
  );
}

export function HistoryPanel({ history }: HistoryPanelProps) {
  const available = history.available && history.cpu.length > 0 && history.memory.length > 0;
  const hours = history.windowHours || 24;
  return (
    <section className="panel panel--history" aria-label="История нагрузки">
      <PanelHeader
        index="05"
        title="История нагрузки"
        aside={
          available ? (
            <span className="data-source"><i className="live-mark" aria-hidden="true" />Prometheus</span>
          ) : (
            <span className="data-source data-source--quiet">Prometheus</span>
          )
        }
      />
      {available ? (
        <>
          <div className="history-grid">
            <HistoryMetric label="CPU" values={history.cpu} tone="blue" windowHours={hours} />
            <HistoryMetric label="Память" values={history.memory} tone="green" windowHours={hours} />
          </div>
          <div className="chart-axis" aria-hidden="true">
            <span>−{hours} ч</span>
            <span>−{Math.round(hours / 2)} ч</span>
            <span>сейчас</span>
          </div>
        </>
      ) : (
        <div className="empty-state empty-state--history">
          <span className="empty-state__mark">HIST</span>
          <h3>История недоступна</h3>
          <p>{history.detail || "В кластере не найден Prometheus."}</p>
        </div>
      )}
      <div className="panel-note">
        <span>Prometheus · {hours} ч</span>
        <span>{available ? history.source : "история не собрана"}</span>
      </div>
    </section>
  );
}
