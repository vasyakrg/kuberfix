package cluster

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestContextsReadsKubeconfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	content := `apiVersion: v1
kind: Config
current-context: prod
contexts:
  - name: prod
    context:
      cluster: prod
      user: prod
  - name: dev
    context:
      cluster: dev
      user: dev
clusters:
  - name: prod
    cluster:
      server: https://prod.example:6443
  - name: dev
    cluster:
      server: https://dev.example:6443
users:
  - name: prod
    user: {}
  - name: dev
    user: {}
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	response, err := NewService(path).Contexts()
	if err != nil {
		t.Fatal(err)
	}
	if response.Current != "prod" {
		t.Fatalf("current context = %q", response.Current)
	}
	if len(response.Contexts) != 2 {
		t.Fatalf("contexts count = %d", len(response.Contexts))
	}
	if response.Contexts[0].ID != "dev" || response.Contexts[1].ID != "prod" {
		t.Fatalf("contexts not sorted: %+v", response.Contexts)
	}
	if response.Contexts[1].Region != "prod.example:6443" {
		t.Fatalf("region = %q", response.Contexts[1].Region)
	}
	if !response.Contexts[1].Current || response.Contexts[0].Current {
		t.Fatalf("current flags wrong: %+v", response.Contexts)
	}
}

func TestImageTagStripsDigest(t *testing.T) {
	if got := imageTag("quay.io/cilium/cilium:v1.20.5@sha256:abc"); got != "v1.20.5" {
		t.Fatalf("tag = %q", got)
	}
}

func TestBuildIssuesFindsCrashLoop(t *testing.T) {
	now := time.Now()
	workloads := []Workload{{
		ID:        "Deployment/shop/api",
		Kind:      "Deployment",
		Name:      "api",
		Namespace: "shop",
		Status:    "Progressing",
		Ready:     1,
		Desired:   3,
		Updated:   "2 мин",
		Pods: []PodInfo{
			{Name: "api-1", Status: "CrashLoopBackOff"},
		},
	}}
	issues := buildIssues("dev", workloads, nil, now)
	if len(issues) != 1 {
		t.Fatalf("issues = %d", len(issues))
	}
	if issues[0].Severity != SeverityCritical {
		t.Fatalf("severity = %q", issues[0].Severity)
	}
	if issues[0].ID != "deployment-shop-api" {
		t.Fatalf("id = %q", issues[0].ID)
	}
	if workloads[0].IssueID != issues[0].ID {
		t.Fatalf("issue link = %q", workloads[0].IssueID)
	}
}
