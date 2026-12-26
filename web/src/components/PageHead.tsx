import type { ReactNode } from "react";

interface PageHeadProps {
  kicker: string;
  title: string;
  description: ReactNode;
  aside?: ReactNode;
}

export function PageHead({ kicker, title, description, aside }: PageHeadProps) {
  return (
    <header className="page-head">
      <div className="page-head__copy">
        <div className="kicker">{kicker}</div>
        <h1>{title}</h1>
        <p>{description}</p>
      </div>
      {aside ? <div className="page-head__aside">{aside}</div> : null}
    </header>
  );
}
