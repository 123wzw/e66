package policy

import (
	"fmt"
	"net"
	"strings"
	"time"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"zerotrust-policy-generator/pkg/flow"
)

type PodInfo struct {
	Name      string
	Namespace string
	Labels    map[string]string
	IP        string
}

type PolicyGenerator struct {
	podCache    map[string]*PodInfo
	serviceCache map[string]*ServiceInfo
}

type ServiceInfo struct {
	Name      string
	Namespace string
	Labels    map[string]string
	IP        string
	Ports     []int32
}

type GeneratedPolicy struct {
	NetworkPolicy *networkingv1.NetworkPolicy
	Flows         []*flow.FlowEvent
	Confidence    float64
	CreatedAt     time.Time
}

func NewPolicyGenerator() *PolicyGenerator {
	return &PolicyGenerator{
		podCache:     make(map[string]*PodInfo),
		serviceCache: make(map[string]*ServiceInfo),
	}
}

func (g *PolicyGenerator) UpdatePodCache(pods []*PodInfo) {
	g.podCache = make(map[string]*PodInfo)
	for _, pod := range pods {
		g.podCache[pod.IP] = pod
	}
}

func (g *PolicyGenerator) UpdateServiceCache(services []*ServiceInfo) {
	g.serviceCache = make(map[string]*ServiceInfo)
	for _, svc := range services {
		g.serviceCache[svc.IP] = svc
	}
}

func (g *PolicyGenerator) GeneratePolicies(flows []*flow.FlowEvent) ([]*GeneratedPolicy, error) {
	ingressRules := make(map[string][]networkingv1.NetworkPolicyIngressRule)
	egressRules := make(map[string][]networkingv1.NetworkPolicyEgressRule)

	for _, f := range flows {
		srcPod := g.findPodByIP(f.SrcIP)
		dstPod := g.findPodByIP(f.DstIP)

		if dstPod != nil {
			rule := g.createIngressRule(f, srcPod)
			key := fmt.Sprintf("%s/%s", dstPod.Namespace, dstPod.Name)
			ingressRules[key] = append(ingressRules[key], rule)
		}

		if srcPod != nil {
			rule := g.createEgressRule(f, dstPod)
			key := fmt.Sprintf("%s/%s", srcPod.Namespace, srcPod.Name)
			egressRules[key] = append(egressRules[key], rule)
		}
	}

	var policies []*GeneratedPolicy

	for key, rules := range ingressRules {
		parts := strings.Split(key, "/")
		namespace, name := parts[0], parts[1]

		pod := g.findPodByName(namespace, name)
		if pod == nil {
			continue
		}

		policy := &networkingv1.NetworkPolicy{
			TypeMeta: metav1.TypeMeta{
				APIVersion: "networking.k8s.io/v1",
				Kind:       "NetworkPolicy",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      fmt.Sprintf("auto-%s-ingress", name),
				Namespace: namespace,
				Labels: map[string]string{
					"generated-by": "zerotrust-policy-generator",
					"policy-type":  "ingress",
				},
				Annotations: map[string]string{
					"zerotrust.io/generated-at": time.Now().Format(time.RFC3339),
				},
			},
			Spec: networkingv1.NetworkPolicySpec{
				PodSelector: metav1.LabelSelector{
					MatchLabels: pod.Labels,
				},
				PolicyTypes: []networkingv1.PolicyType{
					networkingv1.PolicyTypeIngress,
				},
				Ingress: g.deduplicateIngressRules(rules),
			},
		}

		policies = append(policies, &GeneratedPolicy{
			NetworkPolicy: policy,
			Flows:         g.filterFlowsForPod(flows, pod),
			Confidence:    g.calculateConfidence(rules),
			CreatedAt:     time.Now(),
		})
	}

	for key, rules := range egressRules {
		parts := strings.Split(key, "/")
		namespace, name := parts[0], parts[1]

		pod := g.findPodByName(namespace, name)
		if pod == nil {
			continue
		}

		policy := &networkingv1.NetworkPolicy{
			TypeMeta: metav1.TypeMeta{
				APIVersion: "networking.k8s.io/v1",
				Kind:       "NetworkPolicy",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      fmt.Sprintf("auto-%s-egress", name),
				Namespace: namespace,
				Labels: map[string]string{
					"generated-by": "zerotrust-policy-generator",
					"policy-type":  "egress",
				},
				Annotations: map[string]string{
					"zerotrust.io/generated-at": time.Now().Format(time.RFC3339),
				},
			},
			Spec: networkingv1.NetworkPolicySpec{
				PodSelector: metav1.LabelSelector{
					MatchLabels: pod.Labels,
				},
				PolicyTypes: []networkingv1.PolicyType{
					networkingv1.PolicyTypeEgress,
				},
				Egress: g.deduplicateEgressRules(rules),
			},
		}

		policies = append(policies, &GeneratedPolicy{
			NetworkPolicy: policy,
			Flows:         g.filterFlowsForPod(flows, pod),
			Confidence:    g.calculateEgressConfidence(rules),
			CreatedAt:     time.Now(),
		})
	}

	return policies, nil
}

