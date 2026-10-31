package agentmemory

import (
	"context"
	"fmt"
	"os"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

func k8sClient() (kubernetes.Interface, string, error) {
	ns := strings.TrimSpace(os.Getenv("GRATIA_K8S_NAMESPACE"))
	if ns == "" {
		ns = "gratiamesh"
	}
	cfg, err := rest.InClusterConfig()
	if err != nil {
		kubeconfig := strings.TrimSpace(os.Getenv("KUBECONFIG"))
		if kubeconfig == "" {
			if home, herr := os.UserHomeDir(); herr == nil {
				kubeconfig = home + "/.kube/config"
			}
		}
		cfg, err = clientcmd.BuildConfigFromFlags("", kubeconfig)
		if err != nil {
			return nil, "", err
		}
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, "", err
	}
	return cs, ns, nil
}

// EnsureSidecarK8s scales the ai-memory Deployment to one replica when running in-cluster.
func EnsureSidecarK8s(ctx context.Context) error {
	cs, ns, err := k8sClient()
	if err != nil {
		return err
	}
	if name := strings.TrimSpace(os.Getenv("GRATIA_MEMORY_K8S_DEPLOYMENT")); name != "" {
		return scaleDeployment(ctx, cs, ns, name, 1)
	}
	deps, err := cs.AppsV1().Deployments(ns).List(ctx, metav1.ListOptions{
		LabelSelector: "app.kubernetes.io/component=ai-memory",
	})
	if err != nil {
		return fmt.Errorf("list ai-memory deployments: %w", err)
	}
	if len(deps.Items) == 0 {
		return fmt.Errorf("no ai-memory Deployment in namespace %s (enable Helm aiMemory.enabled)", ns)
	}
	name := deps.Items[0].Name
	return scaleDeployment(ctx, cs, ns, name, 1)
}

func scaleDeployment(ctx context.Context, cs kubernetes.Interface, ns, name string, replicas int32) error {
	dep, err := cs.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return fmt.Errorf("deployment %s not found", name)
		}
		return err
	}
	if dep.Spec.Replicas != nil && *dep.Spec.Replicas == replicas {
		return nil
	}
	dep.Spec.Replicas = &replicas
	_, err = cs.AppsV1().Deployments(ns).Update(ctx, dep, metav1.UpdateOptions{})
	return err
}
