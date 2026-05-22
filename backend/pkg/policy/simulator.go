package policy

import (
	"fmt"
	"net"
	"strings"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"zerotrust-policy-generator/pkg/flow"
)

type TrafficAction string

const (
	ActionAllow   TrafficAction = "ALLOW"
	ActionDeny    TrafficAction = "DENY"
	ActionUnknown TrafficAction = "UNKNOWN"
)

type SimulationResult struct {
	Flow          *flow.FlowEvent  `json:"flow"`
	Action        TrafficAction    `json:"action"`
	MatchedPolicy string           `json:"matchedPolicy,omitempty"`
	Reason        string           `json:"reason,omitempty"`
	Severity      string           `json:"severity,omitempty"`
}

type ConflictType string

const (
	ConflictOverlap      ConflictType = "OVERLAP"
	ConflictContradict   ConflictType = "CONTRADICT"
	ConflictShadow       ConflictType = "SHADOW"
	ConflictRedundant    ConflictType = "REDUNDANT"
	ConflictMissingDefault ConflictType = "MISSING_DEFAULT"
)

type PolicyConflict struct {
	Type          ConflictType `json:"type"`
	Severity      string       `json:"severity"`
	PolicyA       string       `json:"policyA"`
	PolicyB       string       `json:"policyB,omitempty"`
	Description   string       `json:"description"`
	Recommendation string      `json:"recommendation"`
	AffectedFlows int          `json:"affectedFlows"`
}

