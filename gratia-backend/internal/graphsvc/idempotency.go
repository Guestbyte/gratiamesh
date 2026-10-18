package graphsvc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"gratia/internal/repository/graphrepo"

	"github.com/google/uuid"
)

// MakeMutationIdempotencyKey hashes agent, run, and ops for deduplication.
func MakeMutationIdempotencyKey(agentID, runID uuid.UUID, ops []graphrepo.GraphOp) string {
	h := sha256.New()
	h.Write(agentID[:])
	h.Write(runID[:])
	b, _ := json.Marshal(ops)
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

// OpsFromJSON unmarshals ops JSONB from DB or tool args.
func OpsFromJSON(raw []byte) ([]graphrepo.GraphOp, error) {
	var ops []graphrepo.GraphOp
	if err := json.Unmarshal(raw, &ops); err != nil {
		return nil, fmt.Errorf("unmarshal graph ops: %w", err)
	}
	return ops, nil
}

// OpsToJSON marshals ops for storage.
func OpsToJSON(ops []graphrepo.GraphOp) ([]byte, error) {
	b, err := json.Marshal(ops)
	if err != nil {
		return nil, fmt.Errorf("marshal graph ops: %w", err)
	}
	return b, nil
}
