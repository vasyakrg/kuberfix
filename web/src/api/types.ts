export type ContextId = string;
export type Health = "healthy" | "degraded" | "critical";
export type Severity = "critical" | "warning";
export type IssueArea = "workload" | "network" | "job" | "node";
export type Verdict = "ALLOWED" | "DROPPED";

export interface ContextSummary {
  id: string;
  name: string;
  cluster: string;
  region: string;
  current: boolean;
}

export interface ContextsResponse {
  contexts: ContextSummary[];
  current: string;
}

export interface TopPair {
  source: string;
  destination: string;
  bytes: string;
  share: number;
  verdict: Verdict;
}

export interface MetricsHistory {
  available: boolean;
  source?: string;
  windowHours: number;
  stepMinutes: number;
  cpu: number[];
  memory: number[];
  detail?: string;
}

export interface ClusterContext {
  id: string;
  name: string;
  cluster: string;
  region: string;
  kubeVersion: string;
  ciliumVersion: string;
  nodesReady: number;
  nodesTotal: number;
  podsReady: number;
  podsTotal: number;
  rps: number;
  droppedPerMin: number;
  health: Health;
  capacity: {
    cpu: number;
    memory: number;
    storage: number;
  };
  inventory: {
    namespaces: number;
    services: number;
    ingresses: number;
    pvcs: number;
    policies: number;
    crds: number;
  };
  trafficAvailable: boolean;
  trafficSeries: {
    allowed: number[];
    dropped: number[];
  };
  topPairs: TopPair[];
  history: MetricsHistory;
}

export interface Issue {
  id: string;
  contextId: string;
  severity: Severity;
  area: IssueArea;
  title: string;
  summary: string;
  resourceKind: string;
  namespace: string;
  resourceName: string;
  age: string;
  evidence: string[];
}

export interface PodInfo {
  name: string;
  ready: string;
  status: string;
  restarts: number;
  age: string;
  node: string;
}

export interface Condition {
  type: string;
  status: "True" | "False" | "Unknown";
  reason: string;
  message: string;
}

export interface Workload {
  id: string;
  contextId: string;
  name: string;
  namespace: string;
  kind: "Deployment" | "StatefulSet" | "DaemonSet" | "Job";
  status: "Healthy" | "Degraded" | "Progressing";
  ready: number;
  desired: number;
  image: string;
  cpu: string;
  cpuPct: number;
  memory: string;
  memoryPct: number;
  restarts: number;
  updated: string;
  issueId?: string;
  conditions: Condition[];
  pods: PodInfo[];
}

export interface EventRow {
  id: string;
  time: string;
  type: "Warning" | "Normal";
  namespace: string;
  object: string;
  message: string;
  count: number;
}

export interface FlowSpec {
  sourceNs: string;
  sourcePod: string;
  destinationNs: string;
  destinationPod: string;
  port: number;
  protocol: "TCP" | "UDP";
  verdict: Verdict;
  l7: string;
  reason?: string;
  bytes: number;
  latencyMs: number;
}

export interface Flow extends FlowSpec {
  id: string;
  time: number;
}

export interface Snapshot {
  context: ClusterContext;
  workloads: Workload[];
  issues: Issue[];
  events: EventRow[];
  flows: Flow[];
  trafficAvailable: boolean;
  warnings: string[];
  generatedAt: string;
}

export interface AIStatus {
  configured: boolean;
  provider: string;
  model: string;
  detail?: string;
}

export interface AIChatMessage {
  role: "user" | "assistant";
  content: string;
}

export interface AIChatResponse {
  answer: string;
}
