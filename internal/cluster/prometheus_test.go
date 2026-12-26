package cluster

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestFindPrometheusService(t *testing.T) {
	services := []corev1.Service{
		{ObjectMeta: metav1.ObjectMeta{Name: "monitoring-prometheus-node-exporter", Namespace: "monitoring"}, Spec: corev1.ServiceSpec{Ports: []corev1.ServicePort{{Name: "http-metrics", Port: 9100}}}},
		{ObjectMeta: metav1.ObjectMeta{Name: "monitoring-prometheus-operator", Namespace: "monitoring"}, Spec: corev1.ServiceSpec{Ports: []corev1.ServicePort{{Name: "https", Port: 443}}}},
		{ObjectMeta: metav1.ObjectMeta{Name: "prometheus-operated", Namespace: "monitoring", Labels: map[string]string{"app.kubernetes.io/name": "prometheus"}}, Spec: corev1.ServiceSpec{ClusterIP: "None", Ports: []corev1.ServicePort{{Name: "http-web", Port: 9090}}}},
		{ObjectMeta: metav1.ObjectMeta{Name: "monitoring-prometheus", Namespace: "monitoring"}, Spec: corev1.ServiceSpec{ClusterIP: "10.0.0.10", Ports: []corev1.ServicePort{{Name: "http-web", Port: 9090}}}},
	}
	target, ok := findPrometheusService(services)
	if !ok {
		t.Fatal("Prometheus service not found")
	}
	if target.namespace != "monitoring" || target.name != "monitoring-prometheus" || target.port != "9090" {
		t.Fatalf("target = %+v", target)
	}
}

func TestParsePrometheusRange(t *testing.T) {
	raw := []byte(`{"status":"success","data":{"resultType":"matrix","result":[{"values":[[1700000000,"9.1234"],[1700000300,"NaN"],[1700000600,"42.6"]]}]}}`)
	values, err := parsePrometheusRange(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 2 || values[0] != 9.12 || values[1] != 42.6 {
		t.Fatalf("values = %v", values)
	}
}

func TestParsePrometheusRangeEmpty(t *testing.T) {
	values, err := parsePrometheusRange([]byte(`{"status":"success","data":{"resultType":"matrix","result":[]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 0 {
		t.Fatalf("values = %v", values)
	}
}
