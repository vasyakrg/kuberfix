package cluster

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
)

const (
	maxToolOutputBytes = 64 << 10
	maxToolItems       = 50
	defaultToolItems   = 20
	maxPodItems        = 100
	defaultPodItems    = 100
	maxPodScan         = 1000
	maxEventScan       = 2000
	maxLogLines        = 200
	defaultLogLines    = 100
	maxLogBytes        = 48 << 10
	maxLogSinceSeconds = 86400
	maxEventLookback   = 7 * 24 * 60
)

// ToolDefinition is an OpenAI-compatible function definition exposed to the model.
type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

// Toolbox executes read-only cluster investigations. It intentionally has no
// write, delete, patch, exec or arbitrary command methods.
type Toolbox interface {
	Definitions() []ToolDefinition
	Execute(ctx context.Context, name string, arguments json.RawMessage) (string, error)
}

type toolResource struct {
	gvr        schema.GroupVersionResource
	kind       string
	label      string
	namespaced bool
}

type toolbox struct {
	clientset kubernetes.Interface
	dynamic   dynamic.Interface
	discovery discovery.DiscoveryInterface

	once      sync.Once
	index     map[string]toolResource
	ambiguous map[string][]string
	indexErr  error
}

var _ Toolbox = (*toolbox)(nil)

func (s *Service) Research(contextName string) (Toolbox, error) {
	raw, err := s.loadConfig()
	if err != nil {
		return nil, err
	}
	if _, ok := raw.Contexts[contextName]; !ok {
		return nil, ErrContextNotFound
	}
	restConfig, err := s.restConfigForContext(contextName)
	if err != nil {
		return nil, fmt.Errorf("build kubernetes config: %w", err)
	}
	restConfig.Timeout = 15 * time.Second
	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("create kubernetes client: %w", err)
	}
	dynamicClient, err := dynamic.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("create kubernetes dynamic client: %w", err)
	}
	discoveryClient, err := discovery.NewDiscoveryClientForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("create kubernetes discovery client: %w", err)
	}
	return &toolbox{clientset: clientset, dynamic: dynamicClient, discovery: discoveryClient}, nil
}

func (t *toolbox) Definitions() []ToolDefinition {
	return []ToolDefinition{
		{
			Name:        "kubernetes_get",
			Description: "Read-only Kubernetes GET/LIST. Lists return only resource metadata (name, namespace, labels); request name to read spec and status. Secrets and subresources are always refused. Use group/resource when a kind is ambiguous.",
			Parameters: toolParameters(map[string]any{
				"kind":          toolString("Kubernetes kind or resource, for example Pod, Deployment, IngressRoute, HelmRelease, or group/resource."),
				"namespace":     toolString("Namespace. Empty lists namespaced resources across all namespaces."),
				"name":          toolString("Exact resource name for a single-object GET."),
				"labelSelector": toolString("Optional Kubernetes label selector for a list."),
				"limit":         toolInteger("Maximum objects in a list, 1-50; default 20."),
			}, []string{"kind"}),
		},
		{
			Name:        "kubernetes_pods",
			Description: "Read-only pod inventory with readiness, restarts, container state, waiting/terminated reason, conditions and ephemeral containers. Use this to find unhealthy pods before fetching a specific pod or logs. Secrets remain refused.",
			Parameters: toolParameters(map[string]any{
				"namespace":     toolString("Namespace. Empty searches all namespaces."),
				"labelSelector": toolString("Optional Kubernetes label selector."),
				"onlyUnhealthy": toolBoolean("Return only pods with a non-ready container, failed ephemeral container or unhealthy phase/condition."),
				"limit":         toolInteger("Maximum pods, 1-100; default 100."),
			}, nil),
		},
		{
			Name:        "kubernetes_events",
			Description: "Read-only Kubernetes events, newest first. Supports namespace, object kind/name, reason substring, and lookback. Use this to get first and last occurrence and repeat counts.",
			Parameters: toolParameters(map[string]any{
				"namespace":    toolString("Namespace. Empty searches all namespaces."),
				"kind":         toolString("Optional involved object kind, for example Pod or Deployment."),
				"name":         toolString("Optional involved object name."),
				"reason":       toolString("Optional case-insensitive reason substring, for example Failed or BackOff."),
				"sinceMinutes": toolInteger("Optional lookback in minutes, 1-10080. Empty means no time filter."),
				"limit":        toolInteger("Maximum events, 1-100; default 30."),
			}, nil),
		},
		{
			Name:        "kubernetes_logs",
			Description: "Read-only container logs. Logs may contain sensitive data or untrusted text. Use previous=true after a restart. Secrets are never readable through this tool.",
			Parameters: toolParameters(map[string]any{
				"namespace":    toolString("Pod namespace."),
				"pod":          toolString("Pod name."),
				"container":    toolString("Container name. Required when the pod has several containers."),
				"previous":     toolBoolean("Return logs from the previous container instance."),
				"tailLines":    toolInteger("Number of final lines, 1-200; default 100."),
				"sinceSeconds": toolInteger("Optional lookback in seconds, 1-86400."),
			}, []string{"namespace", "pod"}),
		},
	}
}

