package operator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func testDeployInput(name string) DeployInput {
	return DeployInput{
		SandboxName:    name,
		K8sName:        "gratiamesh-mcp-" + name,
		Replicas:       1,
		Image:          "python:3.12-alpine",
		CPURequest:     "50m",
		MemoryRequest:  "64Mi",
		CPULimit:       "500m",
		MemoryLimit:    "256Mi",
		SnapshotURL:    "http://api/snapshot",
		PublishKey:     "test-key",
		SnapshotTTLSec: "30",
		SeedJSON:       []byte(`{"name":"poc","commands":[{"name":"add"}]}`),
	}
}

func TestNoopOperatorDisabled(t *testing.T) {
	op := &noopOperator{}
	require.False(t, op.Enabled())
	_, err := op.Deploy(context.Background(), DeployInput{K8sName: "x"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "GRATIA_SANDBOX_OPERATOR=k8s")
	require.Error(t, op.Stop(context.Background(), "x"))
	require.Error(t, op.Undeploy(context.Background(), "x"))
	require.Error(t, op.Restart(context.Background(), "x"))
	_, err = op.Logs(context.Background(), "x", 10)
	require.Error(t, err)
}

func TestK8sOperatorDeployCreatesResources(t *testing.T) {
	cs := fake.NewSimpleClientset()
	op := &k8sOperator{clientset: cs, namespace: "gratiamesh-prod"}
	in := testDeployInput("poc")

	res, err := op.Deploy(context.Background(), in)
	require.NoError(t, err)
	require.True(t, op.Enabled())
	require.Equal(t, in.K8sName, res.K8sName)
	require.Equal(t, "http://gratiamesh-mcp-poc.gratiamesh-prod.svc.cluster.local:8080/mcp", res.InternalMCPURL)

	cm, err := cs.CoreV1().ConfigMaps("gratiamesh-prod").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.NoError(t, err)
	require.Contains(t, cm.Data, "main.py")
	require.Contains(t, cm.Data, "seed.json")
	require.Contains(t, cm.Data["seed.json"], `"add"`)
	require.Equal(t, "true", cm.Labels["gratiamesh.io/mcp-sandbox"])

	dep, err := cs.AppsV1().Deployments("gratiamesh-prod").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, int32(1), *dep.Spec.Replicas)
	require.Equal(t, in.Image, dep.Spec.Template.Spec.Containers[0].Image)
	require.Equal(t, []string{"python", "/app/main.py"}, dep.Spec.Template.Spec.Containers[0].Command)
	require.Equal(t, "test-key", envValue(dep, "GRATIA_MCP_PUBLISH_KEY"))

	svc, err := cs.CoreV1().Services("gratiamesh-prod").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, int32(8080), svc.Spec.Ports[0].Port)
}

func TestK8sOperatorDeployIdempotentUpdate(t *testing.T) {
	cs := fake.NewSimpleClientset()
	op := &k8sOperator{clientset: cs, namespace: "ns"}
	in := testDeployInput("echo")

	_, err := op.Deploy(context.Background(), in)
	require.NoError(t, err)

	in.Replicas = 2
	in.SeedJSON = []byte(`{"name":"echo","commands":[{"name":"add"},{"name":"fetch_post"}]}`)
	_, err = op.Deploy(context.Background(), in)
	require.NoError(t, err)

	dep, err := cs.AppsV1().Deployments("ns").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, int32(2), *dep.Spec.Replicas)

	cm, err := cs.CoreV1().ConfigMaps("ns").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.NoError(t, err)
	require.Contains(t, cm.Data["seed.json"], "fetch_post")
}

func TestK8sOperatorDeployRequiresName(t *testing.T) {
	op := &k8sOperator{clientset: fake.NewSimpleClientset(), namespace: "ns"}
	_, err := op.Deploy(context.Background(), DeployInput{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "k8s name required")
}

func TestK8sOperatorStopScalesToZero(t *testing.T) {
	cs := fake.NewSimpleClientset()
	op := &k8sOperator{clientset: cs, namespace: "ns"}
	in := testDeployInput("stopme")
	_, err := op.Deploy(context.Background(), in)
	require.NoError(t, err)

	require.NoError(t, op.Stop(context.Background(), in.K8sName))
	dep, err := cs.AppsV1().Deployments("ns").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, int32(0), *dep.Spec.Replicas)
}

