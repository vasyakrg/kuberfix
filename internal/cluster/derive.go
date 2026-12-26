package cluster

import (
	"fmt"
	"sort"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
)

type podUsage struct {
	cpuMilli    int64
	memoryBytes int64
}

type snapshotInput struct {
	contextName   string
	clusterName   string
	region        string
	kubeVersion   string
	ciliumVersion string
	nodes         []corev1.Node
	pods          []corev1.Pod
	deployments   []appsv1.Deployment
	statefulSets  []appsv1.StatefulSet
	daemonSets    []appsv1.DaemonSet
	jobs          []batchv1.Job
	events        []corev1.Event
	pvcs          []corev1.PersistentVolumeClaim
	inventory     Inventory
	podUsage      map[string]podUsage
}

func buildSnapshot(in snapshotInput) *Snapshot {
	now := time.Now()
	workloads := buildWorkloads(in, now)
	issues := buildIssues(in.contextName, workloads, in.nodes, now)
	health := HealthHealthy
	for _, issue := range issues {
		if issue.Severity == SeverityCritical {
			health = HealthCritical
			break
		}
		health = HealthDegraded
	}

	nodesReady := 0
	for _, node := range in.nodes {
		if nodeReady(node) {
			nodesReady++
		}
	}
	podsReady := 0
	for _, pod := range in.pods {
		if podReady(pod) {
			podsReady++
		}
	}

	ciliumVersion := in.ciliumVersion
	if ciliumVersion == "" {
		ciliumVersion = "—"
	}
	kubeVersion := in.kubeVersion
	if kubeVersion == "" {
		kubeVersion = "—"
	}

	context := ClusterContext{
		ID:               in.contextName,
		Name:             in.contextName,
		Cluster:          in.clusterName,
		Region:           in.region,
		KubeVersion:      kubeVersion,
		CiliumVersion:    ciliumVersion,
		NodesReady:       nodesReady,
		NodesTotal:       len(in.nodes),
		PodsReady:        podsReady,
		PodsTotal:        len(in.pods),
		Health:           health,
		Capacity:         calculateCapacity(in),
		Inventory:        in.inventory,
		TrafficAvailable: false,
		TrafficSeries:    TrafficSeries{Allowed: []int{}, Dropped: []int{}},
		TopPairs:         []TopPair{},
		History:          newMetricsHistory(),
	}

	return &Snapshot{
		Context:          context,
		Workloads:        workloads,
		Issues:           issues,
		Events:           buildEvents(in.events, now),
		Flows:            []Flow{},
		TrafficAvailable: false,
		GeneratedAt:      now,
		Warnings:         []string{},
	}
}

