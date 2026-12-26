package cluster

import "time"

type Health string

const (
	HealthHealthy  Health = "healthy"
	HealthDegraded Health = "degraded"
	HealthCritical Health = "critical"
)

type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityWarning  Severity = "warning"
)

type IssueArea string

const (
	AreaWorkload IssueArea = "workload"
	AreaNetwork  IssueArea = "network"
	AreaJob      IssueArea = "job"
	AreaNode     IssueArea = "node"
)

type ContextSummary struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Cluster string `json:"cluster"`
	Region  string `json:"region"`
	Current bool   `json:"current"`
}

type ContextsResponse struct {
	Contexts []ContextSummary `json:"contexts"`
	Current  string           `json:"current"`
}

type Capacity struct {
	CPU     int `json:"cpu"`
	Memory  int `json:"memory"`
	Storage int `json:"storage"`
}

type Inventory struct {
	Namespaces int `json:"namespaces"`
	Services   int `json:"services"`
	Ingresses  int `json:"ingresses"`
	PVCs       int `json:"pvcs"`
	Policies   int `json:"policies"`
	CRDs       int `json:"crds"`
}

type TrafficSeries struct {
	Allowed []int `json:"allowed"`
	Dropped []int `json:"dropped"`
}

type MetricsHistory struct {
	Available   bool      `json:"available"`
	Source      string    `json:"source,omitempty"`
	WindowHours int       `json:"windowHours"`
	StepMinutes int       `json:"stepMinutes"`
	CPU         []float64 `json:"cpu"`
	Memory      []float64 `json:"memory"`
	Detail      string    `json:"detail,omitempty"`
}

type TopPair struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Bytes       string `json:"bytes"`
	Share       int    `json:"share"`
	Verdict     string `json:"verdict"`
}

type ClusterContext struct {
	ID               string         `json:"id"`
	Name             string         `json:"name"`
	Cluster          string         `json:"cluster"`
	Region           string         `json:"region"`
	KubeVersion      string         `json:"kubeVersion"`
	CiliumVersion    string         `json:"ciliumVersion"`
	NodesReady       int            `json:"nodesReady"`
	NodesTotal       int            `json:"nodesTotal"`
	PodsReady        int            `json:"podsReady"`
	PodsTotal        int            `json:"podsTotal"`
	RPS              int            `json:"rps"`
	DroppedPerMin    int            `json:"droppedPerMin"`
	Health           Health         `json:"health"`
	Capacity         Capacity       `json:"capacity"`
	Inventory        Inventory      `json:"inventory"`
	TrafficAvailable bool           `json:"trafficAvailable"`
	TrafficSeries    TrafficSeries  `json:"trafficSeries"`
	TopPairs         []TopPair      `json:"topPairs"`
	History          MetricsHistory `json:"history"`
}

type Condition struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

type PodInfo struct {
	Name     string `json:"name"`
	Ready    string `json:"ready"`
	Status   string `json:"status"`
	Restarts int    `json:"restarts"`
	Age      string `json:"age"`
	Node     string `json:"node"`
}

type Workload struct {
	ID         string      `json:"id"`
	ContextID  string      `json:"contextId"`
	Name       string      `json:"name"`
	Namespace  string      `json:"namespace"`
	Kind       string      `json:"kind"`
	Status     string      `json:"status"`
	Ready      int         `json:"ready"`
	Desired    int         `json:"desired"`
	Image      string      `json:"image"`
	CPU        string      `json:"cpu"`
	CPUPct     int         `json:"cpuPct"`
	Memory     string      `json:"memory"`
	MemoryPct  int         `json:"memoryPct"`
	Restarts   int         `json:"restarts"`
	Updated    string      `json:"updated"`
	IssueID    string      `json:"issueId,omitempty"`
	Conditions []Condition `json:"conditions"`
	Pods       []PodInfo   `json:"pods"`
}

type EventRow struct {
	ID        string `json:"id"`
	Time      string `json:"time"`
	Type      string `json:"type"`
	Namespace string `json:"namespace"`
	Object    string `json:"object"`
	Message   string `json:"message"`
	Count     int    `json:"count"`
}

type Issue struct {
	ID           string    `json:"id"`
	ContextID    string    `json:"contextId"`
	Severity     Severity  `json:"severity"`
	Area         IssueArea `json:"area"`
	Title        string    `json:"title"`
	Summary      string    `json:"summary"`
	ResourceKind string    `json:"resourceKind"`
	Namespace    string    `json:"namespace"`
	ResourceName string    `json:"resourceName"`
	Age          string    `json:"age"`
	Evidence     []string  `json:"evidence"`
}

type Flow struct {
	ID             string `json:"id"`
	Time           int64  `json:"time"`
	SourceNS       string `json:"sourceNs"`
	SourcePod      string `json:"sourcePod"`
	DestinationNS  string `json:"destinationNs"`
	DestinationPod string `json:"destinationPod"`
	Port           int    `json:"port"`
	Protocol       string `json:"protocol"`
	Verdict        string `json:"verdict"`
	L7             string `json:"l7"`
	Reason         string `json:"reason,omitempty"`
	Bytes          int64  `json:"bytes"`
	LatencyMs      int    `json:"latencyMs"`
}

type Snapshot struct {
	Context          ClusterContext `json:"context"`
	Workloads        []Workload     `json:"workloads"`
	Issues           []Issue        `json:"issues"`
	Events           []EventRow     `json:"events"`
	Flows            []Flow         `json:"flows"`
	TrafficAvailable bool           `json:"trafficAvailable"`
	Warnings         []string       `json:"warnings"`
	GeneratedAt      time.Time      `json:"generatedAt"`
}
