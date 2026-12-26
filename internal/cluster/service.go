package cluster

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
	metricsclientset "k8s.io/metrics/pkg/client/clientset/versioned"
)

var ErrContextNotFound = errors.New("context not found")

type Service struct {
	kubeconfigPath string
}

func NewService(kubeconfigPath string) *Service {
	return &Service{kubeconfigPath: kubeconfigPath}
}

func (s *Service) loadingRules() *clientcmd.ClientConfigLoadingRules {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	rules.ExplicitPath = s.kubeconfigPath
	return rules
}

func (s *Service) loadConfig() (*clientcmdapi.Config, error) {
	raw, err := s.loadingRules().Load()
	if err != nil {
		return nil, fmt.Errorf("load kubeconfig: %w", err)
	}
	return raw, nil
}

func (s *Service) Contexts() (ContextsResponse, error) {
	raw, err := s.loadConfig()
	if err != nil {
		return ContextsResponse{}, err
	}

	response := ContextsResponse{Contexts: make([]ContextSummary, 0, len(raw.Contexts)), Current: raw.CurrentContext}
	for name, contextConfig := range raw.Contexts {
		clusterName := contextConfig.Cluster
		region := ""
		if clusterConfig, ok := raw.Clusters[clusterName]; ok {
			region = serverHost(clusterConfig.Server)
		}
		response.Contexts = append(response.Contexts, ContextSummary{
			ID:      name,
			Name:    name,
			Cluster: clusterName,
			Region:  region,
			Current: name == raw.CurrentContext,
		})
	}
	sort.Slice(response.Contexts, func(i, j int) bool {
		return response.Contexts[i].Name < response.Contexts[j].Name
	})
	return response, nil
}

func serverHost(server string) string {
	parsed, err := url.Parse(server)
	if err != nil || parsed.Host == "" {
		return server
	}
	return parsed.Host
}

func (s *Service) Snapshot(ctx context.Context, contextName string) (*Snapshot, error) {
	raw, err := s.loadConfig()
	if err != nil {
		return nil, err
	}
	contextConfig, ok := raw.Contexts[contextName]
	if !ok {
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

	nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list nodes: %w", err)
	}
	pods, err := clientset.CoreV1().Pods(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list pods: %w", err)
	}
	deployments, err := clientset.AppsV1().Deployments(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list deployments: %w", err)
	}
	statefulSets, err := clientset.AppsV1().StatefulSets(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list statefulsets: %w", err)
	}
	daemonSets, err := clientset.AppsV1().DaemonSets(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list daemonsets: %w", err)
	}
	jobs, err := clientset.BatchV1().Jobs(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	events, err := clientset.CoreV1().Events(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	namespaces, err := clientset.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list namespaces: %w", err)
	}
	services, err := clientset.CoreV1().Services(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	ingresses, err := clientset.NetworkingV1().Ingresses(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list ingresses: %w", err)
	}
	pvcs, err := clientset.CoreV1().PersistentVolumeClaims(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list persistentvolumeclaims: %w", err)
	}

	warnings := make([]string, 0)
	kubeVersion := ""
	if discoveryClient, discoveryErr := discovery.NewDiscoveryClientForConfig(restConfig); discoveryErr == nil {
		if versionInfo, versionErr := discoveryClient.ServerVersion(); versionErr == nil {
			kubeVersion = versionInfo.GitVersion
		} else {
			warnings = append(warnings, "Не удалось получить версию Kubernetes API")
		}
	}

	usage := make(map[string]podUsage)
	if metricsClient, metricsErr := metricsclientset.NewForConfig(restConfig); metricsErr == nil {
		metricsList, listErr := metricsClient.MetricsV1beta1().PodMetricses(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
		if listErr != nil {
			warnings = append(warnings, "metrics-server недоступен, CPU и память workloads не рассчитаны")
		} else {
			for _, podMetric := range metricsList.Items {
				var cpuMilli, memoryBytes int64
				for _, container := range podMetric.Containers {
					cpuMilli += container.Usage.Cpu().MilliValue()
					memoryBytes += container.Usage.Memory().Value()
				}
				usage[podMetric.Namespace+"/"+podMetric.Name] = podUsage{cpuMilli: cpuMilli, memoryBytes: memoryBytes}
			}
		}
	}

	policyCount := 0
	crdCount := 0
	if dynamicClient, dynamicErr := dynamic.NewForConfig(restConfig); dynamicErr == nil {
		policyGVK := schema.GroupVersionResource{Group: "cilium.io", Version: "v2", Resource: "ciliumnetworkpolicies"}
		if list, listErr := dynamicClient.Resource(policyGVK).Namespace(metav1.NamespaceAll).List(ctx, metav1.ListOptions{}); listErr == nil {
			policyCount += len(list.Items)
		}
		clusterPolicyGVK := schema.GroupVersionResource{Group: "cilium.io", Version: "v2", Resource: "ciliumclusterwidenetworkpolicies"}
		if list, listErr := dynamicClient.Resource(clusterPolicyGVK).Namespace(metav1.NamespaceAll).List(ctx, metav1.ListOptions{}); listErr == nil {
			policyCount += len(list.Items)
		}
		crdGVK := schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}
		if list, listErr := dynamicClient.Resource(crdGVK).Namespace(metav1.NamespaceAll).List(ctx, metav1.ListOptions{}); listErr == nil {
			crdCount = len(list.Items)
		}
	}

	ciliumVersion := ""
	for _, daemonSet := range daemonSets.Items {
		if daemonSet.Namespace != "kube-system" {
			continue
		}
		for _, container := range daemonSet.Spec.Template.Spec.Containers {
			if container.Name == "cilium-agent" || strings.Contains(container.Image, "/cilium:") || strings.Contains(container.Image, "/cilium@") {
				ciliumVersion = imageTag(container.Image)
				break
			}
		}
		if ciliumVersion != "" {
			break
		}
	}

	input := snapshotInput{
		contextName:   contextName,
		clusterName:   contextConfig.Cluster,
		region:        serverHost(raw.Clusters[contextConfig.Cluster].Server),
		kubeVersion:   kubeVersion,
		ciliumVersion: ciliumVersion,
		nodes:         nodes.Items,
		pods:          pods.Items,
		deployments:   deployments.Items,
		statefulSets:  statefulSets.Items,
		daemonSets:    daemonSets.Items,
		jobs:          jobs.Items,
		events:        events.Items,
		pvcs:          pvcs.Items,
		podUsage:      usage,
		inventory: Inventory{
			Namespaces: len(namespaces.Items),
			Services:   len(services.Items),
			Ingresses:  len(ingresses.Items),
			PVCs:       len(pvcs.Items),
			Policies:   policyCount,
			CRDs:       crdCount,
		},
	}
	snapshot := buildSnapshot(input)
	snapshot.Warnings = warnings
	snapshot.Context.History = loadMetricsHistory(ctx, clientset, services.Items)
	return snapshot, nil
}

func (s *Service) restConfigForContext(contextName string) (*rest.Config, error) {
	rules := s.loadingRules()
	overrides := &clientcmd.ConfigOverrides{CurrentContext: contextName}
	return clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, overrides).ClientConfig()
}

func imageTag(image string) string {
	if i := strings.Index(image, "@"); i >= 0 {
		image = image[:i]
	}
	for i := len(image) - 1; i >= 0; i-- {
		if image[i] == ':' {
			return image[i+1:]
		}
		if image[i] == '/' {
			break
		}
	}
	return image
}