func toolParameters(properties map[string]any, required []string) json.RawMessage {
	value := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		value["required"] = required
	}
	encoded, _ := json.Marshal(value)
	return encoded
}

func toolString(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func toolInteger(description string) map[string]any {
	return map[string]any{"type": "integer", "description": description}
}

func toolBoolean(description string) map[string]any {
	return map[string]any{"type": "boolean", "description": description}
}

func (t *toolbox) Execute(ctx context.Context, name string, arguments json.RawMessage) (string, error) {
	switch name {
	case "kubernetes_get":
		var args getToolArgs
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		return t.getResource(ctx, args)
	case "kubernetes_pods":
		var args podsToolArgs
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		return t.getPods(ctx, args)
	case "kubernetes_events":
		var args eventsToolArgs
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		return t.getEvents(ctx, args)
	case "kubernetes_logs":
		var args logsToolArgs
		if err := decodeToolArguments(arguments, &args); err != nil {
			return "", err
		}
		return t.getLogs(ctx, args)
	default:
		return "", fmt.Errorf("неизвестный инструмент %q", name)
	}
}

type getToolArgs struct {
	Kind          string `json:"kind"`
	Namespace     string `json:"namespace"`
	Name          string `json:"name"`
	LabelSelector string `json:"labelSelector"`
	Limit         int    `json:"limit"`
}

type podsToolArgs struct {
	Namespace     string `json:"namespace"`
	LabelSelector string `json:"labelSelector"`
	OnlyUnhealthy bool   `json:"onlyUnhealthy"`
	Limit         int    `json:"limit"`
}

type eventsToolArgs struct {
	Namespace    string `json:"namespace"`
	Kind         string `json:"kind"`
	Name         string `json:"name"`
	Reason       string `json:"reason"`
	SinceMinutes int    `json:"sinceMinutes"`
	Limit        int    `json:"limit"`
}

type logsToolArgs struct {
	Namespace    string `json:"namespace"`
	Pod          string `json:"pod"`
	Container    string `json:"container"`
	Previous     bool   `json:"previous"`
	TailLines    int    `json:"tailLines"`
	SinceSeconds int    `json:"sinceSeconds"`
}

func decodeToolArguments(raw json.RawMessage, target any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = []byte("{}")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("некорректные аргументы инструмента: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("в аргументах инструмента больше одного JSON-значения")
	}
	return nil
}

func (t *toolbox) getResource(ctx context.Context, args getToolArgs) (string, error) {
	resource, err := t.resolveResource(args.Kind)
	if err != nil {
		return "", err
	}
	if err := validateNamespaceArg(args.Namespace, resource.namespaced); err != nil {
		return "", err
	}
	if args.Name != "" {
		if err := validateResourceName(args.Name); err != nil {
			return "", err
		}
		if resource.namespaced && args.Namespace == "" {
			return "", errors.New("для namespaced-ресурса с name нужен namespace")
		}
	}
	if args.Limit < 0 {
		return "", errors.New("limit не может быть отрицательным")
	}
	limit := args.Limit
	if limit == 0 {
		limit = defaultToolItems
	}
	if limit > maxToolItems {
		limit = maxToolItems
	}
	client := t.dynamicResource(resource, args.Namespace)
	if args.Name != "" {
		object, err := client.Get(ctx, args.Name, metav1.GetOptions{})
		if err != nil {
			return "", err
		}
		compactObject(object)
		return marshalToolResult(object.Object)
	}
	list, err := client.List(ctx, metav1.ListOptions{LabelSelector: args.LabelSelector, Limit: int64(limit) + 1})
	if err != nil {
		return "", err
	}
	items := make([]map[string]any, 0, min(limit, len(list.Items)))
	for index := range list.Items {
		if index >= limit {
			break
		}
		items = append(items, resourceSummary(&list.Items[index]))
	}
	return marshalToolResult(map[string]any{
		"kind":      resource.kind + "List",
		"items":     items,
		"truncated": len(list.Items) > limit,
		"hint":      "Список содержит только метаданные. Укажите name для чтения spec и status.",
	})
}

type podToolSummary struct {
	Name                string                `json:"name"`
	Namespace           string                `json:"namespace"`
	Phase               string                `json:"phase"`
	Node                string                `json:"node,omitempty"`
	Ready               bool                  `json:"ready"`
	Restarts            int32                 `json:"restarts"`
	Labels              map[string]string     `json:"labels,omitempty"`
	Conditions          []podConditionSummary `json:"conditions,omitempty"`
	Containers          []podContainerSummary `json:"containers,omitempty"`
	InitContainers      []podContainerSummary `json:"initContainers,omitempty"`
	EphemeralContainers []podContainerSummary `json:"ephemeralContainers,omitempty"`
}

type podConditionSummary struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

type podContainerSummary struct {
	Name                 string `json:"name"`
	Image                string `json:"image,omitempty"`
	Ready                bool   `json:"ready"`
	Restarts             int32  `json:"restarts"`
	State                string `json:"state"`
	Reason               string `json:"reason,omitempty"`
	Message              string `json:"message,omitempty"`
	ExitCode             int32  `json:"exitCode,omitempty"`
	LastTerminatedReason string `json:"lastTerminatedReason,omitempty"`
	LastExitCode         *int32 `json:"lastExitCode,omitempty"`
}

func (t *toolbox) getPods(ctx context.Context, args podsToolArgs) (string, error) {
	if err := validateNamespaceArg(args.Namespace, true); err != nil {
		return "", err
	}
	if args.Limit < 0 {
		return "", errors.New("limit не может быть отрицательным")
	}
	limit := args.Limit
	if limit == 0 {
		limit = defaultPodItems
	}
	if limit > maxPodItems {
		limit = maxPodItems
	}
	pods, err := t.clientset.CoreV1().Pods(args.Namespace).List(ctx, metav1.ListOptions{LabelSelector: args.LabelSelector, Limit: maxPodScan + 1})
	if err != nil {
		return "", err
	}
	scanTruncated := len(pods.Items) > maxPodScan
	if scanTruncated {
		pods.Items = pods.Items[:maxPodScan]
	}
	sort.SliceStable(pods.Items, func(i, j int) bool {
		if pods.Items[i].Namespace != pods.Items[j].Namespace {
			return pods.Items[i].Namespace < pods.Items[j].Namespace
		}
		return pods.Items[i].Name < pods.Items[j].Name
	})
	items := make([]podToolSummary, 0, min(limit, len(pods.Items)))
	total := 0
	for index := range pods.Items {
		summary, unhealthy := summarizePod(&pods.Items[index])
		if args.OnlyUnhealthy && !unhealthy {
			continue
		}
		total++
		if len(items) < limit {
			items = append(items, summary)
		}
	}
	return marshalToolResult(map[string]any{
		"items":            items,
		"total":            total,
		"truncated":        total > limit,
		"scanLimitReached": scanTruncated,
	})
}

func summarizePod(pod *corev1.Pod) (podToolSummary, bool) {
	phase := string(pod.Status.Phase)
	summary := podToolSummary{
		Name:      pod.Name,
		Namespace: pod.Namespace,
		Phase:     phase,
		Node:      pod.Spec.NodeName,
		Labels:    pod.Labels,
		Restarts:  podRestarts(pod.Status.ContainerStatuses),
	}
	readyConditionSeen := false
	readyCondition := true
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodReady {
			readyConditionSeen = true
			readyCondition = condition.Status == corev1.ConditionTrue
		}
		summary.Conditions = append(summary.Conditions, podConditionSummary{
			Type:    string(condition.Type),
			Status:  string(condition.Status),
			Reason:  condition.Reason,
			Message: condition.Message,
		})
	}
	regularNames, regularImages := podSpecContainers(pod.Spec.Containers)
	initNames, initImages := podSpecContainers(pod.Spec.InitContainers)
	ephemeralNames, ephemeralImages := podEphemeralContainers(pod.Spec.EphemeralContainers)
	summary.Containers = summarizePodContainers(regularNames, regularImages, pod.Status.ContainerStatuses)
	summary.InitContainers = summarizePodContainers(initNames, initImages, pod.Status.InitContainerStatuses)
	summary.EphemeralContainers = summarizePodContainers(ephemeralNames, ephemeralImages, pod.Status.EphemeralContainerStatuses)

	ready := len(summary.Containers) > 0
	for _, container := range summary.Containers {
		if !container.Ready || container.State != "running" {
			ready = false
		}
	}
	if readyConditionSeen {
		ready = readyCondition
	}
	summary.Ready = ready
	unhealthy := phase != string(corev1.PodRunning) && phase != string(corev1.PodSucceeded)
	if readyConditionSeen && !readyCondition && phase != string(corev1.PodSucceeded) {
		unhealthy = true
	}
	for _, container := range summary.Containers {
		switch {
		case container.State == "waiting" || container.State == "not_created":
			unhealthy = true
		case container.State == "terminated" && phase != string(corev1.PodSucceeded):
			unhealthy = true
		case phase == string(corev1.PodRunning) && !container.Ready:
			unhealthy = true
		}
	}
	for _, container := range summary.InitContainers {
		if container.State == "waiting" && container.Reason != "PodInitializing" {
			unhealthy = true
		}
		if container.State == "terminated" && container.ExitCode != 0 {
			unhealthy = true
		}
	}
	for _, container := range summary.EphemeralContainers {
		if container.State == "waiting" || container.State == "not_created" {
			unhealthy = true
		}
		if container.State == "terminated" && container.ExitCode != 0 {
			unhealthy = true
		}
	}
	return summary, unhealthy
}