func buildWorkloads(in snapshotInput, now time.Time) []Workload {
	workloads := make([]Workload, 0, len(in.deployments)+len(in.statefulSets)+len(in.daemonSets)+len(in.jobs))
	for _, deployment := range in.deployments {
		pods := matchingPods(in.pods, deployment.Namespace, deployment.Spec.Selector)
		desired := 1
		if deployment.Spec.Replicas != nil {
			desired = int(*deployment.Spec.Replicas)
		}
		workload := Workload{
			ID:         "Deployment/" + deployment.Namespace + "/" + deployment.Name,
			ContextID:  in.contextName,
			Name:       deployment.Name,
			Namespace:  deployment.Namespace,
			Kind:       "Deployment",
			Ready:      int(deployment.Status.ReadyReplicas),
			Desired:    desired,
			Image:      firstImage(deployment.Spec.Template.Spec.Containers),
			Updated:    humanAge(deployment.CreationTimestamp.Time, now),
			Conditions: deploymentConditions(deployment.Status.Conditions),
		}
		workload.Status = workloadStatus(workload, deploymentDeadlineExceeded(deployment.Status.Conditions))
		applyPodDetails(&workload, pods, in.podUsage, now)
		workloads = append(workloads, workload)
	}
	for _, statefulSet := range in.statefulSets {
		pods := matchingPods(in.pods, statefulSet.Namespace, statefulSet.Spec.Selector)
		desired := 1
		if statefulSet.Spec.Replicas != nil {
			desired = int(*statefulSet.Spec.Replicas)
		}
		workload := Workload{
			ID:         "StatefulSet/" + statefulSet.Namespace + "/" + statefulSet.Name,
			ContextID:  in.contextName,
			Name:       statefulSet.Name,
			Namespace:  statefulSet.Namespace,
			Kind:       "StatefulSet",
			Ready:      int(statefulSet.Status.ReadyReplicas),
			Desired:    desired,
			Image:      firstImage(statefulSet.Spec.Template.Spec.Containers),
			Updated:    humanAge(statefulSet.CreationTimestamp.Time, now),
			Conditions: statefulSetConditions(statefulSet.Status.Conditions),
		}
		workload.Status = workloadStatus(workload, false)
		applyPodDetails(&workload, pods, in.podUsage, now)
		workloads = append(workloads, workload)
	}
	for _, daemonSet := range in.daemonSets {
		pods := matchingPods(in.pods, daemonSet.Namespace, daemonSet.Spec.Selector)
		workload := Workload{
			ID:         "DaemonSet/" + daemonSet.Namespace + "/" + daemonSet.Name,
			ContextID:  in.contextName,
			Name:       daemonSet.Name,
			Namespace:  daemonSet.Namespace,
			Kind:       "DaemonSet",
			Ready:      int(daemonSet.Status.NumberReady),
			Desired:    int(daemonSet.Status.DesiredNumberScheduled),
			Image:      firstImage(daemonSet.Spec.Template.Spec.Containers),
			Updated:    humanAge(daemonSet.CreationTimestamp.Time, now),
			Conditions: daemonSetConditions(daemonSet.Status.Conditions),
		}
		workload.Status = daemonSetStatus(daemonSet)
		applyPodDetails(&workload, pods, in.podUsage, now)
		workloads = append(workloads, workload)
	}
	for _, job := range in.jobs {
		pods := matchingPods(in.pods, job.Namespace, job.Spec.Selector)
		ready := 0
		status := "Progressing"
		for _, condition := range job.Status.Conditions {
			if condition.Status != corev1.ConditionTrue {
				continue
			}
			switch condition.Type {
			case batchv1.JobComplete:
				ready = 1
				status = "Healthy"
			case batchv1.JobFailed:
				status = "Degraded"
			}
		}
		workload := Workload{
			ID:         "Job/" + job.Namespace + "/" + job.Name,
			ContextID:  in.contextName,
			Name:       job.Name,
			Namespace:  job.Namespace,
			Kind:       "Job",
			Ready:      ready,
			Desired:    1,
			Status:     status,
			Image:      firstImage(job.Spec.Template.Spec.Containers),
			Updated:    humanAge(job.CreationTimestamp.Time, now),
			Conditions: jobConditions(job.Status.Conditions),
		}
		applyPodDetails(&workload, pods, in.podUsage, now)
		workloads = append(workloads, workload)
	}
	sort.Slice(workloads, func(i, j int) bool {
		if workloads[i].Namespace != workloads[j].Namespace {
			return workloads[i].Namespace < workloads[j].Namespace
		}
		if workloads[i].Kind != workloads[j].Kind {
			return workloads[i].Kind < workloads[j].Kind
		}
		return workloads[i].Name < workloads[j].Name
	})
	return workloads
}

func workloadStatus(workload Workload, deadlineExceeded bool) string {
	if workload.Ready >= workload.Desired {
		return "Healthy"
	}
	if deadlineExceeded {
		return "Degraded"
	}
	badPod := false
	for _, pod := range workload.Pods {
		if pod.Status == "CrashLoopBackOff" || pod.Status == "ImagePullBackOff" || pod.Status == "Failed" {
			badPod = true
			break
		}
	}
	if badPod {
		return "Degraded"
	}
	return "Progressing"
}

func deploymentDeadlineExceeded(items []appsv1.DeploymentCondition) bool {
	for _, item := range items {
		if item.Type == appsv1.DeploymentProgressing && item.Reason == "ProgressDeadlineExceeded" {
			return true
		}
	}
	return false
}

func daemonSetStatus(daemonSet appsv1.DaemonSet) string {
	if daemonSet.Status.DesiredNumberScheduled == 0 || daemonSet.Status.NumberReady >= daemonSet.Status.DesiredNumberScheduled {
		return "Healthy"
	}
	return "Degraded"
}

