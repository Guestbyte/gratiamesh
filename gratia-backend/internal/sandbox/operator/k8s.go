package operator

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	metricsclientset "k8s.io/metrics/pkg/client/clientset/versioned"
)

type k8sOperator struct {
	clientset kubernetes.Interface
	metrics   *metricsclientset.Clientset
	namespace string
}

func newK8sOperatorFromEnv() (Operator, error) {
	ns := strings.TrimSpace(os.Getenv("GRATIA_K8S_NAMESPACE"))
	if ns == "" {
		ns = "gratiamesh"
	}
	cfg, err := restInClusterOrKubeconfig()
	if err != nil {
		return nil, err
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("kubernetes client: %w", err)
	}
	var metrics *metricsclientset.Clientset
	if mc, merr := metricsclientset.NewForConfig(cfg); merr == nil {
		metrics = mc
	} else {
		log.Printf("[sandbox/operator] metrics client unavailable: %v", merr)
	}
	return &k8sOperator{clientset: cs, metrics: metrics, namespace: ns}, nil
}

func restInClusterOrKubeconfig() (*rest.Config, error) {
	if cfg, err := rest.InClusterConfig(); err == nil {
		return cfg, nil
	}
	kubeconfig := strings.TrimSpace(os.Getenv("KUBECONFIG"))
	if kubeconfig == "" {
		if home, err := os.UserHomeDir(); err == nil {
			kubeconfig = home + "/.kube/config"
		}
	}
	return clientcmd.BuildConfigFromFlags("", kubeconfig)
}

func (o *k8sOperator) Enabled() bool { return true }

func (o *k8sOperator) Deploy(ctx context.Context, in DeployInput) (DeployResult, error) {
	if strings.TrimSpace(in.K8sName) == "" {
		return DeployResult{}, fmt.Errorf("k8s name required")
	}
	runner := RunnerFor(in.RuntimeLanguage)
	mainSrc, err := EmbeddedRunner(in.RuntimeLanguage)
	if err != nil {
		return DeployResult{}, err
	}
	seed := in.SeedJSON
	if len(seed) == 0 {
		seed = []byte(fmt.Sprintf(`{"name":"","runtime_language":%q,"commands":[]}`, runner.Language))
	}
	if strings.TrimSpace(in.Image) == "" {
		in.Image = runner.Image
	}

	cmName := in.K8sName
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      cmName,
			Namespace: o.namespace,
			Labels:    mcpLabels(in.K8sName, in.SandboxName),
		},
		Data: map[string]string{
			runner.Entrypoint: string(mainSrc),
			"seed.json":       string(seed),
		},
	}
	if runner.Language == "python" {
		cm.Data["gratia_client.py"] = string(EmbeddedGratiaClient())
	}
	if _, err := o.clientset.CoreV1().ConfigMaps(o.namespace).Create(ctx, cm, metav1.CreateOptions{}); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return DeployResult{}, fmt.Errorf("configmap %s: %w", cmName, err)
		}
		existing, gerr := o.clientset.CoreV1().ConfigMaps(o.namespace).Get(ctx, cmName, metav1.GetOptions{})
		if gerr != nil {
			return DeployResult{}, fmt.Errorf("configmap %s get: %w", cmName, gerr)
		}
		cm.ResourceVersion = existing.ResourceVersion
		if _, uerr := o.clientset.CoreV1().ConfigMaps(o.namespace).Update(ctx, cm, metav1.UpdateOptions{}); uerr != nil {
			return DeployResult{}, fmt.Errorf("configmap %s update: %w", cmName, uerr)
		}
	}

	replicas := in.Replicas
	if replicas <= 0 {
		replicas = 1
	}
	dep := buildDeployment(in, o.namespace, cmName, replicas)
	if _, err := o.clientset.AppsV1().Deployments(o.namespace).Create(ctx, dep, metav1.CreateOptions{}); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return DeployResult{}, fmt.Errorf("deployment %s: %w", in.K8sName, err)
		}
		existing, gerr := o.clientset.AppsV1().Deployments(o.namespace).Get(ctx, in.K8sName, metav1.GetOptions{})
		if gerr != nil {
			return DeployResult{}, fmt.Errorf("deployment %s get: %w", in.K8sName, gerr)
		}
		dep.ResourceVersion = existing.ResourceVersion
		if _, uerr := o.clientset.AppsV1().Deployments(o.namespace).Update(ctx, dep, metav1.UpdateOptions{}); uerr != nil {
			return DeployResult{}, fmt.Errorf("deployment %s update: %w", in.K8sName, uerr)
		}
	}

	svc := buildService(in, o.namespace)
	if _, err := o.clientset.CoreV1().Services(o.namespace).Create(ctx, svc, metav1.CreateOptions{}); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return DeployResult{}, fmt.Errorf("service %s: %w", in.K8sName, err)
		}
		existing, gerr := o.clientset.CoreV1().Services(o.namespace).Get(ctx, in.K8sName, metav1.GetOptions{})
		if gerr != nil {
			return DeployResult{}, fmt.Errorf("service %s get: %w", in.K8sName, gerr)
		}
		svc.Spec.ClusterIP = existing.Spec.ClusterIP
		svc.ResourceVersion = existing.ResourceVersion
		if _, uerr := o.clientset.CoreV1().Services(o.namespace).Update(ctx, svc, metav1.UpdateOptions{}); uerr != nil {
			return DeployResult{}, fmt.Errorf("service %s update: %w", in.K8sName, uerr)
		}
	}

	if err := o.ensureNetworkPolicy(ctx, in); err != nil {
		return DeployResult{}, err
	}

	if err := o.Restart(ctx, in.K8sName); err != nil {
		log.Printf("[sandbox/operator] deploy rollout restart %s: %v", in.K8sName, err)
	}

	return DeployResult{
		K8sName:        in.K8sName,
		InternalMCPURL: InternalMCPURL(in.K8sName, o.namespace),
		ConfigMapName:  cmName,
		DeploymentName: in.K8sName,
		ServiceName:    in.K8sName,
	}, nil
}

