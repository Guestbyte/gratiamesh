package discovery

import (
	"encoding/json"
	"strings"
)

const DetectedGraph = "graph"

// GraphNodeInput is a minimal node view for graph-backed discovery.
type GraphNodeInput struct {
	ID         string
	Label      string
	Name       string
	Properties map[string]any
}

// GraphEdgeInput is a minimal edge view for graph-backed discovery.
type GraphEdgeInput struct {
	ID           string
	RelType      string
	SourceNodeID string
	TargetNodeID string
}

// ScanGraph turns materialized graph nodes/edges into discovery candidates.
// Findings attach to the source files knowledge run; evidence cites graph ids.
func ScanGraph(graphKnowledgeID string, nodes []GraphNodeInput, edges []GraphEdgeInput, nodeNameByID map[string]string) []Candidate {
	var out []Candidate
	for _, n := range nodes {
		out = append(out, scanGraphNode(graphKnowledgeID, n)...)
	}
	for _, e := range edges {
		if c := scanGraphEdge(graphKnowledgeID, e, nodeNameByID); c != nil {
			out = append(out, *c)
		}
	}
	return out
}

func scanGraphNode(graphKnowledgeID string, n GraphNodeInput) []Candidate {
	name := strings.TrimSpace(n.Name)
	if name == "" {
		return nil
	}
	label := strings.TrimSpace(n.Label)
	if label == "" {
		label = "Entity"
	}
	term := slugToken(name)
	if term == "" || len(term) < 2 {
		return nil
	}

	var out []Candidate
	conf := graphNodeConfidence(label)
	out = append(out, Candidate{
		FindingType: FindingGlossaryTerm,
		Payload: map[string]any{
			"term":  term,
			"label": label,
			"name":  name,
		},
		Evidence: map[string]any{
			"source":             "graph",
			"graph_knowledge_id":   graphKnowledgeID,
			"graph_node_id":        n.ID,
			"entity_label":         label,
		},
		Confidence:  conf,
		DetectedBy:  DetectedGraph,
		Fingerprint: FingerprintKey(FindingGlossaryTerm, graphKnowledgeID, n.ID, term),
	})

	if dpKind := graphEntityDPKind(label); dpKind != "" {
		out = append(out, Candidate{
			FindingType: FindingDataProductCandidate,
			Payload: map[string]any{
				"kind":   dpKind,
				"name":   term,
				"label":  label,
				"entity": name,
			},
			Evidence: map[string]any{
				"source":           "graph",
				"graph_knowledge_id": graphKnowledgeID,
				"graph_node_id":      n.ID,
			},
			Confidence:  conf - 0.05,
			DetectedBy:  DetectedGraph,
			Fingerprint: FingerprintKey(FindingDataProductCandidate, graphKnowledgeID, n.ID, dpKind, term),
		})
	}

	out = append(out, scanGraphNodeProperties(graphKnowledgeID, n)...)
	return out
}

func scanGraphNodeProperties(graphKnowledgeID string, n GraphNodeInput) []Candidate {
	if len(n.Properties) == 0 {
		return nil
	}
	raw, err := json.Marshal(n.Properties)
	if err != nil {
		return nil
	}
	text := string(raw)
	var out []Candidate
	for _, m := range emailRegex.FindAllString(text, -1) {
		out = append(out, Candidate{
			FindingType: FindingPII,
			Payload: map[string]any{
				"pii_type": "email",
				"sample":   maskEmail(m),
			},
			Evidence: map[string]any{
				"source":             "graph",
				"graph_knowledge_id": graphKnowledgeID,
				"graph_node_id":      n.ID,
				"pattern":            "email",
			},
			Confidence:  0.75,
			DetectedBy:  DetectedGraph,
			Fingerprint: FingerprintKey(FindingPII, graphKnowledgeID, n.ID, "email", m),
		})
	}
	for _, m := range phoneRegex.FindAllString(text, -1) {
		out = append(out, Candidate{
			FindingType: FindingPII,
			Payload: map[string]any{
				"pii_type": "telefono",
				"sample":   maskPhone(m),
			},
			Evidence: map[string]any{
				"source":             "graph",
				"graph_knowledge_id": graphKnowledgeID,
				"graph_node_id":      n.ID,
				"pattern":            "telefono",
			},
			Confidence:  0.7,
			DetectedBy:  DetectedGraph,
			Fingerprint: FingerprintKey(FindingPII, graphKnowledgeID, n.ID, "telefono", m),
		})
	}
	return out
}

func scanGraphEdge(graphKnowledgeID string, e GraphEdgeInput, nodeNameByID map[string]string) *Candidate {
	src := strings.TrimSpace(nodeNameByID[e.SourceNodeID])
	tgt := strings.TrimSpace(nodeNameByID[e.TargetNodeID])
	rel := strings.TrimSpace(e.RelType)
	if src == "" || tgt == "" || rel == "" {
		return nil
	}
	return &Candidate{
		FindingType: FindingRelationship,
		Payload: map[string]any{
			"rel_type":    rel,
			"source_name": src,
			"target_name": tgt,
		},
		Evidence: map[string]any{
			"source":             "graph",
			"graph_knowledge_id": graphKnowledgeID,
			"graph_edge_id":      e.ID,
			"source_node_id":     e.SourceNodeID,
			"target_node_id":     e.TargetNodeID,
		},
		Confidence:  0.8,
		DetectedBy:  DetectedGraph,
		Fingerprint: FingerprintKey(FindingRelationship, graphKnowledgeID, e.ID, rel, src, tgt),
	}
}

func graphNodeConfidence(label string) float32 {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "person", "place", "tribe", "spirit":
		return 0.85
	case "concept":
		return 0.65
	default:
		return 0.75
	}
}

func graphEntityDPKind(label string) string {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "person", "place", "tribe":
		return "entity"
	default:
		return ""
	}
}