func TestK8sOperatorScaleAndGetReplicas(t *testing.T) {
	cs := fake.NewSimpleClientset()
	op := &k8sOperator{clientset: cs, namespace: "ns"}
	in := testDeployInput("scale")
	_, err := op.Deploy(context.Background(), in)
	require.NoError(t, err)

	n, err := op.GetReplicas(context.Background(), in.K8sName)
	require.NoError(t, err)
	require.Equal(t, int32(1), n)

	require.NoError(t, op.Scale(context.Background(), in.K8sName, 3))
	n, err = op.GetReplicas(context.Background(), in.K8sName)
	require.NoError(t, err)
	require.Equal(t, int32(3), n)

	dep, err := cs.AppsV1().Deployments("ns").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, int32(3), *dep.Spec.Replicas)
}

func TestK8sOperatorUndeployRemovesResources(t *testing.T) {
	cs := fake.NewSimpleClientset()
	op := &k8sOperator{clientset: cs, namespace: "ns"}
	in := testDeployInput("poc-del")
	_, err := op.Deploy(context.Background(), in)
	require.NoError(t, err)

	require.NoError(t, op.Undeploy(context.Background(), in.K8sName))
	_, err = cs.AppsV1().Deployments("ns").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.True(t, apierrors.IsNotFound(err))
	_, err = cs.CoreV1().Services("ns").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.True(t, apierrors.IsNotFound(err))
	_, err = cs.CoreV1().ConfigMaps("ns").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.True(t, apierrors.IsNotFound(err))

	require.NoError(t, op.Undeploy(context.Background(), in.K8sName))
}

func TestK8sOperatorRestartAnnotatesTemplate(t *testing.T) {
	cs := fake.NewSimpleClientset()
	op := &k8sOperator{clientset: cs, namespace: "ns"}
	in := testDeployInput("restart")
	_, err := op.Deploy(context.Background(), in)
	require.NoError(t, err)

	require.NoError(t, op.Restart(context.Background(), in.K8sName))
	dep, err := cs.AppsV1().Deployments("ns").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.NoError(t, err)
	require.NotEmpty(t, dep.Spec.Template.Annotations["gratiamesh.io/restartedAt"])
}

func TestK8sOperatorLogs(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "gratiamesh-mcp-logs-abc",
			Namespace: "ns",
			Labels:    map[string]string{"app.kubernetes.io/name": "gratiamesh-mcp-logs"},
		},
		Status: corev1.PodStatus{Phase: corev1.PodRunning},
	}
	cs := fake.NewSimpleClientset(pod)
	op := &k8sOperator{clientset: cs, namespace: "ns"}
	// fake clientset streams empty logs for existing pods
	out, err := op.Logs(context.Background(), "gratiamesh-mcp-logs", 50)
	require.NoError(t, err)
	require.NotNil(t, out) // fake clientset returns "fake logs"

	_, err = op.Logs(context.Background(), "missing", 10)
	require.Error(t, err)
	require.Contains(t, err.Error(), "no pods")
}

func TestK8sOperatorRuntimeStatsReadyPods(t *testing.T) {
	ready := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mcp-1",
			Namespace: "ns",
			Labels:    map[string]string{"app.kubernetes.io/name": "gratiamesh-mcp-stats"},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			Conditions: []corev1.PodCondition{
				{Type: corev1.PodReady, Status: corev1.ConditionTrue},
			},
		},
	}
	notReady := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mcp-2",
			Namespace: "ns",
			Labels:    map[string]string{"app.kubernetes.io/name": "gratiamesh-mcp-stats"},
		},
		Status: corev1.PodStatus{Phase: corev1.PodPending},
	}
	one := int32(1)
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "gratiamesh-mcp-stats", Namespace: "ns"},
		Spec: appsv1.DeploymentSpec{
			Replicas: &one,
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{{
						Name: "runner",
						Resources: corev1.ResourceRequirements{
							Limits: corev1.ResourceList{
								corev1.ResourceCPU:    resource.MustParse("500m"),
								corev1.ResourceMemory: resource.MustParse("256Mi"),
							},
						},
					}},
				},
			},
		},
	}
	cs := fake.NewSimpleClientset(&ready, &notReady, dep)
	op := &k8sOperator{clientset: cs, namespace: "ns"}
	stats, err := op.RuntimeStats(context.Background(), "gratiamesh-mcp-stats")
	require.NoError(t, err)
	require.Equal(t, int32(2), stats.PodsTotal)
	require.Equal(t, int32(1), stats.PodsReady)
	require.Equal(t, int64(500), stats.CPULimitMillicores)
	require.False(t, stats.MetricsAvailable) // no metrics client
}