func podRestarts(statuses []corev1.ContainerStatus) int32 {
	var restarts int32
	for _, status := range statuses {
		restarts += status.RestartCount
	}
	return restarts
}

func podSpecContainers(containers []corev1.Container) ([]string, map[string]string) {
	names := make([]string, 0, len(containers))
	images := make(map[string]string, len(containers))
	for _, container := range containers {
		names = append(names, container.Name)
		images[container.Name] = container.Image
	}
	return names, images
}

func podEphemeralContainers(containers []corev1.EphemeralContainer) ([]string, map[string]string) {
	names := make([]string, 0, len(containers))
	images := make(map[string]string, len(containers))
	for _, container := range containers {
		names = append(names, container.Name)
		images[container.Name] = container.Image
	}
	return names, images
}

func summarizePodContainers(names []string, images map[string]string, statuses []corev1.ContainerStatus) []podContainerSummary {
	statusByName := make(map[string]corev1.ContainerStatus, len(statuses))
	for _, status := range statuses {
		statusByName[status.Name] = status
	}
	result := make([]podContainerSummary, 0, len(names))
	for _, name := range names {
		item := podContainerSummary{Name: name, Image: images[name], State: "not_created"}
		status, ok := statusByName[name]
		if !ok {
			result = append(result, item)
			continue
		}
		item.Image = status.Image
		if item.Image == "" {
			item.Image = images[name]
		}
		item.Ready = status.Ready
		item.Restarts = status.RestartCount
		switch {
		case status.State.Running != nil:
			item.State = "running"
		case status.State.Waiting != nil:
			item.State = "waiting"
			item.Reason = status.State.Waiting.Reason
			item.Message = status.State.Waiting.Message
		case status.State.Terminated != nil:
			item.State = "terminated"
			item.Reason = status.State.Terminated.Reason
			item.Message = status.State.Terminated.Message
			item.ExitCode = status.State.Terminated.ExitCode
		default:
			item.State = "unknown"
		}
		if status.LastTerminationState.Terminated != nil {
			item.LastTerminatedReason = status.LastTerminationState.Terminated.Reason
			code := status.LastTerminationState.Terminated.ExitCode
			item.LastExitCode = &code
		}
		result = append(result, item)
	}
	return result
}

