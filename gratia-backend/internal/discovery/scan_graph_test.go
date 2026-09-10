package discovery

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestScanGraph_PersonAndRelationship(t *testing.T) {
	nodes := []GraphNodeInput{
		{ID: "n1", Label: "Person", Name: "Aboré"},
		{ID: "n2", Label: "Person", Name: "Miuká"},
	}
	edges := []GraphEdgeInput{
		{ID: "e1", RelType: "PARENT_OF", SourceNodeID: "n1", TargetNodeID: "n2"},
	}
	names := map[string]string{"n1": "Aboré", "n2": "MIuká"}

	findings := ScanGraph("graph-1", nodes, edges, names)
	types := map[string]int{}
	for _, f := range findings {
		types[f.FindingType]++
		require.Equal(t, DetectedGraph, f.DetectedBy)
	}
	require.GreaterOrEqual(t, types[FindingGlossaryTerm], 2)
	require.GreaterOrEqual(t, types[FindingDataProductCandidate], 2)
	require.Equal(t, 1, types[FindingRelationship])
}
