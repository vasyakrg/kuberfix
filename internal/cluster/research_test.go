package cluster

import (
	"encoding/json"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestToolResourceIndexRefusesSecretsAndSubresources(t *testing.T) {
	lists := []*metav1.APIResourceList{
		{
			GroupVersion: "v1",
			APIResources: []metav1.APIResource{
				{Name: "pods", Kind: "Pod", Namespaced: true, ShortNames: []string{"po"}},
				{Name: "secrets", Kind: "Secret", Namespaced: true},
				{Name: "pods/exec", Kind: "PodExecOptions", Namespaced: true},
				{Name: "configmaps", Kind: "ConfigMap", Namespaced: true},
			},
		},
		{
			GroupVersion: "helm.toolkit.fluxcd.io/v2",
			APIResources: []metav1.APIResource{
				{Name: "helmreleases", Kind: "HelmRelease", Namespaced: true},
			},
		},
	}
	index, ambiguous := buildToolResourceIndex(lists)
	for _, key := range []string{"pod", "pods", "po", "helmrelease", "helm.toolkit.fluxcd.io/helmreleases"} {
		if _, ok := index[key]; !ok {
			t.Fatalf("resource %q is missing from the index", key)
		}
	}
	for _, key := range []string{"secret", "secrets", "pods/exec", "podexecoptions"} {
		if _, ok := index[key]; ok {
			t.Fatalf("resource %q must not be exposed", key)
		}
	}
	if len(ambiguous) != 0 {
		t.Fatalf("unexpected ambiguity: %+v", ambiguous)
	}
	if !isSecretResourceKey("Secret") || !isSecretResourceKey("v1/secrets") || isSecretResourceKey("Pod") {
		t.Fatal("secret key guard is wrong")
	}
}

func TestLogResultFitsToolLimit(t *testing.T) {
	logs := strings.Repeat("<\x00", maxLogBytes)
	result, err := marshalLogToolResult("pod", "container", false, logs, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) > maxToolOutputBytes {
		t.Fatalf("result = %d bytes, limit %d", len(result), maxToolOutputBytes)
	}
	var decoded struct {
		Logs      string `json:"logs"`
		Truncated bool   `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(result), &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Truncated || len(decoded.Logs) == 0 {
		t.Fatalf("decoded = %+v", decoded)
	}
}

func TestSummarizePodFindsUnhealthyEphemeralContainer(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "traefik-traefik-5lff8", Namespace: "traefik"},
		Spec: corev1.PodSpec{
			NodeName:   "worker-1",
			Containers: []corev1.Container{{Name: "traefik-traefik", Image: "traefik:v3"}},
			EphemeralContainers: []corev1.EphemeralContainer{{EphemeralContainerCommon: corev1.EphemeralContainerCommon{
				Name: "dbg9", Image: "nicolaka/netshoot",
			}}},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			ContainerStatuses: []corev1.ContainerStatus{{
				Name: "traefik-traefik", Ready: true,
				State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
			}},
			EphemeralContainerStatuses: []corev1.ContainerStatus{{
				Name: "dbg9", Ready: false,
				State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ContainerCreating"}},
			}},
		},
	}
	summary, unhealthy := summarizePod(pod)
	if !unhealthy {
		t.Fatal("waiting ephemeral container must mark pod unhealthy for investigation")
	}
	if !summary.Ready {
		t.Fatal("the regular container is ready, so readiness must stay true")
	}
	if len(summary.EphemeralContainers) != 1 || summary.EphemeralContainers[0].Name != "dbg9" {
		t.Fatalf("ephemeral containers = %+v", summary.EphemeralContainers)
	}
	if summary.EphemeralContainers[0].State != "waiting" {
		t.Fatalf("ephemeral state = %+v", summary.EphemeralContainers[0])
	}
}

func TestSummarizePodHealthy(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "api-1", Namespace: "shop"},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "api", Image: "shop/api:1"}}},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			ContainerStatuses: []corev1.ContainerStatus{{
				Name: "api", Ready: true,
				State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
			}},
		},
	}
	summary, unhealthy := summarizePod(pod)
	if unhealthy {
		t.Fatal("running ready pod must be healthy")
	}
	if !summary.Ready || summary.Restarts != 0 {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestToolResourceIndexMarksAmbiguousKinds(t *testing.T) {
	lists := []*metav1.APIResourceList{
		{
			GroupVersion: "events.k8s.io/v1",
			APIResources: []metav1.APIResource{{Name: "events", Kind: "Event"}},
		},
		{
			GroupVersion: "v1",
			APIResources: []metav1.APIResource{{Name: "events", Kind: "Event", Namespaced: true}},
		},
	}
	_, ambiguous := buildToolResourceIndex(lists)
	if len(ambiguous["event"]) != 2 {
		t.Fatalf("event ambiguity = %+v", ambiguous)
	}
}

func TestResourceSummaryDoesNotIncludeSpecOrStatus(t *testing.T) {
	object := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1",
		"kind":       "Pod",
		"metadata": map[string]any{
			"name":              "traefik-1",
			"namespace":         "traefik",
			"labels":            map[string]any{"app": "traefik"},
			"managedFields":     []any{map[string]any{"manager": "test"}},
			"resourceVersion":   "42",
			"creationTimestamp": "2026-01-01T00:00:00Z",
		},
		"spec":   map[string]any{"containers": []any{map[string]any{"name": "traefik"}}},
		"status": map[string]any{"phase": "Pending"},
	}}
	summary := resourceSummary(object)
	if _, ok := summary["spec"]; ok {
		t.Fatal("list summary must not include spec")
	}
	if _, ok := summary["status"]; ok {
		t.Fatal("list summary must not include status")
	}
	metadata := summary["metadata"].(map[string]any)
	if _, ok := metadata["managedFields"]; ok {
		t.Fatal("summary must not include managedFields")
	}
	if metadata["name"] != "traefik-1" || metadata["namespace"] != "traefik" {
		t.Fatalf("metadata = %+v", metadata)
	}
}

func TestToolArgumentValidation(t *testing.T) {
	if err := validateResourceName("traefik"); err != nil {
		t.Fatal(err)
	}
	if err := validateResourceName("traefik/exec"); err == nil {
		t.Fatal("resource names with a slash must be rejected")
	}
	if err := validateNamespaceArg("", true); err != nil {
		t.Fatal(err)
	}
	if err := validateNamespaceArg("traefik", false); err == nil {
		t.Fatal("namespace on a cluster-scoped resource must be rejected")
	}
	var definitionNames []string
	toolbox := &toolbox{}
	for _, definition := range toolbox.Definitions() {
		definitionNames = append(definitionNames, definition.Name)
		if !strings.Contains(definition.Description, "Read-only") {
			t.Fatalf("tool %q must declare read-only access", definition.Name)
		}
	}
	if strings.Join(definitionNames, ",") != "kubernetes_get,kubernetes_pods,kubernetes_events,kubernetes_logs" {
		t.Fatalf("tools = %v", definitionNames)
	}
}