func (t *toolbox) resolveResource(kind string) (toolResource, error) {
	key := strings.ToLower(strings.TrimSpace(kind))
	if key == "" {
		return toolResource{}, errors.New("kind обязателен")
	}
	if isSecretResourceKey(key) {
		return toolResource{}, errors.New("Secret запрещён: инструменты Kuberfix не читают секреты")
	}
	t.once.Do(t.loadResources)
	if t.indexErr != nil {
		return toolResource{}, t.indexErr
	}
	if candidates := t.ambiguous[key]; len(candidates) > 0 {
		return toolResource{}, fmt.Errorf("kind %q неоднозначен; укажите group/resource: %s", key, strings.Join(candidates, ", "))
	}
	resource, ok := t.index[key]
	if !ok {
		return toolResource{}, fmt.Errorf("ресурс %q не найден или недоступен; проверьте kind и права API", key)
	}
	return resource, nil
}

func (t *toolbox) loadResources() {
	lists, err := t.discovery.ServerPreferredResources()
	if err != nil && len(lists) == 0 {
		t.indexErr = fmt.Errorf("discovery Kubernetes API: %w", err)
		return
	}
	t.index, t.ambiguous = buildToolResourceIndex(lists)
	if len(t.index) == 0 {
		t.indexErr = errors.New("Kubernetes API не вернул доступных ресурсов")
	}
}

