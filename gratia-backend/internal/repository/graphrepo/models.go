package graphrepo

import (
	"time"

	"github.com/google/uuid"
)

// Node is a graph vertex scoped to one knowledge collection.
type Node struct {
	ID          uuid.UUID
	KnowledgeID uuid.UUID
	Label       string
	Name        string
	Properties  []byte
	Version     int32
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Edge is a directed relationship between two nodes.
type Edge struct {
	ID           uuid.UUID
	KnowledgeID  uuid.UUID
	SourceNodeID uuid.UUID
	TargetNodeID uuid.UUID
	RelType      string
	Properties   []byte
	Weight       float32
	CreatedAt    time.Time
}

// WalkNode is a node reached during graph traversal.
type WalkNode struct {
	ID    uuid.UUID
	Name  string
	Label string
	Depth int
}

// OpKind identifies a mutation operation type.
type OpKind string

const (
	OpAddNode    OpKind = "add_node"
	OpAddEdge    OpKind = "add_edge"
	OpUpdateNode OpKind = "update_node"
	OpDeleteNode OpKind = "delete_node"
	OpDeleteEdge OpKind = "delete_edge"
)

// GraphOp is one mutation step in a batch.
type GraphOp struct {
	Op              OpKind            `json:"op"`
	Name            string            `json:"name,omitempty"`
	Label           string            `json:"label,omitempty"`
	NodeID          string            `json:"node_id,omitempty"`
	SourceName      string            `json:"source_name,omitempty"`
	TargetName      string            `json:"target_name,omitempty"`
	SourceNodeID    string            `json:"source_node_id,omitempty"`
	TargetNodeID    string            `json:"target_node_id,omitempty"`
	RelType         string            `json:"rel_type,omitempty"`
	EdgeID          string            `json:"edge_id,omitempty"`
	Properties      map[string]any    `json:"properties,omitempty"`
	Weight          float32           `json:"weight,omitempty"`
	ExpectedVersion int32             `json:"expected_version,omitempty"`
}
