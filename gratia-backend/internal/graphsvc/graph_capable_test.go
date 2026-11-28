package graphsvc

import (
	"testing"

	"gratia/internal/db"
)

func TestIsGraphCapable(t *testing.T) {
	if IsGraphCapable(db.GratiaKnowledge{SourceType: "files"}) {
		t.Fatal("files without DI must not be graph-capable")
	}
	if !IsGraphCapable(db.GratiaKnowledge{SourceType: "graph"}) {
		t.Fatal("legacy graph collection")
	}
	k := db.GratiaKnowledge{SourceType: "files", DiEnabled: true, DiLLMProbed: true}
	if !EmbeddedDIGraph(k) || !IsGraphCapable(k) {
		t.Fatal("DI on+probed files KB is embedded graph")
	}
	if EmbeddedDIGraph(db.GratiaKnowledge{SourceType: "files", DiEnabled: true}) {
		t.Fatal("DI on without probe is paused")
	}
}