func buildDeployment(in DeployInput, namespace, cmName string, replicas int32) *appsv1.Deployment {
	ttl := in.SnapshotTTLSec
	if ttl == "" {
		ttl = "30"
	}
	runner := RunnerFor(in.RuntimeLanguage)
	readyDelay := int32(2)
	liveDelay := int32(15)
	if runner.Language == "go" {
		// Runner binary is prebuilt in the image; only per-command warm compile remains.
		readyDelay = 5
		liveDelay = 30
	}
	runtimePort := strings.TrimSpace(in.RuntimePort)
	if runtimePort == "" {
		runtimePort = "9414"
	}
	apiBase := strings.TrimRight(strings.TrimSpace(in.APIBaseURL), "/")
	env := []corev1.EnvVar{
		{Name: "PORT", Value: "8080"},
		{Name: "GRATIA_MCP_SEED_FILE", Value: "/app/seed.json"},
		{Name: "GRATIA_MCP_SANDBOX", Value: in.SandboxName},
		{Name: "GRATIA_SNAPSHOT_URL", Value: in.SnapshotURL},
		{Name: "GRATIA_SNAPSHOT_TTL_SEC", Value: ttl},
		{Name: "GRATIA_RUNTIME_PORT", Value: runtimePort},
		{Name: "GRATIA_API_BASE_URL", Value: apiBase},
		publishKeyEnv(in),
	}
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      in.K8sName,
			Namespace: namespace,
			Labels:    mcpLabels(in.K8sName, in.SandboxName),
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			// Recreate: never surge above desired replicas (default RollingUpdate
			// maxSurge=1 would briefly run replicas+1 during deploy/restart).
			Strategy: appsv1.DeploymentStrategy{
				Type: appsv1.RecreateDeploymentStrategyType,
			},
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app.kubernetes.io/name": in.K8sName,
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: mcpPodLabels(in.K8sName, in.SandboxName),
				},
				Spec: corev1.PodSpec{
					AutomountServiceAccountToken: boolPtr(false),
					SecurityContext: &corev1.PodSecurityContext{
						RunAsNonRoot: boolPtr(true),
						RunAsUser:    int64Ptr(65532),
						RunAsGroup:   int64Ptr(65532),
						FSGroup:      int64Ptr(65532),
						SeccompProfile: &corev1.SeccompProfile{
							Type: corev1.SeccompProfileTypeRuntimeDefault,
						},
					},
					Containers: []corev1.Container{
						{
							Name:            "runner",
							Image:           in.Image,
							ImagePullPolicy: corev1.PullIfNotPresent,
							Command:         runner.Command,
							Env: append(env,
								corev1.EnvVar{Name: "HOME", Value: "/tmp"},
								corev1.EnvVar{Name: "TMPDIR", Value: "/tmp"},
							),
							Ports: []corev1.ContainerPort{{Name: "http", ContainerPort: 8080}},
							SecurityContext: &corev1.SecurityContext{
								AllowPrivilegeEscalation: boolPtr(false),
								ReadOnlyRootFilesystem:   boolPtr(true),
								RunAsNonRoot:             boolPtr(true),
								RunAsUser:                int64Ptr(65532),
								Capabilities: &corev1.Capabilities{
									Drop: []corev1.Capability{"ALL"},
								},
							},
							ReadinessProbe: &corev1.Probe{
								ProbeHandler: corev1.ProbeHandler{
									HTTPGet: &corev1.HTTPGetAction{Path: "/health", Port: intstr.FromString("http")},
								},
								InitialDelaySeconds: readyDelay,
								PeriodSeconds:       5,
								FailureThreshold:    12,
							},
							LivenessProbe: &corev1.Probe{
								ProbeHandler: corev1.ProbeHandler{
									HTTPGet: &corev1.HTTPGetAction{Path: "/health", Port: intstr.FromString("http")},
								},
								InitialDelaySeconds: liveDelay,
								PeriodSeconds:       10,
								FailureThreshold:    6,
							},
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse(in.CPURequest),
									corev1.ResourceMemory: resource.MustParse(in.MemoryRequest),
								},
								Limits: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse(in.CPULimit),
									corev1.ResourceMemory: resource.MustParse(in.MemoryLimit),
								},
							},
							VolumeMounts: []corev1.VolumeMount{
								{Name: "app", MountPath: "/app"},
								{Name: "tmp", MountPath: "/tmp"},
							},
						},
					},
					Volumes: []corev1.Volume{
						{
							Name: "app",
							VolumeSource: corev1.VolumeSource{
								ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: cmName}},
							},
						},
						{
							Name: "tmp",
							VolumeSource: corev1.VolumeSource{
								EmptyDir: &corev1.EmptyDirVolumeSource{},
							},
						},
					},
				},
			},
		},
	}
}

