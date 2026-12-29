package graphsvc

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"gratia/internal/repository/graphrepo"
)

const maxOpsPerBatch = 20
const maxNameLen = 256
const maxPropsBytes = 4096

var (
	ErrInvalidOp     = errors.New("invalid graph op")
	ErrBatchTooLarge = errors.New("graph mutation batch too large")
	ErrRelTypeDenied    = errors.New("rel_type not allowed")
	ErrEntityTypeDenied = errors.New("entity type not allowed")
	ErrInvalidName   = errors.New("invalid node or rel name")
	ErrPermanent     = errors.New("permanent graph error")
)

// IsPermanent reports whether err is non-retryable.
func IsPermanent(err error) bool {
	return errors.Is(err, ErrPermanent)
}

// ValidateOps checks a mutation batch before enqueue/apply.
func ValidateOps(ops []graphrepo.GraphOp, cfg Config) error {
	if len(ops) == 0 {
		return fmt.Errorf("%w: empty batch", ErrInvalidOp)
	}
	if len(ops) > maxOpsPerBatch {
		return ErrBatchTooLarge
	}
	for i, op := range ops {
		if err := validateOneOp(op, cfg); err != nil {
			return fmt.Errorf("op[%d]: %w", i, err)
		}
	}
	return nil
}

func validateOneOp(op graphrepo.GraphOp, cfg Config) error {
	switch op.Op {
	case graphrepo.OpAddNode:
		if err := validateName(op.Name); err != nil {
			return err
		}
		label := strings.TrimSpace(op.Label)
		if label == "" {
			label = "Entity"
		}
		if !cfg.EntityTypeAllowed(label) {
			return ErrEntityTypeDenied
		}
		return validateProperties(op.Properties)
	case graphrepo.OpAddEdge:
		if op.RelType == "" {
			return fmt.Errorf("%w: rel_type required", ErrInvalidOp)
		}
		if !cfg.RelTypeAllowed(op.RelType) {
			return ErrRelTypeDenied
		}
		if !hasNodeRef(op.SourceName, op.SourceNodeID) || !hasNodeRef(op.TargetName, op.TargetNodeID) {
			return fmt.Errorf("%w: source and target required", ErrInvalidOp)
		}
		return validateProperties(op.Properties)
	case graphrepo.OpUpdateNode:
		if !hasNodeRef(op.Name, op.NodeID) {
			return fmt.Errorf("%w: node_id or name required", ErrInvalidOp)
		}
		if lb := strings.TrimSpace(op.Label); lb != "" && !cfg.EntityTypeAllowed(lb) {
			return ErrEntityTypeDenied
		}
		return validateProperties(op.Properties)
	case graphrepo.OpDeleteNode:
		if !hasNodeRef(op.Name, op.NodeID) {
			return fmt.Errorf("%w: node_id or name required", ErrInvalidOp)
		}
		return nil
	case graphrepo.OpDeleteEdge:
		if op.EdgeID == "" && (op.SourceNodeID == "" || op.TargetNodeID == "" || op.RelType == "") {
			return fmt.Errorf("%w: edge_id or (source, target, rel_type) required", ErrInvalidOp)
		}
		return nil
	default:
		return fmt.Errorf("%w: unknown op %q", ErrInvalidOp, op.Op)
	}
}

func validateName(name string) error {
	n := strings.TrimSpace(name)
	if n == "" || utf8.RuneCountInString(n) > maxNameLen {
		return ErrInvalidName
	}
	return nil
}

func validateProperties(m map[string]any) error {
	if m == nil {
		return nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("%w: properties not JSON-serializable", ErrInvalidOp)
	}
	if len(b) > maxPropsBytes {
		return fmt.Errorf("%w: properties too large", ErrInvalidOp)
	}
	return nil
}

func hasNodeRef(name, id string) bool {
	return strings.TrimSpace(name) != "" || strings.TrimSpace(id) != ""
}