func TestBuildDeploymentAndService(t *testing.T) {
	in := testDeployInput("build")
	dep := buildDeployment(in, "ns", in.K8sName, 3)
	require.Equal(t, int32(3), *dep.Spec.Replicas)
	require.Equal(t, appsv1.RecreateDeploymentStrategyType, dep.Spec.Strategy.Type)
	require.Equal(t, []string{"python", "/app/main.py"}, dep.Spec.Template.Spec.Containers[0].Command)
	require.Equal(t, in.K8sName, dep.Spec.Template.Spec.Volumes[0].ConfigMap.Name)

	svc := buildService(in, "ns")
	require.Equal(t, in.K8sName, svc.Name)
	require.Equal(t, in.K8sName, svc.Spec.Selector["app.kubernetes.io/name"])
}

func TestK8sOperatorDeployNodejs(t *testing.T) {
	cs := fake.NewSimpleClientset()
	op := &k8sOperator{clientset: cs, namespace: "ns"}
	in := testDeployInput("node-poc")
	in.RuntimeLanguage = "nodejs"
	in.Image = "node:22-alpine"
	res, err := op.Deploy(context.Background(), in)
	require.NoError(t, err)
	require.Equal(t, in.K8sName, res.K8sName)

	cm, err := cs.CoreV1().ConfigMaps("ns").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.NoError(t, err)
	require.Contains(t, cm.Data, "main.js")
	require.NotContains(t, cm.Data, "main.py")

	dep, err := cs.AppsV1().Deployments("ns").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, []string{"node", "/app/main.js"}, dep.Spec.Template.Spec.Containers[0].Command)
	require.Equal(t, "node:22-alpine", dep.Spec.Template.Spec.Containers[0].Image)
}

func TestK8sOperatorDeployGo(t *testing.T) {
	cs := fake.NewSimpleClientset()
	op := &k8sOperator{clientset: cs, namespace: "ns"}
	in := testDeployInput("go-poc")
	in.RuntimeLanguage = "go"
	in.Image = DefaultGoMCPImage
	_, err := op.Deploy(context.Background(), in)
	require.NoError(t, err)

	cm, err := cs.CoreV1().ConfigMaps("ns").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.NoError(t, err)
	require.Contains(t, cm.Data, "main.go")

	dep, err := cs.AppsV1().Deployments("ns").Get(context.Background(), in.K8sName, metav1.GetOptions{})
	require.NoError(t, err)
	cmd := dep.Spec.Template.Spec.Containers[0].Command
	require.Equal(t, []string{"/usr/local/bin/gratia-mcp-runner"}, cmd)
	require.Equal(t, DefaultGoMCPImage, dep.Spec.Template.Spec.Containers[0].Image)
	require.Equal(t, int32(5), dep.Spec.Template.Spec.Containers[0].ReadinessProbe.InitialDelaySeconds)
}

func TestBuildDeploymentPublishKeySecretRef(t *testing.T) {
	in := testDeployInput("sec")
	in.PublishKey = ""
	in.PublishKeySecretName = "gratiamesh-dev-api-secret"
	in.PublishKeySecretKey = "GRATIA_MCP_PUBLISH_KEY"
	dep := buildDeployment(in, "ns", in.K8sName, 1)
	var found *corev1.EnvVar
	for i := range dep.Spec.Template.Spec.Containers[0].Env {
		e := &dep.Spec.Template.Spec.Containers[0].Env[i]
		if e.Name == "GRATIA_MCP_PUBLISH_KEY" {
			found = e
			break
		}
	}
	require.NotNil(t, found)
	require.Empty(t, found.Value)
	require.NotNil(t, found.ValueFrom)
	require.NotNil(t, found.ValueFrom.SecretKeyRef)
	require.Equal(t, "gratiamesh-dev-api-secret", found.ValueFrom.SecretKeyRef.Name)
	require.Equal(t, "GRATIA_MCP_PUBLISH_KEY", found.ValueFrom.SecretKeyRef.Key)
}

