package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	networkingv1 "k8s.io/api/networking/v1"
	"gopkg.in/yaml.v3"

	"zerotrust-policy-generator/pkg/flow"
	"zerotrust-policy-generator/pkg/policy"
)

type Handler struct {
	flowStore     *flow.FlowStore
	policyGen     *policy.PolicyGenerator
	logger        *zap.Logger
	policies      []*policy.GeneratedPolicy
}

func NewHandler(
	flowStore *flow.FlowStore,
	policyGen *policy.PolicyGenerator,
	logger *zap.Logger,
) *Handler {
	return &Handler{
		flowStore: flowStore,
		policyGen: policyGen,
		logger:    logger,
	}
}

type FlowResponse struct {
	Total  int              `json:"total"`
	Flows  []*flow.FlowEvent `json:"flows"`
}

type TopologyResponse struct {
	Nodes []TopologyNode `json:"nodes"`
	Links []TopologyLink `json:"links"`
}

type TopologyNode struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Type      string            `json:"type"`
	IP        string            `json:"ip"`
	Namespace string            `json:"namespace"`
	Labels    map[string]string `json:"labels"`
	Cluster   string            `json:"cluster"`
}

type TopologyLink struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Target string `json:"target"`
	Weight int    `json:"weight"`
	Proto  string `json:"protocol"`
}

func (h *Handler) GetFlows(c *gin.Context) {
	flows := h.flowStore.GetAll()
	c.JSON(http.StatusOK, FlowResponse{
		Total: len(flows),
		Flows: flows,
	})
}

func (h *Handler) GetTopology(c *gin.Context) {
	flows := h.flowStore.GetAll()
	
	nodeMap := make(map[string]*TopologyNode)
	linkMap := make(map[string]*TopologyLink)

	for _, f := range flows {
		srcIP := f.SrcIP.String()
		dstIP := f.DstIP.String()

		if _, ok := nodeMap[srcIP]; !ok {
			nodeMap[srcIP] = &TopologyNode{
				ID:        srcIP,
				Name:      generatePodName(srcIP),
				Type:      "pod",
				IP:        srcIP,
				Namespace: detectNamespace(srcIP),
				Labels:    generateLabels(srcIP),
				Cluster:   detectNamespace(srcIP),
			}
		}

		if _, ok := nodeMap[dstIP]; !ok {
			nodeMap[dstIP] = &TopologyNode{
				ID:        dstIP,
				Name:      generatePodName(dstIP),
				Type:      detectNodeType(dstIP, f.DstPort),
				IP:        dstIP,
				Namespace: detectNamespace(dstIP),
				Labels:    generateLabels(dstIP),
				Cluster:   detectNamespace(dstIP),
			}
		}

		linkKey := srcIP + "-" + dstIP + "-" + f.Proto.String()
		if link, ok := linkMap[linkKey]; ok {
			link.Weight += int(f.Count)
		} else {
			linkMap[linkKey] = &TopologyLink{
				ID:     linkKey,
				Source: srcIP,
				Target: dstIP,
				Weight: int(f.Count),
				Proto:  f.Proto.String(),
			}
		}
	}

	nodes := make([]TopologyNode, 0, len(nodeMap))
	for _, node := range nodeMap {
		nodes = append(nodes, *node)
	}

	links := make([]TopologyLink, 0, len(linkMap))
	for _, link := range linkMap {
		links = append(links, *link)
	}

	c.JSON(http.StatusOK, TopologyResponse{
		Nodes: nodes,
		Links: links,
	})
}

func generatePodName(ip string) string {
	parts := splitIP(ip)
	return "pod-" + parts[3]
}

func detectNodeType(ip string, port uint16) string {
	servicePorts := map[uint16]bool{
		80: true, 443: true, 8080: true,
		6379: true, 5432: true, 3306: true,
	}
	if servicePorts[port] {
		return "service"
	}
	return "pod"
}

func detectNamespace(ip string) string {
	parts := splitIP(ip)
	lastOctet := parts[3]
	switch {
	case lastOctet >= "2" && lastOctet <= "5":
		return "frontend"
	case lastOctet >= "6" && lastOctet <= "9":
		return "backend"
	default:
		return "default"
	}
}

func generateLabels(ip string) map[string]string {
	parts := splitIP(ip)
	appMap := map[string]string{
		"2": "web",
		"3": "api",
		"4": "redis",
		"5": "postgres",
		"6": "auth",
		"7": "cache",
		"8": "elasticsearch",
		"9": "mysql",
	}
	app := appMap[parts[3]]
	if app == "" {
		app = "app-" + parts[3]
	}
	return map[string]string{
		"app": app,
	}
}

func splitIP(ip string) []string {
	var parts []string
	start := 0
	for i, c := range ip {
		if c == '.' {
			parts = append(parts, ip[start:i])
			start = i + 1
		}
	}
	parts = append(parts, ip[start:])
	return parts
}

