import type { ClusterContext, Issue, Snapshot } from "../api/types";

export interface ShellContext {
  context: ClusterContext;
  snapshot: Snapshot;
  onRefresh: () => Promise<void>;
  onInvestigate: (issue: Issue) => void;
}