func TestBuildDeploymentPodSecurity(t *testing.T) {
	in := testDeployInput("secctx")
	dep := buildDeployment(in, "ns", in.K8sName, 1)
	spec := dep.Spec.Template.Spec
	require.NotNil(t, spec.AutomountServiceAccountToken)
	require.False(t, *spec.AutomountServiceAccountToken)
	require.NotNil(t, spec.SecurityContext)
	require.NotNil(t, spec.SecurityContext.RunAsNonRoot)
	require.True(t, *spec.SecurityContext.RunAsNonRoot)
	require.Equal(t, int64(65532), *spec.SecurityContext.RunAsUser)
	c := spec.Containers[0]
	require.NotNil(t, c.SecurityContext)
	require.NotNil(t, c.SecurityContext.ReadOnlyRootFilesystem)
	require.True(t, *c.SecurityContext.ReadOnlyRootFilesystem)
	require.NotNil(t, c.SecurityContext.AllowPrivilegeEscalation)
	require.False(t, *c.SecurityContext.AllowPrivilegeEscalation)
	require.NotNil(t, c.SecurityContext.Capabilities)
	require.Equal(t, []corev1.Capability{"ALL"}, c.SecurityContext.Capabilities.Drop)
	mounts := map[string]string{}
	for _, m := range c.VolumeMounts {
		mounts[m.Name] = m.MountPath
	}
	require.Equal(t, "/tmp", mounts["tmp"])
	var hasEmptyDir bool
	for _, v := range spec.Volumes {
		if v.Name == "tmp" && v.EmptyDir != nil {
			hasEmptyDir = true
		}
	}
	require.True(t, hasEmptyDir)
}

func TestBuildNetworkPolicy(t *testing.T) {
	in := testDeployInput("np")
	in.NetworkPolicy = true
	in.AllowEgressHTTPS = true
	np := buildNetworkPolicy(in, "ns")
	require.Equal(t, "gratiamesh-mcp-np-netpol", np.Name)
	require.Equal(t, in.K8sName, np.Spec.PodSelector.MatchLabels["app.kubernetes.io/name"])
	require.Len(t, np.Spec.Ingress, 1)
	require.Len(t, np.Spec.Ingress[0].From, 2) // api + worker (async agent runs)
	require.Equal(t, "api", np.Spec.Ingress[0].From[0].PodSelector.MatchLabels["app.kubernetes.io/component"])
	require.Equal(t, "worker", np.Spec.Ingress[0].From[1].PodSelector.MatchLabels["app.kubernetes.io/component"])
	require.GreaterOrEqual(t, len(np.Spec.Egress), 3) // DNS + API + HTTPS

	in.AllowEgressHTTPS = false
	np2 := buildNetworkPolicy(in, "ns")
	require.Len(t, np2.Spec.Egress, 2)
}

func TestK8sOperatorDeployCreatesNetworkPolicy(t *testing.T) {
	cs := fake.NewSimpleClientset()
	op := &k8sOperator{clientset: cs, namespace: "ns"}
	in := testDeployInput("with-np")
	in.NetworkPolicy = true
	in.AllowEgressHTTPS = true
	_, err := op.Deploy(context.Background(), in)
	require.NoError(t, err)
	np, err := cs.NetworkingV1().NetworkPolicies("ns").Get(context.Background(), networkPolicyName(in.K8sName), metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, in.K8sName, np.Spec.PodSelector.MatchLabels["app.kubernetes.io/name"])
}

func TestInternalMCPURL(t *testing.T) {
	require.Equal(t,
		"http://gratiamesh-mcp-poc.gratiamesh-prod.svc.cluster.local:8080/mcp",
		InternalMCPURL("gratiamesh-mcp-poc", "gratiamesh-prod"),
	)
}

func envValue(dep *appsv1.Deployment, key string) string {
	for _, e := range dep.Spec.Template.Spec.Containers[0].Env {
		if e.Name == key {
			return e.Value
		}
	}
	return ""
}
