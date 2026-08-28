package operator

import (
	"context"
	"fmt"
	"os"
	"strings"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

func networkPolicyName(k8sName string) string {
	return k8sName + "-netpol"
}

// gratiaPlatformIngressPeers allows MCP tool calls from API (playground, sync runs)
// and worker (async AgentRunJob: webhooks, background agent runs).
func gratiaPlatformIngressPeers() []networkingv1.NetworkPolicyPeer {
	return []networkingv1.NetworkPolicyPeer{
		{
			PodSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app.kubernetes.io/component": "api",
				},
			},
		},
		{
			PodSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app.kubernetes.io/component": "worker",
				},
			},
		},
	}
}

func networkPoliciesEnabled(in DeployInput) bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("GRATIA_MCP_NETWORK_POLICY")), "false") {
		return false
	}
	return in.NetworkPolicy
}

func buildNetworkPolicy(in DeployInput, namespace string) *networkingv1.NetworkPolicy {
	tcp := corev1.ProtocolTCP
	udp := corev1.ProtocolUDP
	port53 := intstr.FromInt(53)
	port8080 := intstr.FromInt(8080)
	port443 := intstr.FromInt(443)

	egress := []networkingv1.NetworkPolicyEgressRule{
		// Cluster DNS (any destination on 53).
		{
			Ports: []networkingv1.NetworkPolicyPort{
				{Protocol: &udp, Port: &port53},
				{Protocol: &tcp, Port: &port53},
			},
		},
		// Snapshot + internal API HTTP.
		{
			To: []networkingv1.NetworkPolicyPeer{
				{
					PodSelector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component": "api",
						},
					},
				},
			},
			Ports: []networkingv1.NetworkPolicyPort{
				{Protocol: &tcp, Port: &port8080},
			},
		},
	}
	if in.AllowEgressHTTPS {
		// Optional internet HTTPS (fetch_post demos). Disable via config egress_https=false.
		egress = append(egress, networkingv1.NetworkPolicyEgressRule{
			Ports: []networkingv1.NetworkPolicyPort{
				{Protocol: &tcp, Port: &port443},
			},
		})
	}

	return &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      networkPolicyName(in.K8sName),
			Namespace: namespace,
			Labels:    mcpLabels(in.K8sName, in.SandboxName),
		},
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app.kubernetes.io/name": in.K8sName,
				},
			},
			PolicyTypes: []networkingv1.PolicyType{
				networkingv1.PolicyTypeIngress,
				networkingv1.PolicyTypeEgress,
			},
			Ingress: []networkingv1.NetworkPolicyIngressRule{
				{
					From: gratiaPlatformIngressPeers(),
					Ports: []networkingv1.NetworkPolicyPort{
						{Protocol: &tcp, Port: &port8080},
					},
				},
			},
			Egress: egress,
		},
	}
}

func (o *k8sOperator) ensureNetworkPolicy(ctx context.Context, in DeployInput) error {
	if !networkPoliciesEnabled(in) {
		// Best-effort cleanup if previously created.
		_ = o.clientset.NetworkingV1().NetworkPolicies(o.namespace).Delete(ctx, networkPolicyName(in.K8sName), metav1.DeleteOptions{})
		return nil
	}
	np := buildNetworkPolicy(in, o.namespace)
	if _, err := o.clientset.NetworkingV1().NetworkPolicies(o.namespace).Create(ctx, np, metav1.CreateOptions{}); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("networkpolicy %s: %w", np.Name, err)
		}
		existing, gerr := o.clientset.NetworkingV1().NetworkPolicies(o.namespace).Get(ctx, np.Name, metav1.GetOptions{})
		if gerr != nil {
			return fmt.Errorf("networkpolicy %s get: %w", np.Name, gerr)
		}
		np.ResourceVersion = existing.ResourceVersion
		if _, uerr := o.clientset.NetworkingV1().NetworkPolicies(o.namespace).Update(ctx, np, metav1.UpdateOptions{}); uerr != nil {
			return fmt.Errorf("networkpolicy %s update: %w", np.Name, uerr)
		}
	}
	return nil
}

func (o *k8sOperator) deleteNetworkPolicy(ctx context.Context, k8sName string) error {
	err := o.clientset.NetworkingV1().NetworkPolicies(o.namespace).Delete(ctx, networkPolicyName(k8sName), metav1.DeleteOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}