func boolPtr(v bool) *bool       { return &v }
func int64Ptr(v int64) *int64   { return &v }

func publishKeyEnv(in DeployInput) corev1.EnvVar {
	secretName := strings.TrimSpace(in.PublishKeySecretName)
	if secretName != "" {
		key := strings.TrimSpace(in.PublishKeySecretKey)
		if key == "" {
			key = "GRATIA_MCP_PUBLISH_KEY"
		}
		return corev1.EnvVar{
			Name: "GRATIA_MCP_PUBLISH_KEY",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
					Key:                  key,
				},
			},
		}
	}
	publishKey := strings.TrimSpace(in.PublishKey)
	if publishKey == "" {
		publishKey = "dev-mcp-key"
	}
	return corev1.EnvVar{Name: "GRATIA_MCP_PUBLISH_KEY", Value: publishKey}
}

func buildService(in DeployInput, namespace string) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      in.K8sName,
			Namespace: namespace,
			Labels:    mcpLabels(in.K8sName, in.SandboxName),
		},
		Spec: corev1.ServiceSpec{
			Selector: map[string]string{"app.kubernetes.io/name": in.K8sName},
			Ports: []corev1.ServicePort{
				{Name: "http", Port: 8080, TargetPort: intstr.FromString("http")},
			},
		},
	}
}

func mcpLabels(k8sName, sandboxName string) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":       k8sName,
		"app.kubernetes.io/component":  "mcp-runner",
		"gratiamesh.io/mcp-sandbox":    "true",
		"gratiamesh.io/sandbox-name":   sandboxName,
	}
}

func mcpPodLabels(k8sName, sandboxName string) map[string]string {
	l := mcpLabels(k8sName, sandboxName)
	return l
}

func (o *k8sOperator) Stop(ctx context.Context, k8sName string) error {
	return o.Scale(ctx, k8sName, 0)
}