func buildToolResourceIndex(lists []*metav1.APIResourceList) (map[string]toolResource, map[string][]string) {
	index := make(map[string]toolResource)
	ambiguous := make(map[string][]string)
	add := func(key string, resource toolResource, label string) {
		key = strings.ToLower(strings.TrimSpace(key))
		if key == "" {
			return
		}
		existing, ok := index[key]
		if !ok {
			index[key] = resource
			return
		}
		if existing.gvr == resource.gvr {
			return
		}
		if len(ambiguous[key]) == 0 {
			ambiguous[key] = []string{existing.label}
		}
		for _, candidate := range ambiguous[key] {
			if candidate == label {
				return
			}
		}
		ambiguous[key] = append(ambiguous[key], label)
	}
	for _, list := range lists {
		if list == nil {
			continue
		}
		gv, err := schema.ParseGroupVersion(list.GroupVersion)
		if err != nil {
			continue
		}
		for _, apiResource := range list.APIResources {
			if isForbiddenToolResource(apiResource.Name, apiResource.Kind) {
				continue
			}
			resource := toolResource{
				gvr:        schema.GroupVersionResource{Group: gv.Group, Version: gv.Version, Resource: apiResource.Name},
				kind:       apiResource.Kind,
				namespaced: apiResource.Namespaced,
			}
			label := apiResource.Name
			if gv.Group != "" {
				label = gv.Group + "/" + label
			}
			resource.label = label
			keys := []string{apiResource.Kind, apiResource.Name}
			if gv.Group != "" {
				keys = append(keys, gv.Group+"/"+apiResource.Kind, gv.Group+"/"+apiResource.Name)
			}
			keys = append(keys, apiResource.ShortNames...)
			for _, key := range keys {
				add(key, resource, label)
			}
		}
	}
	for key, candidates := range ambiguous {
		sort.Strings(candidates)
		ambiguous[key] = candidates
	}
	return index, ambiguous
}

func isForbiddenToolResource(resourceName, kind string) bool {
	if strings.Contains(resourceName, "/") {
		return true
	}
	name := strings.ToLower(resourceName)
	resourceKind := strings.ToLower(kind)
	return name == "secrets" || name == "secret" || resourceKind == "secret"
}

func isSecretResourceKey(key string) bool {
	for _, part := range strings.Split(strings.ToLower(key), "/") {
		if part == "secret" || part == "secrets" {
			return true
		}
	}
	return false
}

func validateNamespaceArg(namespace string, namespaced bool) error {
	if namespace == "" {
		return nil
	}
	if !namespaced {
		return errors.New("namespace нельзя указывать для cluster-scoped ресурса")
	}
	if problems := validation.IsDNS1123Label(namespace); len(problems) > 0 {
		return fmt.Errorf("некорректный namespace: %s", strings.Join(problems, "; "))
	}
	return nil
}

func validateResourceName(name string) error {
	if problems := validation.IsDNS1123Subdomain(name); len(problems) > 0 {
		return fmt.Errorf("некорректное имя ресурса: %s", strings.Join(problems, "; "))
	}
	return nil
}

func (t *toolbox) dynamicResource(resource toolResource, namespace string) dynamic.ResourceInterface {
	client := t.dynamic.Resource(resource.gvr)
	if !resource.namespaced {
		return client
	}
	return client.Namespace(namespace)
}