func (g *PolicyGenerator) createIngressRule(f *flow.FlowEvent, srcPod *PodInfo) networkingv1.NetworkPolicyIngressRule {
	port := networkingv1.NetworkPolicyPort{
		Protocol: g.protocolToK8s(f.Proto),
		Port:     &intstr.IntOrString{IntVal: int32(f.DstPort)},
	}

	var from []networkingv1.NetworkPolicyPeer
	if srcPod != nil {
		from = append(from, networkingv1.NetworkPolicyPeer{
			PodSelector: &metav1.LabelSelector{
				MatchLabels: srcPod.Labels,
			},
			NamespaceSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"kubernetes.io/metadata.name": srcPod.Namespace,
				},
			},
		})
	} else {
		from = append(from, networkingv1.NetworkPolicyPeer{
			IPBlock: &networkingv1.IPBlock{
				CIDR: fmt.Sprintf("%s/32", f.SrcIP.String()),
			},
		})
	}

	return networkingv1.NetworkPolicyIngressRule{
		From:  from,
		Ports: []networkingv1.NetworkPolicyPort{port},
	}
}

func (g *PolicyGenerator) createEgressRule(f *flow.FlowEvent, dstPod *PodInfo) networkingv1.NetworkPolicyEgressRule {
	port := networkingv1.NetworkPolicyPort{
		Protocol: g.protocolToK8s(f.Proto),
		Port:     &intstr.IntOrString{IntVal: int32(f.DstPort)},
	}

	var to []networkingv1.NetworkPolicyPeer
	if dstPod != nil {
		to = append(to, networkingv1.NetworkPolicyPeer{
			PodSelector: &metav1.LabelSelector{
				MatchLabels: dstPod.Labels,
			},
			NamespaceSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"kubernetes.io/metadata.name": dstPod.Namespace,
				},
			},
		})
	} else {
		to = append(to, networkingv1.NetworkPolicyPeer{
			IPBlock: &networkingv1.IPBlock{
				CIDR: fmt.Sprintf("%s/32", f.DstIP.String()),
			},
		})
	}

	return networkingv1.NetworkPolicyEgressRule{
		To:    to,
		Ports: []networkingv1.NetworkPolicyPort{port},
	}
}

func (g *PolicyGenerator) protocolToK8s(p flow.Protocol) *networkingv1.Protocol {
	var proto networkingv1.Protocol
	switch p {
	case flow.ProtocolTCP:
		proto = networkingv1.ProtocolTCP
	case flow.ProtocolUDP:
		proto = networkingv1.ProtocolUDP
	default:
		proto = networkingv1.ProtocolTCP
	}
	return &proto
}

func (g *PolicyGenerator) findPodByIP(ip net.IP) *PodInfo {
	return g.podCache[ip.String()]
}