func (o *k8sOperator) Scale(ctx context.Context, k8sName string, replicas int32) error {
	k8sName = strings.TrimSpace(k8sName)
	if k8sName == "" {
		return fmt.Errorf("k8s name required")
	}
	if replicas < 0 {
		replicas = 0
	}
	dep, err := o.clientset.AppsV1().Deployments(o.namespace).Get(ctx, k8sName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("get deployment: %w", err)
	}
	dep.Spec.Replicas = &replicas
	if _, err := o.clientset.AppsV1().Deployments(o.namespace).Update(ctx, dep, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("scale deployment: %w", err)
	}
	return nil
}

func (o *k8sOperator) GetReplicas(ctx context.Context, k8sName string) (int32, error) {
	k8sName = strings.TrimSpace(k8sName)
	if k8sName == "" {
		return 0, fmt.Errorf("k8s name required")
	}
	dep, err := o.clientset.AppsV1().Deployments(o.namespace).Get(ctx, k8sName, metav1.GetOptions{})
	if err != nil {
		return 0, fmt.Errorf("get deployment: %w", err)
	}
	if dep.Spec.Replicas == nil {
		return 1, nil
	}
	return *dep.Spec.Replicas, nil
}

func (o *k8sOperator) Undeploy(ctx context.Context, k8sName string) error {
	k8sName = strings.TrimSpace(k8sName)
	if k8sName == "" {
		return fmt.Errorf("k8s name required")
	}
	delOpts := metav1.DeleteOptions{}
	var errs []string
	if err := o.clientset.AppsV1().Deployments(o.namespace).Delete(ctx, k8sName, delOpts); err != nil && !apierrors.IsNotFound(err) {
		errs = append(errs, fmt.Sprintf("deployment: %v", err))
	}
	if err := o.clientset.CoreV1().Services(o.namespace).Delete(ctx, k8sName, delOpts); err != nil && !apierrors.IsNotFound(err) {
		errs = append(errs, fmt.Sprintf("service: %v", err))
	}
	if err := o.clientset.CoreV1().ConfigMaps(o.namespace).Delete(ctx, k8sName, delOpts); err != nil && !apierrors.IsNotFound(err) {
		errs = append(errs, fmt.Sprintf("configmap: %v", err))
	}
	if err := o.deleteNetworkPolicy(ctx, k8sName); err != nil {
		errs = append(errs, fmt.Sprintf("networkpolicy: %v", err))
	}
	if len(errs) > 0 {
		return fmt.Errorf("undeploy %s: %s", k8sName, strings.Join(errs, "; "))
	}
	return nil
}

func (o *k8sOperator) Restart(ctx context.Context, k8sName string) error {
	dep, err := o.clientset.AppsV1().Deployments(o.namespace).Get(ctx, k8sName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("get deployment: %w", err)
	}
	if dep.Spec.Template.Annotations == nil {
		dep.Spec.Template.Annotations = map[string]string{}
	}
	dep.Spec.Template.Annotations["gratiamesh.io/restartedAt"] = strconv.FormatInt(metav1.Now().Unix(), 10)
	if _, err := o.clientset.AppsV1().Deployments(o.namespace).Update(ctx, dep, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("restart deployment: %w", err)
	}
	return nil
}

func (o *k8sOperator) Logs(ctx context.Context, k8sName string, tail int64) (string, error) {
	if tail <= 0 {
		tail = 200
	}
	if tail > 2000 {
		tail = 2000
	}
	pods, err := o.clientset.CoreV1().Pods(o.namespace).List(ctx, metav1.ListOptions{
		LabelSelector: "app.kubernetes.io/name=" + k8sName,
	})
	if err != nil {
		return "", fmt.Errorf("list pods: %w", err)
	}
	if len(pods.Items) == 0 {
		return "", fmt.Errorf("no pods for %s", k8sName)
	}
	podName := pods.Items[0].Name
	req := o.clientset.CoreV1().Pods(o.namespace).GetLogs(podName, &corev1.PodLogOptions{TailLines: &tail})
	stream, err := req.Stream(ctx)
	if err != nil {
		return "", fmt.Errorf("stream logs: %w", err)
	}
	defer stream.Close()
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, stream); err != nil {
		return "", fmt.Errorf("read logs: %w", err)
	}
	return buf.String(), nil
}
