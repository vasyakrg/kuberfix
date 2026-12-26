import { ArrowUpRight, Sparkles } from "lucide-react";
import type { Issue } from "../api/types";
import { areaLabel, cn, severityLabel } from "../lib/format";

interface IssueListProps {
  issues: Issue[];
  variant?: "compact" | "full";
  onInvestigate?: (issue: Issue) => void;
}

export function IssueList({ issues, variant = "compact", onInvestigate }: IssueListProps) {
  return (
    <div className={cn("issue-list", "issue-list--" + variant)}>
      {issues.map((issue) => (
        <article className={cn("issue", "issue--" + issue.severity, "issue--" + variant)} key={issue.id}>
          <span className="issue__mark" aria-hidden="true" />
          <div className="issue__body">
            <div className="issue__meta">
              <span className={cn("issue__sev", "issue__sev--" + issue.severity)}>{severityLabel(issue.severity)}</span>
              <span className="issue__area">{areaLabel(issue.area)}</span>
              <span className="issue__age">{issue.age} назад</span>
            </div>
            <h3 className="issue__title">{issue.title}</h3>
            {variant === "full" ? <p className="issue__summary">{issue.summary}</p> : null}
            <div className="issue__resource">
              <span>{issue.resourceKind}</span>
              <span className="issue__slash">/</span>
              <span>{issue.namespace}/{issue.resourceName}</span>
            </div>
            <div className="issue__evidence" aria-label="Признаки">
              {issue.evidence.map((item) => (
                <span className="chip" key={item}>{item}</span>
              ))}
            </div>
          </div>
          {onInvestigate ? (
            <button
              className="issue__action"
              type="button"
              onClick={() => onInvestigate(issue)}
              aria-label={"Разобрать проблему: " + issue.title}
              title="ИИ-разбор: контекст проблемы уходит провайдеру"
            >
              <Sparkles size={13} aria-hidden="true" />
              Разобрать
              <ArrowUpRight size={12} aria-hidden="true" />
            </button>
          ) : null}
        </article>
      ))}
    </div>
  );
}