func (g *PolicyGenerator) findPodByName(namespace, name string) *PodInfo {
	for _, pod := range g.podCache {
		if pod.Namespace == namespace && strings.HasPrefix(pod.Name, name) {
			return pod
		}
	}
	return nil
}

func (g *PolicyGenerator) deduplicateIngressRules(rules []networkingv1.NetworkPolicyIngressRule) []networkingv1.NetworkPolicyIngressRule {
	seen := make(map[string]bool)
	var result []networkingv1.NetworkPolicyIngressRule

	for _, rule := range rules {
		key := g.ingressRuleKey(rule)
		if !seen[key] {
			seen[key] = true
			result = append(result, rule)
		}
	}
	return result
}

func (g *PolicyGenerator) deduplicateEgressRules(rules []networkingv1.NetworkPolicyEgressRule) []networkingv1.NetworkPolicyEgressRule {
	seen := make(map[string]bool)
	var result []networkingv1.NetworkPolicyEgressRule

	for _, rule := range rules {
		key := g.egressRuleKey(rule)
		if !seen[key] {
			seen[key] = true
			result = append(result, rule)
		}
	}
	return result
}

func (g *PolicyGenerator) ingressRuleKey(rule networkingv1.NetworkPolicyIngressRule) string {
	var parts []string
	for _, from := range rule.From {
		if from.PodSelector != nil {
			parts = append(parts, fmt.Sprintf("pod:%v", from.PodSelector.MatchLabels))
		}
		if from.IPBlock != nil {
			parts = append(parts, fmt.Sprintf("ip:%s", from.IPBlock.CIDR))
		}
	}
	for _, port := range rule.Ports {
		parts = append(parts, fmt.Sprintf("port:%s/%d", *port.Protocol, port.Port.IntVal))
	}
	return strings.Join(parts, "|")
}

func (g *PolicyGenerator) egressRuleKey(rule networkingv1.NetworkPolicyEgressRule) string {
	var parts []string
	for _, to := range rule.To {
		if to.PodSelector != nil {
			parts = append(parts, fmt.Sprintf("pod:%v", to.PodSelector.MatchLabels))
		}
		if to.IPBlock != nil {
			parts = append(parts, fmt.Sprintf("ip:%s", to.IPBlock.CIDR))
		}
	}
	for _, port := range rule.Ports {
		parts = append(parts, fmt.Sprintf("port:%s/%d", *port.Protocol, port.Port.IntVal))
	}
	return strings.Join(parts, "|")
}

func (g *PolicyGenerator) calculateConfidence(rules []networkingv1.NetworkPolicyIngressRule) float64 {
	base := 0.5
	uniqueSources := make(map[string]bool)
	for _, rule := range rules {
		for _, from := range rule.From {
			if from.PodSelector != nil {
				uniqueSources[fmt.Sprintf("%v", from.PodSelector.MatchLabels)] = true
			}
		}
	}
	confidence := base + (float64(len(uniqueSources)) * 0.1)
	if confidence > 1.0 {
		confidence = 1.0
	}
	return confidence
}

func (g *PolicyGenerator) calculateEgressConfidence(rules []networkingv1.NetworkPolicyEgressRule) float64 {
	base := 0.5
	uniqueDests := make(map[string]bool)
	for _, rule := range rules {
		for _, to := range rule.To {
			if to.PodSelector != nil {
				uniqueDests[fmt.Sprintf("%v", to.PodSelector.MatchLabels)] = true
			}
		}
	}
	confidence := base + (float64(len(uniqueDests)) * 0.1)
	if confidence > 1.0 {
		confidence = 1.0
	}
	return confidence
}

func (g *PolicyGenerator) filterFlowsForPod(flows []*flow.FlowEvent, pod *PodInfo) []*flow.FlowEvent {
	var result []*flow.FlowEvent
	for _, f := range flows {
		if f.SrcIP.String() == pod.IP || f.DstIP.String() == pod.IP {
			result = append(result, f)
		}
	}
	return result
}
