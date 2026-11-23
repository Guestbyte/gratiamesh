package operator

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// RuntimeStats reports live pod usage for an MCP deployment.
type RuntimeStats struct {
	K8sName            string  `json:"k8sName"`
	PodsReady          int32   `json:"podsReady"`
	PodsTotal          int32   `json:"podsTotal"`
	CPUMillicores      int64   `json:"cpuMillicores"`
	MemoryBytes        int64   `json:"memoryBytes"`
	CPULimitMillicores int64   `json:"cpuLimitMillicores,omitempty"`
	MemoryLimitBytes   int64   `json:"memoryLimitBytes,omitempty"`
	CPUPercent         float64 `json:"cpuPercent,omitempty"`
	MemoryPercent      float64 `json:"memoryPercent,omitempty"`
	MetricsAvailable   bool    `json:"metricsAvailable"`
}

func (o *k8sOperator) RuntimeStats(ctx context.Context, k8sName string) (RuntimeStats, error) {
	out := RuntimeStats{K8sName: k8sName}
	if k8sName == "" {
		return out, nil
	}

	pods, err := o.clientset.CoreV1().Pods(o.namespace).List(ctx, metav1.ListOptions{
		LabelSelector: "app.kubernetes.io/name=" + k8sName,
	})
	if err != nil {
		return out, fmt.Errorf("list pods: %w", err)
	}
	out.PodsTotal = int32(len(pods.Items))
	for _, pod := range pods.Items {
		for _, cond := range pod.Status.Conditions {
			if cond.Type == corev1.PodReady && cond.Status == corev1.ConditionTrue {
				out.PodsReady++
				break
			}
		}
	}

	if dep, err := o.clientset.AppsV1().Deployments(o.namespace).Get(ctx, k8sName, metav1.GetOptions{}); err == nil {
		applyDeploymentLimits(&out, dep)
	} else if !apierrors.IsNotFound(err) {
		return out, fmt.Errorf("get deployment: %w", err)
	}

	if out.PodsTotal == 0 || o.metrics == nil {
		return out, nil
	}

	var metricPods int32
	for _, pod := range pods.Items {
		if pod.Status.Phase != corev1.PodRunning {
			continue
		}
		pm, err := o.metrics.MetricsV1beta1().PodMetricses(o.namespace).Get(ctx, pod.Name, metav1.GetOptions{})
		if err != nil {
			continue
		}
		out.MetricsAvailable = true
		metricPods++
		for _, c := range pm.Containers {
			if cpu := c.Usage.Cpu(); cpu != nil {
				out.CPUMillicores += cpu.MilliValue()
			}
			if mem := c.Usage.Memory(); mem != nil {
				out.MemoryBytes += mem.Value()
			}
		}
	}
	applyUtilizationPercent(&out, metricPods)
	return out, nil
}

func applyUtilizationPercent(out *RuntimeStats, metricPods int32) {
	if !out.MetricsAvailable || metricPods <= 0 {
		return
	}
	if out.CPULimitMillicores > 0 {
		totalCPULimit := out.CPULimitMillicores * int64(metricPods)
		out.CPUPercent = roundPercent(float64(out.CPUMillicores) / float64(totalCPULimit) * 100)
	}
	if out.MemoryLimitBytes > 0 {
		totalMemLimit := out.MemoryLimitBytes * int64(metricPods)
		out.MemoryPercent = roundPercent(float64(out.MemoryBytes) / float64(totalMemLimit) * 100)
	}
}

func roundPercent(v float64) float64 {
	if v < 0 {
		return 0
	}
	return float64(int(v*10+0.5)) / 10
}

func applyDeploymentLimits(out *RuntimeStats, dep *appsv1.Deployment) {
	if dep == nil || len(dep.Spec.Template.Spec.Containers) == 0 {
		return
	}
	res := dep.Spec.Template.Spec.Containers[0].Resources
	if lim := res.Limits.Cpu(); lim != nil && !lim.IsZero() {
		out.CPULimitMillicores = lim.MilliValue()
	} else if req := res.Requests.Cpu(); req != nil && !req.IsZero() {
		out.CPULimitMillicores = req.MilliValue()
	}
	if lim := res.Limits.Memory(); lim != nil && !lim.IsZero() {
		out.MemoryLimitBytes = lim.Value()
	} else if req := res.Requests.Memory(); req != nil && !req.IsZero() {
		out.MemoryLimitBytes = req.Value()
	}
}