func deploymentConditions(items []appsv1.DeploymentCondition) []Condition {
	result := make([]Condition, 0, len(items))
	for _, item := range items {
		result = append(result, Condition{Type: string(item.Type), Status: string(item.Status), Reason: item.Reason, Message: item.Message})
	}
	return result
}

func statefulSetConditions(items []appsv1.StatefulSetCondition) []Condition {
	result := make([]Condition, 0, len(items))
	for _, item := range items {
		result = append(result, Condition{Type: string(item.Type), Status: string(item.Status), Reason: item.Reason, Message: item.Message})
	}
	return result
}

func daemonSetConditions(items []appsv1.DaemonSetCondition) []Condition {
	result := make([]Condition, 0, len(items))
	for _, item := range items {
		result = append(result, Condition{Type: string(item.Type), Status: string(item.Status), Reason: item.Reason, Message: item.Message})
	}
	return result
}

func jobConditions(items []batchv1.JobCondition) []Condition {
	result := make([]Condition, 0, len(items))
	for _, item := range items {
		result = append(result, Condition{Type: string(item.Type), Status: string(item.Status), Reason: item.Reason, Message: item.Message})
	}
	return result
}

func applyPodDetails(workload *Workload, pods []*corev1.Pod, usage map[string]podUsage, now time.Time) {
	workload.Pods = make([]PodInfo, 0, len(pods))
	var usedCPU, usedMemory, limitCPU, limitMemory int64
	hasMetrics := false
	totalRestarts := 0
	for _, pod := range pods {
		info := podInfo(pod, now)
		workload.Pods = append(workload.Pods, info)
		totalRestarts += info.Restarts
		if metric, ok := usage[pod.Namespace+"/"+pod.Name]; ok {
			hasMetrics = true
			usedCPU += metric.cpuMilli
			usedMemory += metric.memoryBytes
		}
		for _, container := range pod.Spec.Containers {
			cpu := container.Resources.Limits.Cpu()
			if cpu.IsZero() {
				cpu = container.Resources.Requests.Cpu()
			}
			memory := container.Resources.Limits.Memory()
			if memory.IsZero() {
				memory = container.Resources.Requests.Memory()
			}
			limitCPU += cpu.MilliValue()
			limitMemory += memory.Value()
		}
	}
	workload.Restarts = totalRestarts
	if hasMetrics {
		workload.CPU = formatCPU(usedCPU)
		workload.Memory = formatMemory(usedMemory)
		workload.CPUPct = percent(usedCPU, limitCPU)
		workload.MemoryPct = percent(usedMemory, limitMemory)
	} else {
		workload.CPU = "—"
		workload.Memory = "—"
	}
	sort.Slice(workload.Pods, func(i, j int) bool { return workload.Pods[i].Name < workload.Pods[j].Name })
}

func podInfo(pod *corev1.Pod, now time.Time) PodInfo {
	status := string(pod.Status.Phase)
	for _, containerStatus := range pod.Status.ContainerStatuses {
		if containerStatus.State.Waiting != nil && containerStatus.State.Waiting.Reason != "" {
			status = containerStatus.State.Waiting.Reason
			break
		}
	}
	readyContainers := 0
	restarts := 0
	for _, containerStatus := range pod.Status.ContainerStatuses {
		if containerStatus.Ready {
			readyContainers++
		}
		restarts += int(containerStatus.RestartCount)
	}
	started := pod.CreationTimestamp.Time
	if pod.Status.StartTime != nil {
		started = pod.Status.StartTime.Time
	}
	return PodInfo{
		Name:     pod.Name,
		Ready:    fmt.Sprintf("%d/%d", readyContainers, len(pod.Spec.Containers)),
		Status:   status,
		Restarts: restarts,
		Age:      humanAge(started, now),
		Node:     pod.Spec.NodeName,
	}
}

func matchingPods(pods []corev1.Pod, namespace string, selector *metav1.LabelSelector) []*corev1.Pod {
	if selector == nil {
		return []*corev1.Pod{}
	}
	parsed, err := metav1.LabelSelectorAsSelector(selector)
	if err != nil {
		return []*corev1.Pod{}
	}
	var result []*corev1.Pod
	for i := range pods {
		pod := &pods[i]
		if pod.Namespace == namespace && parsed.Matches(labels.Set(pod.Labels)) {
			result = append(result, pod)
		}
	}
	return result
}

