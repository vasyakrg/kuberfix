import { useOutletContext } from "react-router-dom";
import { ShieldCheck } from "lucide-react";
import { PageHead } from "../components/PageHead";
import { IssueList } from "../components/IssueList";
import type { ShellContext } from "../lib/shell";

export function ProblemsPage() {
  const { context, snapshot, onInvestigate } = useOutletContext<ShellContext>();
  const issues = snapshot.issues;
  const critical = issues.filter((issue) => issue.severity === "critical");
  const warnings = issues.filter((issue) => issue.severity === "warning");

  return (
    <>
      <PageHead
        kicker={"Сигналы / " + context.name + " / сейчас"}
        title="Проблемы"
        description="Очередь того, что требует внимания. Снимок строится по Kubernetes API без изменения кластера."
        aside={
          <div className="page-meta">
            <span><span className="status-dot status-dot--healthy" aria-hidden="true" />Kubernetes API</span>
            <span>только чтение</span>
          </div>
        }
      />

      <section className="problems-deck" aria-label="Сводка проблем">
        <div className="problems-deck__lead">
          <span className="problems-deck__eyebrow">Очередь сигналов</span>
          <div className="problems-deck__numbers">
            <div className="problems-deck__number problems-deck__number--critical">
              <strong>{critical.length}</strong>
              <span>критичных</span>
            </div>
            <span className="problems-deck__slash" aria-hidden="true">/</span>
            <div className="problems-deck__number">
              <strong>{warnings.length}</strong>
              <span>на контроле</span>
            </div>
          </div>
        </div>
        <div className="problems-deck__note">
          <div className="problems-deck__note-head">
            Источник данных
          </div>
          <p>
            Сигналы считаются по состоянию workloads, условиям и событиям контекста <b>{context.name}</b>.
            Значения Secret не читаются. Запись в кластер отключена.
          </p>
          <div className="problems-deck__note-foot">
            <ShieldCheck size={13} aria-hidden="true" />
            Kubernetes {context.kubeVersion} / Cilium {context.ciliumVersion}
          </div>
        </div>
      </section>

      {issues.length === 0 ? (
        <section className="panel panel--empty-problems">
          <div className="empty-state">
            <span className="empty-state__mark">OK</span>
            <h3>Проблем нет</h3>
            <p>Kubernetes API не показывает проблемных состояний в этом контексте.</p>
          </div>
        </section>
      ) : (
        <div className="issue-groups">
          {critical.length > 0 ? (
            <section className="issue-group" aria-labelledby="critical-issues-heading">
              <header className="issue-group__head">
                <div className="issue-group__title">
                  <i className="issue-group__dot issue-group__dot--critical" aria-hidden="true" />
                  <h2 id="critical-issues-heading">Критические</h2>
                </div>
                <span className="issue-group__count">{critical.length}</span>
              </header>
              <IssueList issues={critical} variant="full" onInvestigate={onInvestigate} />
            </section>
          ) : null}

          {warnings.length > 0 ? (
            <section className="issue-group" aria-labelledby="warning-issues-heading">
              <header className="issue-group__head">
                <div className="issue-group__title">
                  <i className="issue-group__dot issue-group__dot--warning" aria-hidden="true" />
                  <h2 id="warning-issues-heading">Требуют внимания</h2>
                </div>
                <span className="issue-group__count">{warnings.length}</span>
              </header>
              <IssueList issues={warnings} variant="full" onInvestigate={onInvestigate} />
            </section>
          ) : null}
        </div>
      )}

      <div className="problems-footnote">
        <span>Снимок состояния по Kubernetes API</span>
        <span>без фонового мониторинга и истории</span>
      </div>
    </>
  );
}
