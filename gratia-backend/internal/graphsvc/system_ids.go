package graphsvc

import "github.com/google/uuid"

// SystemExtractionAgentID labels auto-extracted graph mutations in
// idempotency keys. It is not stored in agents — DB agent_id is NULL.
var SystemExtractionAgentID = uuid.MustParse("00000000-0000-0000-0000-00000000a007")

// SystemExtractionRunID labels auto-extracted runs when no agent_run exists.
var SystemExtractionRunID = uuid.MustParse("00000000-0000-0000-0000-00000000e007")

func nullableAgentID(id uuid.UUID) uuid.NullUUID {
	if id == uuid.Nil || id == SystemExtractionAgentID {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: id, Valid: true}
}

func nullableRunID(id uuid.UUID) uuid.NullUUID {
	if id == uuid.Nil || id == SystemExtractionRunID {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: id, Valid: true}
}
