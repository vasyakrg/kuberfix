package cluster

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes"
)

const (
	metricsHistoryWindow   = 24 * time.Hour
	metricsHistoryStep     = 5 * time.Minute
	prometheusQueryTimeout = 8 * time.Second
)

var (
	prometheusCPUQueries = []string{
		`100 * (1 - avg(rate(node_cpu_seconds_total{mode="idle"}[5m])))`,
		`100 * sum(rate(container_cpu_usage_seconds_total{container!="",pod!=""}[5m])) / sum(kube_node_status_allocatable{resource="cpu"})`,
	}
	prometheusMemoryQueries = []string{
		`100 * (1 - sum(node_memory_MemAvailable_bytes) / sum(node_memory_MemTotal_bytes))`,
		`100 * sum(container_memory_working_set_bytes{container!="",pod!=""}) / sum(kube_node_status_allocatable{resource="memory"})`,
	}
)

type prometheusTarget struct {
	namespace string
	name      string
	port      string
}

type prometheusRangeResponse struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Data   struct {
		Result []struct {
			Values [][]json.RawMessage `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

func newMetricsHistory() MetricsHistory {
	return MetricsHistory{
		WindowHours: int(metricsHistoryWindow / time.Hour),
		StepMinutes: int(metricsHistoryStep / time.Minute),
		CPU:         []float64{},
		Memory:      []float64{},
	}
}

// loadMetricsHistory queries Prometheus through the Kubernetes API service
// proxy. Absence or failure of Prometheus never fails the cluster snapshot.
func loadMetricsHistory(ctx context.Context, clientset kubernetes.Interface, services []corev1.Service) MetricsHistory {
	history := newMetricsHistory()
	target, ok := findPrometheusService(services)
	if !ok {
		history.Detail = "Prometheus не обнаружен в кластере"
		return history
	}
	history.Source = target.namespace + "/" + target.name

	queryCtx, cancel := context.WithTimeout(ctx, prometheusQueryTimeout)
	defer cancel()
	end := time.Now().UTC()
	start := end.Add(-metricsHistoryWindow)

	cpu, err := queryPrometheusMetric(queryCtx, clientset, target, prometheusCPUQueries, start, end)
	if err != nil {
		history.Detail = "Prometheus не ответил на запрос истории CPU"
		return history
	}
	memory, err := queryPrometheusMetric(queryCtx, clientset, target, prometheusMemoryQueries, start, end)
	if err != nil {
		history.Detail = "Prometheus не ответил на запрос истории памяти"
		return history
	}
	if len(cpu) == 0 || len(memory) == 0 {
		history.Detail = "Prometheus не вернул метрики CPU и памяти"
		return history
	}
	cpu = clampPercent(cpu)
	memory = clampPercent(memory)
	history.CPU = cpu
	history.Memory = memory
	history.Available = true
	return history
}

func queryPrometheusMetric(ctx context.Context, clientset kubernetes.Interface, target prometheusTarget, queries []string, start, end time.Time) ([]float64, error) {
	var lastErr error
	for _, query := range queries {
		values, err := queryPrometheusRange(ctx, clientset, target, query, start, end)
		if err != nil {
			lastErr = err
			continue
		}
		if len(values) > 0 {
			return values, nil
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return []float64{}, nil
}

func clampPercent(values []float64) []float64 {
	for index, value := range values {
		if value < 0 {
			values[index] = 0
		} else if value > 100 {
			values[index] = 100
		}
	}
	return values
}

func queryPrometheusRange(ctx context.Context, clientset kubernetes.Interface, target prometheusTarget, query string, start, end time.Time) ([]float64, error) {
	params := map[string]string{
		"query": query,
		"start": strconv.FormatInt(start.Unix(), 10),
		"end":   strconv.FormatInt(end.Unix(), 10),
		"step":  strconv.FormatInt(int64(metricsHistoryStep.Seconds()), 10),
	}
	raw, err := clientset.CoreV1().Services(target.namespace).ProxyGet(
		"http", target.name, target.port, "/api/v1/query_range", params,
	).DoRaw(ctx)
	if err != nil {
		return nil, err
	}
	return parsePrometheusRange(raw)
}

func parsePrometheusRange(raw []byte) ([]float64, error) {
	var response prometheusRangeResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, err
	}
	if response.Status != "success" {
		if response.Error != "" {
			return nil, errors.New(response.Error)
		}
		return nil, errors.New("Prometheus вернул ошибку")
	}
	if len(response.Data.Result) == 0 {
		return []float64{}, nil
	}
	values := make([]float64, 0, len(response.Data.Result[0].Values))
	for _, pair := range response.Data.Result[0].Values {
		if len(pair) < 2 {
			continue
		}
		var rawValue string
		if err := json.Unmarshal(pair[1], &rawValue); err != nil {
			continue
		}
		value, err := strconv.ParseFloat(rawValue, 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			continue
		}
		values = append(values, math.Round(value*100)/100)
	}
	return values, nil
}

func findPrometheusService(services []corev1.Service) (prometheusTarget, bool) {
	var best prometheusTarget
	bestScore := -1
	for _, service := range services {
		if !isPrometheusService(service) {
			continue
		}
		port, portName, ok := prometheusServicePort(service)
		if !ok {
			continue
		}
		score := 0
		if service.Spec.ClusterIP != "" && service.Spec.ClusterIP != "None" {
			score += 12
		}
		if service.Labels["app.kubernetes.io/name"] == "prometheus" {
			score += 4
		}
		if strings.EqualFold(portName, "http-web") || strings.EqualFold(portName, "web") {
			score += 2
		}
		if port == "9090" {
			score += 3
		}
		if service.Namespace == "monitoring" {
			score += 1
		}
		if score > bestScore {
			best = prometheusTarget{namespace: service.Namespace, name: service.Name, port: port}
			bestScore = score
		}
	}
	return best, bestScore >= 0
}

func isPrometheusService(service corev1.Service) bool {
	name := strings.ToLower(service.Name)
	for _, excluded := range []string{"alertmanager", "operator", "node-exporter", "kubelet", "coredns", "adapter", "exporter"} {
		if strings.Contains(name, excluded) {
			return false
		}
	}
	if strings.EqualFold(service.Labels["app.kubernetes.io/name"], "prometheus") || strings.EqualFold(service.Labels["app"], "prometheus") {
		return true
	}
	return strings.Contains(name, "prometheus")
}

func prometheusServicePort(service corev1.Service) (string, string, bool) {
	for _, port := range service.Spec.Ports {
		name := strings.ToLower(port.Name)
		if port.Port == 9090 || name == "http-web" || name == "web" {
			return strconv.Itoa(int(port.Port)), port.Name, true
		}
	}
	return "", "", false
}