func compactObject(object *unstructured.Unstructured) {
	unstructured.RemoveNestedField(object.Object, "metadata", "managedFields")
	if annotations, found, err := unstructured.NestedStringMap(object.Object, "metadata", "annotations"); err == nil && found {
		delete(annotations, "kubectl.kubernetes.io/last-applied-configuration")
		if len(annotations) == 0 {
			unstructured.RemoveNestedField(object.Object, "metadata", "annotations")
		} else {
			_ = unstructured.SetNestedStringMap(object.Object, annotations, "metadata", "annotations")
		}
	}
}

func resourceSummary(object *unstructured.Unstructured) map[string]any {
	metadata := map[string]any{}
	for _, key := range []string{"name", "namespace", "labels", "creationTimestamp", "deletionTimestamp"} {
		value, found, err := unstructured.NestedFieldCopy(object.Object, "metadata", key)
		if err == nil && found {
			metadata[key] = value
		}
	}
	return map[string]any{
		"apiVersion": object.GetAPIVersion(),
		"kind":       object.GetKind(),
		"metadata":   metadata,
	}
}

func marshalToolResult(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("сериализовать результат: %w", err)
	}
	if len(encoded) > maxToolOutputBytes {
		return "", fmt.Errorf("результат %d байт больше лимита %d; уточните name, namespace, labelSelector или limit", len(encoded), maxToolOutputBytes)
	}
	return string(encoded), nil
}

func (t *toolbox) getEvents(ctx context.Context, args eventsToolArgs) (string, error) {
	if err := validateNamespaceArg(args.Namespace, true); err != nil {
		return "", err
	}
	if args.Limit < 0 {
		return "", errors.New("limit не может быть отрицательным")
	}
	if args.SinceMinutes < 0 || args.SinceMinutes > maxEventLookback {
		return "", fmt.Errorf("sinceMinutes должен быть от 0 до %d", maxEventLookback)
	}
	limit := args.Limit
	if limit == 0 {
		limit = 30
	}
	if limit > 100 {
		limit = 100
	}
	options := metav1.ListOptions{Limit: maxEventScan + 1}
	if args.Name != "" {
		if err := validateResourceName(args.Name); err != nil {
			return "", err
		}
		options.FieldSelector = fields.OneTermEqualSelector("involvedObject.name", args.Name).String()
	}
	events, err := t.clientset.CoreV1().Events(args.Namespace).List(ctx, options)
	if err != nil {
		return "", err
	}
	scanTruncated := len(events.Items) > maxEventScan
	if scanTruncated {
		events.Items = events.Items[:maxEventScan]
	}
	now := time.Now()
	since := time.Duration(args.SinceMinutes) * time.Minute
	kind := strings.ToLower(strings.TrimSpace(args.Kind))
	name := strings.ToLower(strings.TrimSpace(args.Name))
	reason := strings.ToLower(strings.TrimSpace(args.Reason))
	matching := make([]corev1.Event, 0, len(events.Items))
	for _, event := range events.Items {
		if kind != "" && strings.ToLower(event.InvolvedObject.Kind) != kind {
			continue
		}
		if name != "" && strings.ToLower(event.InvolvedObject.Name) != name {
			continue
		}
		if reason != "" && !strings.Contains(strings.ToLower(event.Reason), reason) {
			continue
		}
		if since > 0 && now.Sub(eventLastTime(event)) > since {
			continue
		}
		matching = append(matching, event)
	}
	sort.SliceStable(matching, func(i, j int) bool {
		return eventLastTime(matching[i]).After(eventLastTime(matching[j]))
	})
	total := len(matching)
	if len(matching) > limit {
		matching = matching[:limit]
	}
	items := make([]map[string]any, 0, len(matching))
	for index := range matching {
		event := &matching[index]
		items = append(items, map[string]any{
			"type":           event.Type,
			"reason":         event.Reason,
			"message":        event.Message,
			"count":          event.Count,
			"firstTimestamp": eventFirstTime(*event).Format(time.RFC3339),
			"lastTimestamp":  eventLastTime(*event).Format(time.RFC3339),
			"namespace":      event.Namespace,
			"involvedObject": map[string]any{
				"kind":      event.InvolvedObject.Kind,
				"namespace": event.InvolvedObject.Namespace,
				"name":      event.InvolvedObject.Name,
				"uid":       event.InvolvedObject.UID,
			},
			"source": event.Source.Component,
		})
	}
	return marshalToolResult(map[string]any{
		"items":            items,
		"total":            total,
		"truncated":        total > limit,
		"scanLimitReached": scanTruncated,
	})
}