func firstImage(containers []corev1.Container) string {
	if len(containers) == 0 {
		return "—"
	}
	return containers[0].Image
}

func buildIssues(contextName string, workloads []Workload, nodes []corev1.Node, now time.Time) []Issue {
	issues := make([]Issue, 0)
	for i := range workloads {
		workload := &workloads[i]
		if workload.Status == "Healthy" || (workload.Kind == "Job" && workload.Status == "Progressing") {
			continue
		}
		badPods := map[string]int{}
		for _, pod := range workload.Pods {
			switch pod.Status {
			case "CrashLoopBackOff", "ImagePullBackOff", "Pending", "Failed":
				badPods[pod.Status]++
			}
		}
		severity := SeverityWarning
		if workload.Ready == 0 || badPods["CrashLoopBackOff"] > 0 || badPods["ImagePullBackOff"] > 0 || badPods["Failed"] > 0 {
			severity = SeverityCritical
		}
		title := fmt.Sprintf("Workload деградировал: %d/%d готовы", workload.Ready, workload.Desired)
		area := AreaWorkload
		if workload.Kind == "Job" && workload.Status == "Degraded" {
			title = "Job завершился с ошибкой"
			area = AreaJob
		} else if badPods["CrashLoopBackOff"] > 0 {
			title = fmt.Sprintf("Rollout застрял: %d пода в CrashLoopBackOff", badPods["CrashLoopBackOff"])
		} else if badPods["ImagePullBackOff"] > 0 {
			title = "Под не стартует: ImagePullBackOff"
		} else if badPods["Pending"] > 0 {
			title = "Под не стартует: Pending"
		}

		evidence := []string{fmt.Sprintf("%d/%d готовы", workload.Ready, workload.Desired)}
		for _, condition := range workload.Conditions {
			if condition.Reason != "" {
				evidence = append(evidence, condition.Reason)
			}
			if len(evidence) >= 4 {
				break
			}
		}
		for _, pod := range workload.Pods {
			if pod.Status == "Running" {
				continue
			}
			evidence = append(evidence, fmt.Sprintf("%s: %s", pod.Name, pod.Status))
			if len(evidence) >= 5 {
				break
			}
		}
		summary := fmt.Sprintf("%s: %d из %d реплик готовы.", workload.Name, workload.Ready, workload.Desired)
		for _, condition := range workload.Conditions {
			if condition.Message != "" {
				summary += " " + condition.Reason + ": " + condition.Message
				break
			}
		}
		issueID := strings.ToLower(workload.Kind) + "-" + workload.Namespace + "-" + workload.Name
		workload.IssueID = issueID
		issues = append(issues, Issue{
			ID:           issueID,
			ContextID:    contextName,
			Severity:     severity,
			Area:         area,
			Title:        title,
			Summary:      summary,
			ResourceKind: workload.Kind,
			Namespace:    workload.Namespace,
			ResourceName: workload.Name,
			Age:          workload.Updated,
			Evidence:     evidence,
		})
	}
	for _, node := range nodes {
		condition := nodeCondition(node, corev1.NodeReady)
		if condition == nil || condition.Status == corev1.ConditionTrue {
			continue
		}
		summary := fmt.Sprintf("Узел %s не принимает новые поды.", node.Name)
		if condition.Message != "" {
			summary = fmt.Sprintf("Узел %s: %s", node.Name, condition.Message)
		}
		issues = append(issues, Issue{
			ID:           "node-" + node.Name,
			ContextID:    contextName,
			Severity:     SeverityCritical,
			Area:         AreaNode,
			Title:        "Узел не Ready",
			Summary:      summary,
			ResourceKind: "Node",
			ResourceName: node.Name,
			Age:          humanAge(condition.LastTransitionTime.Time, now),
			Evidence:     []string{string(condition.Reason), string(condition.Status)},
		})
	}
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Severity != issues[j].Severity {
			return issues[i].Severity == SeverityCritical
		}
		return issues[i].Title < issues[j].Title
	})
	return issues
}