type PolicySuggestion struct {
	Type         string `json:"type"`
	Severity     string `json:"severity"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	CurrentYAML  string `json:"currentYaml,omitempty"`
	SuggestedYAML string `json:"suggestedYaml,omitempty"`
}

type SimulationReport struct {
	TotalFlows        int                `json:"totalFlows"`
	AllowedFlows      int                `json:"allowedFlows"`
	DeniedFlows       int                `json:"deniedFlows"`
	UnknownFlows      int                `json:"unknownFlows"`
	DeniedFlowDetails []SimulationResult `json:"deniedFlowDetails"`
	Conflicts         []PolicyConflict   `json:"conflicts"`
	Suggestions       []PolicySuggestion `json:"suggestions"`
	RiskScore         float64            `json:"riskScore"`
}

type PolicySimulator struct {
	policies    []*networkingv1.NetworkPolicy
	podResolver *PodResolver
}

type PodResolver struct {
	podByIP   map[string]*PodInfo
	podByLabel map[string]map[string][]*PodInfo
}

func NewPodResolver() *PodResolver {
	return &PodResolver{
		podByIP:   make(map[string]*PodInfo),
		podByLabel: make(map[string]map[string][]*PodInfo),
	}
}

func (r *PodResolver) Update(pods []*PodInfo) {
	r.podByIP = make(map[string]*PodInfo)
	r.podByLabel = make(map[string]map[string][]*PodInfo)

	for _, pod := range pods {
		r.podByIP[pod.IP] = pod

		for k, v := range pod.Labels {
			key := fmt.Sprintf("%s=%s", k, v)
			if _, ok := r.podByLabel[key]; !ok {
				r.podByLabel[key] = make(map[string][]*PodInfo)
			}
			r.podByLabel[key][pod.Namespace] = append(r.podByLabel[key][pod.Namespace], pod)
		}
	}
}

func (r *PodResolver) GetByIP(ip string) *PodInfo {
	return r.podByIP[ip]
}

func NewPolicySimulator(policies []*networkingv1.NetworkPolicy, resolver *PodResolver) *PolicySimulator {
	return &PolicySimulator{
		policies:    policies,
		podResolver: resolver,
	}
}

func (s *PolicySimulator) SimulateFlow(f *flow.FlowEvent) SimulationResult {
	dstPod := s.podResolver.GetByIP(f.DstIP.String())
	if dstPod == nil {
		return SimulationResult{
			Flow:    f,
			Action:  ActionUnknown,
			Reason:  "Destination pod not found in resolver",
		}
	}

	srcPod := s.podResolver.GetByIP(f.SrcIP.String())

	result := SimulationResult{
		Flow:   f,
		Action: ActionDeny,
		Reason: "No matching allow rule found (default deny)",
	}

	for _, policy := range s.policies {
		if policy.Namespace != dstPod.Namespace {
			continue
		}

		if !s.matchPodSelector(policy.Spec.PodSelector, dstPod.Labels) {
			continue
		}

		hasIngress := false
		for _, pt := range policy.Spec.PolicyTypes {
			if pt == networkingv1.PolicyTypeIngress {
				hasIngress = true
				break
			}
		}
		if !hasIngress && len(policy.Spec.Ingress) == 0 {
			continue
		}

		for _, rule := range policy.Spec.Ingress {
			if s.matchIngressRule(rule, srcPod, f) {
				result.Action = ActionAllow
				result.MatchedPolicy = fmt.Sprintf("%s/%s", policy.Namespace, policy.Name)
				result.Reason = fmt.Sprintf("Matched ingress rule in policy %s", policy.Name)
				return result
			}
		}
	}

	return result
}

func (s *PolicySimulator) matchPodSelector(selector metav1.LabelSelector, labels map[string]string) bool {
	if len(selector.MatchLabels) == 0 && len(selector.MatchExpressions) == 0 {
		return true
	}

	for k, v := range selector.MatchLabels {
		if labels[k] != v {
			return false
		}
	}

	for _, expr := range selector.MatchExpressions {
		if !s.matchLabelExpression(expr, labels) {
			return false
		}
	}

	return true
}

func (s *PolicySimulator) matchLabelExpression(expr metav1.LabelSelectorRequirement, labels map[string]string) bool {
	value := labels[expr.Key]

	switch expr.Operator {
	case metav1.LabelSelectorOpIn:
		for _, v := range expr.Values {
			if value == v {
				return true
			}
		}
		return false
	case metav1.LabelSelectorOpNotIn:
		for _, v := range expr.Values {
			if value == v {
				return false
			}
		}
		return true
	case metav1.LabelSelectorOpExists:
		_, exists := labels[expr.Key]
		return exists
	case metav1.LabelSelectorOpDoesNotExist:
		_, exists := labels[expr.Key]
		return !exists
	}

	return false
}

func (s *PolicySimulator) matchIngressRule(rule networkingv1.NetworkPolicyIngressRule, srcPod *PodInfo, f *flow.FlowEvent) bool {
	if len(rule.Ports) > 0 {
		portMatched := false
		for _, port := range rule.Ports {
			if s.matchPort(port, f) {
				portMatched = true
				break
			}
		}
		if !portMatched {
			return false
		}
	}

	if len(rule.From) == 0 {
		return true
	}

	for _, from := range rule.From {
		if s.matchNetworkPolicyPeer(from, srcPod, f) {
			return true
		}
	}

	return false
}

func (s *PolicySimulator) matchPort(port networkingv1.NetworkPolicyPort, f *flow.FlowEvent) bool {
	if port.Protocol != nil {
		proto := string(*port.Protocol)
		flowProto := "TCP"
		if f.Proto == flow.ProtocolUDP {
			flowProto = "UDP"
		}
		if !strings.EqualFold(proto, flowProto) {
			return false
		}
	}

	if port.Port != nil {
		portNum := int32(f.DstPort)
		if port.Port.IntVal != portNum {
			return false
		}
	}

	return true
}

func (s *PolicySimulator) matchNetworkPolicyPeer(peer networkingv1.NetworkPolicyPeer, srcPod *PodInfo, f *flow.FlowEvent) bool {
	if peer.PodSelector != nil || peer.NamespaceSelector != nil {
		if srcPod == nil {
			return false
		}

		nsMatch := true
		if peer.NamespaceSelector != nil {
			nsLabels := map[string]string{
				"kubernetes.io/metadata.name": srcPod.Namespace,
			}
			nsMatch = s.matchPodSelector(*peer.NamespaceSelector, nsLabels)
		}

		podMatch := true
		if peer.PodSelector != nil {
			podMatch = s.matchPodSelector(*peer.PodSelector, srcPod.Labels)
		}

		return nsMatch && podMatch
	}

	if peer.IPBlock != nil {
		_, cidr, err := net.ParseCIDR(peer.IPBlock.CIDR)
		if err != nil {
			return false
		}

		srcIP := net.ParseIP(f.SrcIP.String())
		if !cidr.Contains(srcIP) {
			return false
		}

		for _, except := range peer.IPBlock.Except {
			_, exceptCidr, err := net.ParseCIDR(except)
			if err == nil && exceptCidr.Contains(srcIP) {
				return false
			}
		}

		return true
	}

	return false
}

func (s *PolicySimulator) SimulateFlows(flows []*flow.FlowEvent) *SimulationReport {
	report := &SimulationReport{
		TotalFlows: len(flows),
	}

	deniedSet := make(map[string]SimulationResult)

	for _, f := range flows {
		result := s.SimulateFlow(f)

		switch result.Action {
		case ActionAllow:
			report.AllowedFlows++
		case ActionDeny:
			report.DeniedFlows++
			key := fmt.Sprintf("%s:%d-%s:%d", f.SrcIP, f.SrcPort, f.DstIP, f.DstPort)
			if existing, ok := deniedSet[key]; !ok || f.Count > existing.Flow.Count {
				deniedSet[key] = result
			}
		case ActionUnknown:
			report.UnknownFlows++
		}
	}

	for _, result := range deniedSet {
		result.Severity = s.calculateSeverity(result.Flow.Count)
		report.DeniedFlowDetails = append(report.DeniedFlowDetails, result)
	}

	report.Conflicts = s.DetectConflicts()
	report.Suggestions = s.GenerateSuggestions(report)
	report.RiskScore = s.calculateRiskScore(report)

	return report
}

func (s *PolicySimulator) calculateSeverity(count uint64) string {
	switch {
	case count >= 1000:
		return "critical"
	case count >= 100:
		return "high"
	case count >= 10:
		return "medium"
	default:
		return "low"
	}
}

func (s *PolicySimulator) calculateRiskScore(report *SimulationReport) float64 {
	if report.TotalFlows == 0 {
		return 0
	}

	score := 0.0
	for _, detail := range report.DeniedFlowDetails {
		weight := 1.0
		switch detail.Severity {
		case "critical":
			weight = 10.0
		case "high":
			weight = 5.0
		case "medium":
			weight = 2.0
		}
		score += weight
	}

	normalized := score / float64(report.TotalFlows) * 100
	if normalized > 100 {
		normalized = 100
	}
	return normalized
}

func (s *PolicySimulator) DetectConflicts() []PolicyConflict {
	var conflicts []PolicyConflict

	conflicts = append(conflicts, s.detectOverlappingPolicies()...)
	conflicts = append(conflicts, s.detectShadowedPolicies()...)
	conflicts = append(conflicts, s.detectRedundantPolicies()...)

	return conflicts
}

func (s *PolicySimulator) detectOverlappingPolicies() []PolicyConflict {
	var conflicts []PolicyConflict

	for i := 0; i < len(s.policies); i++ {
		for j := i + 1; j < len(s.policies); j++ {
			p1 := s.policies[i]
			p2 := s.policies[j]

			if p1.Namespace != p2.Namespace {
				continue
			}

			overlap, affectedPods := s.checkSelectorOverlap(p1.Spec.PodSelector, p2.Spec.PodSelector)
			if overlap {
				conflict := PolicyConflict{
					Type:         ConflictOverlap,
					Severity:     "medium",
					PolicyA:      fmt.Sprintf("%s/%s", p1.Namespace, p1.Name),
					PolicyB:      fmt.Sprintf("%s/%s", p2.Namespace, p2.Name),
					Description:  fmt.Sprintf("Both policies apply to %d overlapping pods", affectedPods),
					Recommendation: "Consider merging these policies or using more specific selectors",
					AffectedFlows: affectedPods,
				}
				conflicts = append(conflicts, conflict)
			}
		}
	}

	return conflicts
}

func (s *PolicySimulator) checkSelectorOverlap(s1, s2 metav1.LabelSelector) (bool, int) {
	if len(s1.MatchLabels) == 0 && len(s1.MatchExpressions) == 0 {
		return true, 10
	}
	if len(s2.MatchLabels) == 0 && len(s2.MatchExpressions) == 0 {
		return true, 10
	}

	commonLabels := 0
	for k1, v1 := range s1.MatchLabels {
		if v2, ok := s2.MatchLabels[k1]; ok && v1 == v2 {
			commonLabels++
		}
	}

	if commonLabels > 0 {
		return true, commonLabels * 2
	}

	return false, 0
}

func (s *PolicySimulator) detectShadowedPolicies() []PolicyConflict {
	var conflicts []PolicyConflict

	for i := 0; i < len(s.policies); i++ {
		for j := i + 1; j < len(s.policies); j++ {
			p1 := s.policies[i]
			p2 := s.policies[j]

			if p1.Namespace != p2.Namespace {
				continue
			}

			if s.isPolicyShadowed(p1, p2) {
				conflict := PolicyConflict{
					Type:         ConflictShadow,
					Severity:     "high",
					PolicyA:      fmt.Sprintf("%s/%s", p1.Namespace, p1.Name),
					PolicyB:      fmt.Sprintf("%s/%s", p2.Namespace, p2.Name),
					Description:  fmt.Sprintf("Policy %s is completely shadowed by %s", p1.Name, p2.Name),
					Recommendation: "Consider removing the shadowed policy as it has no effect",
					AffectedFlows: 5,
				}
				conflicts = append(conflicts, conflict)
			}
		}
	}

	return conflicts
}

func (s *PolicySimulator) isPolicyShadowed(p1, p2 *networkingv1.NetworkPolicy) bool {
	if !s.isSubsetSelector(p2.Spec.PodSelector, p1.Spec.PodSelector) {
		return false
	}

	return len(p1.Spec.Ingress) <= len(p2.Spec.Ingress)
}

func (s *PolicySimulator) isSubsetSelector(super, sub metav1.LabelSelector) bool {
	if len(super.MatchLabels) == 0 && len(super.MatchExpressions) == 0 {
		return true
	}

	for k, v := range super.MatchLabels {
		if sub.MatchLabels[k] != v {
			return false
		}
	}

	return true
}

func (s *PolicySimulator) detectRedundantPolicies() []PolicyConflict {
	var conflicts []PolicyConflict

	for _, policy := range s.policies {
		if len(policy.Spec.Ingress) == 0 && len(policy.Spec.Egress) == 0 {
			conflict := PolicyConflict{
				Type:         ConflictRedundant,
				Severity:     "low",
				PolicyA:      fmt.Sprintf("%s/%s", policy.Namespace, policy.Name),
				Description:  fmt.Sprintf("Policy %s has no rules defined", policy.Name),
				Recommendation: "Consider removing this empty policy or adding rules to it",
				AffectedFlows: 0,
			}
			conflicts = append(conflicts, conflict)
		}
	}

	return conflicts
}

func (s *PolicySimulator) GenerateSuggestions(report *SimulationReport) []PolicySuggestion {
	var suggestions []PolicySuggestion

	if len(report.DeniedFlowDetails) > 0 {
		suggestions = append(suggestions, s.generateAllowRuleSuggestions(report.DeniedFlowDetails)...)
	}

	suggestions = append(suggestions, s.generateBestPracticeSuggestions()...)

	return suggestions
}

func (s *PolicySimulator) generateAllowRuleSuggestions(deniedFlows []SimulationResult) []PolicySuggestion {
	var suggestions []PolicySuggestion

	portGroup := make(map[uint16][]*flow.FlowEvent)
	srcGroup := make(map[string][]*flow.FlowEvent)

	for _, result := range deniedFlows {
		f := result.Flow
		portGroup[f.DstPort] = append(portGroup[f.DstPort], f)
		srcGroup[f.SrcIP.String()] = append(srcGroup[f.SrcIP.String()], f)
	}

	for port, flows := range portGroup {
		if len(flows) >= 3 {
			srcIPs := make([]string, 0, len(flows))
			for _, f := range flows {
				srcIPs = append(srcIPs, f.SrcIP.String())
			}

			suggestion := PolicySuggestion{
				Type:        "ADD_RULE",
				Severity:    s.getMaxSeverity(flows),
				Title:       fmt.Sprintf("添加端口 %d 的入站规则", port),
				Description: fmt.Sprintf("检测到 %d 条流量被端口 %d 拦截，建议添加入站允许规则", len(flows), port),
				SuggestedYAML: s.generatePolicyYAML(port, srcIPs),
			}
			suggestions = append(suggestions, suggestion)
		}
	}

	return suggestions
}

func (s *PolicySimulator) getMaxSeverity(flows []*flow.FlowEvent) string {
	maxCount := uint64(0)
	for _, f := range flows {
		if f.Count > maxCount {
			maxCount = f.Count
		}
	}

	switch {
	case maxCount >= 1000:
		return "critical"
	case maxCount >= 100:
		return "high"
	case maxCount >= 10:
		return "medium"
	default:
		return "low"
	}
}

func (s *PolicySimulator) generatePolicyYAML(port uint16, srcIPs []string) string {
	uniqueIPs := make(map[string]bool)
	for _, ip := range srcIPs {
		uniqueIPs[ip] = true
	}

	fromBlocks := ""
	for ip := range uniqueIPs {
		fromBlocks += fmt.Sprintf(`        - ipBlock:
            cidr: %s/32
`, ip)
	}

	return fmt.Sprintf(`apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-port-%d
spec:
  podSelector: {}
  policyTypes:
  - Ingress
  ingress:
  - from:
%s    ports:
    - protocol: TCP
      port: %d
`, port, fromBlocks, port)
}

func (s *PolicySimulator) generateBestPracticeSuggestions() []PolicySuggestion {
	var suggestions []PolicySuggestion

	hasDefaultDeny := false
	for _, policy := range s.policies {
		for _, pt := range policy.Spec.PolicyTypes {
			if pt == networkingv1.PolicyTypeIngress && len(policy.Spec.Ingress) == 0 {
				hasDefaultDeny = true
				break
			}
		}
	}

	if !hasDefaultDeny && len(s.policies) > 0 {
		suggestion := PolicySuggestion{
			Type:        "BEST_PRACTICE",
			Severity:    "medium",
			Title:       "建议添加默认拒绝策略",
			Description: "未检测到默认拒绝所有入站流量的策略，建议添加以实现零信任",
			SuggestedYAML: `apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: default-deny-ingress
spec:
  podSelector: {}
  policyTypes:
  - Ingress
`,
		}
		suggestions = append(suggestions, suggestion)
	}

	return suggestions
}