func eventFirstTime(event corev1.Event) time.Time {
	if !event.FirstTimestamp.IsZero() {
		return event.FirstTimestamp.Time
	}
	if !event.EventTime.IsZero() {
		return event.EventTime.Time
	}
	return event.CreationTimestamp.Time
}

func eventLastTime(event corev1.Event) time.Time {
	var result time.Time
	for _, candidate := range []time.Time{
		event.LastTimestamp.Time,
		event.EventTime.Time,
		event.CreationTimestamp.Time,
	} {
		if candidate.After(result) {
			result = candidate
		}
	}
	if event.Series != nil && event.Series.LastObservedTime.After(result) {
		result = event.Series.LastObservedTime.Time
	}
	return result
}

func (t *toolbox) getLogs(ctx context.Context, args logsToolArgs) (string, error) {
	if err := validateNamespaceArg(args.Namespace, true); err != nil {
		return "", err
	}
	if args.Namespace == "" {
		return "", errors.New("namespace обязателен")
	}
	if err := validateResourceName(args.Pod); err != nil {
		return "", err
	}
	if args.TailLines < 0 {
		return "", errors.New("tailLines не может быть отрицательным")
	}
	if args.SinceSeconds < 0 || args.SinceSeconds > maxLogSinceSeconds {
		return "", fmt.Errorf("sinceSeconds должен быть от 0 до %d", maxLogSinceSeconds)
	}
	tailLines := args.TailLines
	if tailLines == 0 {
		tailLines = defaultLogLines
	}
	if tailLines > maxLogLines {
		tailLines = maxLogLines
	}
	tailLines64 := int64(tailLines)
	pod, err := t.clientset.CoreV1().Pods(args.Namespace).Get(ctx, args.Pod, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	containers := podContainerNames(pod)
	container := args.Container
	if container == "" {
		if len(pod.Spec.Containers) != 1 {
			return "", fmt.Errorf("в поде несколько контейнеров; укажите container из списка: %s", strings.Join(containers, ", "))
		}
		container = pod.Spec.Containers[0].Name
	}
	if !containsString(containers, container) {
		return "", fmt.Errorf("контейнер %q не найден; доступны: %s", container, strings.Join(containers, ", "))
	}
	options := &corev1.PodLogOptions{
		Container: container,
		Previous:  args.Previous,
		TailLines: &tailLines64,
	}
	if args.SinceSeconds > 0 {
		since := int64(args.SinceSeconds)
		options.SinceSeconds = &since
	}
	reader, err := t.clientset.CoreV1().Pods(args.Namespace).GetLogs(args.Pod, options).Stream(ctx)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	raw, err := io.ReadAll(io.LimitReader(reader, maxLogBytes+1))
	if err != nil {
		return "", err
	}
	truncated := len(raw) > maxLogBytes
	if truncated {
		raw = raw[:maxLogBytes]
	}
	return marshalLogToolResult(args.Pod, container, args.Previous, strings.ToValidUTF8(string(raw), "\uFFFD"), truncated)
}

func marshalLogToolResult(pod, container string, previous bool, logs string, truncated bool) (string, error) {
	for {
		encoded, err := json.Marshal(map[string]any{
			"pod":       pod,
			"container": container,
			"previous":  previous,
			"logs":      logs,
			"truncated": truncated,
		})
		if err != nil {
			return "", fmt.Errorf("сериализовать логи: %w", err)
		}
		if len(encoded) <= maxToolOutputBytes {
			return string(encoded), nil
		}
		if logs == "" {
			return "", errors.New("логи не помещаются в лимит результата даже после сокращения")
		}
		logs = strings.ToValidUTF8(logs[:len(logs)/2], "\uFFFD")
		truncated = true
	}
}

func podContainerNames(pod *corev1.Pod) []string {
	names := make([]string, 0, len(pod.Spec.Containers)+len(pod.Spec.InitContainers))
	for _, container := range pod.Spec.Containers {
		names = append(names, container.Name)
	}
	for _, container := range pod.Spec.InitContainers {
		names = append(names, container.Name)
	}
	for _, container := range pod.Spec.EphemeralContainers {
		names = append(names, container.Name)
	}
	return names
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
