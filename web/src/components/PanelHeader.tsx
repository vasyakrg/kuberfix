import type { ReactNode } from "react";

interface PanelHeaderProps {
  index?: string;
  title: string;
  aside?: ReactNode;
}

export function PanelHeader({ index, title, aside }: PanelHeaderProps) {
  return (
    <header className="panel-head">
      <div className="panel-head__title">
        {index ? <span className="panel-index">{index}</span> : null}
        <h2>{title}</h2>
      </div>
      {aside ? <div className="panel-head__aside">{aside}</div> : null}
    </header>
  );
}