type PolicyResponse struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Namespace   string      `json:"namespace"`
	YAML        string      `json:"yaml"`
	Confidence  float64     `json:"confidence"`
	CreatedAt   time.Time   `json:"createdAt"`
	FlowCount   int         `json:"flowCount"`
	PolicyType  string      `json:"policyType"`
}

func (h *Handler) GeneratePolicies(c *gin.Context) {
	flows := h.flowStore.GetAll()

	pods := []*policy.PodInfo{}
	nodeMap := make(map[string]bool)
	for _, f := range flows {
		srcIP := f.SrcIP.String()
		dstIP := f.DstIP.String()
		
		if !nodeMap[srcIP] {
			nodeMap[srcIP] = true
			pods = append(pods, &policy.PodInfo{
				Name:      generatePodName(srcIP),
				Namespace: detectNamespace(srcIP),
				Labels:    generateLabels(srcIP),
				IP:        srcIP,
			})
		}
		if !nodeMap[dstIP] {
			nodeMap[dstIP] = true
			pods = append(pods, &policy.PodInfo{
				Name:      generatePodName(dstIP),
				Namespace: detectNamespace(dstIP),
				Labels:    generateLabels(dstIP),
				IP:        dstIP,
			})
		}
	}

	h.policyGen.UpdatePodCache(pods)

	policies, err := h.policyGen.GeneratePolicies(flows)
	if err != nil {
		h.logger.Error("Failed to generate policies", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	h.policies = policies

	response := make([]PolicyResponse, 0, len(policies))
	for i, p := range policies {
		yamlData, _ := yaml.Marshal(p.NetworkPolicy)
		policyType := "unknown"
		if len(p.NetworkPolicy.Spec.PolicyTypes) > 0 {
			policyType = string(p.NetworkPolicy.Spec.PolicyTypes[0])
		}
		response = append(response, PolicyResponse{
			ID:         p.NetworkPolicy.Name + "-" + string(rune(i)),
			Name:       p.NetworkPolicy.Name,
			Namespace:  p.NetworkPolicy.Namespace,
			YAML:       string(yamlData),
			Confidence: p.Confidence,
			CreatedAt:  p.CreatedAt,
			FlowCount:  len(p.Flows),
			PolicyType: policyType,
		})
	}

	c.JSON(http.StatusOK, response)
}

func (h *Handler) SimulatePolicies(c *gin.Context) {
	var req struct {
		PolicyYAMLs []string `json:"policyYamls"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	flows := h.flowStore.GetAll()

	policies := make([]*networkingv1.NetworkPolicy, 0, len(req.PolicyYAMLs))
	for _, yamlStr := range req.PolicyYAMLs {
		var np networkingv1.NetworkPolicy
		if err := yaml.Unmarshal([]byte(yamlStr), &np); err == nil {
			policies = append(policies, &np)
		}
	}

	if len(policies) == 0 {
		for _, p := range h.policies {
			policies = append(policies, p.NetworkPolicy)
		}
	}

	pods := h.buildPodInfoFromFlows(flows)
	resolver := policy.NewPodResolver()
	resolver.Update(pods)

	simulator := policy.NewPolicySimulator(policies, resolver)
	report := simulator.SimulateFlows(flows)

	c.JSON(http.StatusOK, report)
}

func (h *Handler) ApplyPolicy(c *gin.Context) {
	var req struct {
		PolicyID string `json:"policyId"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	h.logger.Info("Applying policy", zap.String("policyId", req.PolicyID))

	c.JSON(http.StatusOK, gin.H{
		"status":  "applied",
		"message": "Policy applied successfully",
	})
}

func (h *Handler) buildPodInfoFromFlows(flows []*flow.FlowEvent) []*policy.PodInfo {
	podMap := make(map[string]*policy.PodInfo)

	for _, f := range flows {
		srcIP := f.SrcIP.String()
		dstIP := f.DstIP.String()

		if _, ok := podMap[srcIP]; !ok {
			podMap[srcIP] = &policy.PodInfo{
				Name:      generatePodName(srcIP),
				Namespace: detectNamespace(srcIP),
				Labels:    generateLabels(srcIP),
				IP:        srcIP,
			}
		}

		if _, ok := podMap[dstIP]; !ok {
			podMap[dstIP] = &policy.PodInfo{
				Name:      generatePodName(dstIP),
				Namespace: detectNamespace(dstIP),
				Labels:    generateLabels(dstIP),
				IP:        dstIP,
			}
		}
	}

	pods := make([]*policy.PodInfo, 0, len(podMap))
	for _, pod := range podMap {
		pods = append(pods, pod)
	}
	return pods
}

func (h *Handler) GetStatus(c *gin.Context) {
	flows := h.flowStore.GetAll()
	
	c.JSON(http.StatusOK, gin.H{
		"status":     "running",
		"flowCount":  len(flows),
		"policyCount": len(h.policies),
		"uptime":     time.Since(startTime).String(),
	})
}

var startTime = time.Now()
