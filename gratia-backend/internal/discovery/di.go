package discovery

import "gratia/internal/db"

// KnowledgeDIOn reports whether Data Intelligence should run for this row.
func KnowledgeDIOn(k db.GratiaKnowledge) bool {
	if k.DiEnabled {
		return true
	}
	return ProfileRunsDiscovery(k.DiscoveryProfile)
}

// KnowledgeDIReady reports DI On and LLM probed (jobs may spend tokens).
func KnowledgeDIReady(k db.GratiaKnowledge) bool {
	return k.DiEnabled && k.DiLLMProbed
}

// EffectiveDIScanProfile returns the scan tier used for L0/L1 heuristics.
// When DI is ready, run full structural+LLM path (no degrade-to-lite).
func EffectiveDIScanProfile(k db.GratiaKnowledge) string {
	if KnowledgeDIReady(k) {
		return "deep"
	}
	if k.DiEnabled && !k.DiLLMProbed {
		return "paused"
	}
	return EffectiveScanProfile(k.DiscoveryProfile)
}