func calculateCapacity(in snapshotInput) Capacity {
	var cpuAllocatable, memoryAllocatable, storageAllocatable int64
	for _, node := range in.nodes {
		cpuAllocatable += node.Status.Allocatable.Cpu().MilliValue()
		memoryAllocatable += node.Status.Allocatable.Memory().Value()
		if quantity, ok := node.Status.Allocatable[corev1.ResourceEphemeralStorage]; ok {
			storageAllocatable += quantity.Value()
		}
	}
	var cpuRequests, memoryRequests int64
	for _, pod := range in.pods {
		if pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed {
			continue
		}
		for _, container := range pod.Spec.Containers {
			cpuRequests += container.Resources.Requests.Cpu().MilliValue()
			memoryRequests += container.Resources.Requests.Memory().Value()
		}
	}
	var storageRequests int64
	for _, pvc := range in.pvcs {
		storageRequests += pvc.Spec.Resources.Requests.Storage().Value()
	}
	return Capacity{
		CPU:     percent(cpuRequests, cpuAllocatable),
		Memory:  percent(memoryRequests, memoryAllocatable),
		Storage: percent(storageRequests, storageAllocatable),
	}
}

func buildEvents(events []corev1.Event, now time.Time) []EventRow {
	type eventWithTime struct {
		event     corev1.Event
		timestamp time.Time
	}
	items := make([]eventWithTime, 0, len(events))
	for _, event := range events {
		items = append(items, eventWithTime{event: event, timestamp: eventTime(event)})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].timestamp.After(items[j].timestamp) })
	if len(items) > 50 {
		items = items[:50]
	}
	rows := make([]EventRow, 0, len(items))
	for _, item := range items {
		event := item.event
		id := string(event.UID)
		if id == "" {
			id = event.Namespace + "/" + event.Name
		}
		rows = append(rows, EventRow{
			ID:        id,
			Time:      item.timestamp.Local().Format("15:04"),
			Type:      event.Type,
			Namespace: event.Namespace,
			Object:    event.InvolvedObject.Kind + "/" + event.InvolvedObject.Name,
			Message:   event.Message,
			Count:     int(event.Count),
		})
	}
	return rows
}

func eventTime(event corev1.Event) time.Time {
	if !event.LastTimestamp.IsZero() {
		return event.LastTimestamp.Time
	}
	if !event.EventTime.IsZero() {
		return event.EventTime.Time
	}
	if !event.FirstTimestamp.IsZero() {
		return event.FirstTimestamp.Time
	}
	return event.CreationTimestamp.Time
}

func formatCPU(milli int64) string {
	if milli < 1000 {
		return fmt.Sprintf("%dm", milli)
	}
	return fmt.Sprintf("%.1f", float64(milli)/1000)
}

func formatMemory(bytes int64) string {
	if bytes >= 1<<30 {
		return fmt.Sprintf("%.1f Gi", float64(bytes)/float64(1<<30))
	}
	return fmt.Sprintf("%d Mi", bytes/(1<<20))
}

func percent(value, total int64) int {
	if total <= 0 || value <= 0 {
		return 0
	}
	pct := int(float64(value) / float64(total) * 100)
	if pct > 100 {
		return 100
	}
	return pct
}

func humanAge(value, now time.Time) string {
	if value.IsZero() {
		return "—"
	}
	age := now.Sub(value)
	if age < time.Minute {
		return "только что"
	}
	if age < time.Hour {
		return fmt.Sprintf("%d мин", int(age.Minutes()))
	}
	if age < 24*time.Hour {
		return fmt.Sprintf("%d ч", int(age.Hours()))
	}
	return fmt.Sprintf("%d д", int(age.Hours()/24))
}

func nodeCondition(node corev1.Node, conditionType corev1.NodeConditionType) *corev1.NodeCondition {
	for i := range node.Status.Conditions {
		if node.Status.Conditions[i].Type == conditionType {
			return &node.Status.Conditions[i]
		}
	}
	return nil
}

func nodeReady(node corev1.Node) bool {
	condition := nodeCondition(node, corev1.NodeReady)
	return condition != nil && condition.Status == corev1.ConditionTrue
}

func podReady(pod corev1.Pod) bool {
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodReady {
			return condition.Status == corev1.ConditionTrue
		}
	}
	return false
}
