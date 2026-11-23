package knowledgesvc

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

import "gratia/internal/db"

var testKnowledgeID uuid.UUID = uuid.Nil
var testEmbeddingID uuid.UUID = uuid.Nil

func baseKnowledge() db.GratiaKnowledge {
	return db.GratiaKnowledge{
		ID:             testKnowledgeID,
		Name:           "docs",
		SourceType:     "s3",
		SyncSchedule:   pgtype.Text{Valid: false},
		EmbeddingLLMID: uuid.NullUUID{Valid: false},
	}
}

func TestBuildSourceFieldUpdates_NameAndDescription(t *testing.T) {
	current := baseKnowledge()
	res, err := BuildSourceFieldUpdates(current, CollectionUpdateRequest{Name: "renamed"})
	require.NoError(t, err)
	require.Equal(t, res.Params.Name, "renamed")
	require.Equal(t, res.Params.SourceType, "s3")
	require.Equal(t, res.Params.ExtractionMode.Valid, false) // no extraction change
}

func TestBuildSourceFieldUpdates_EmbeddingChangeFlagsReindex(t *testing.T) {
	current := baseKnowledge()
	res, err := BuildSourceFieldUpdates(current, CollectionUpdateRequest{
		Name:           "docs",
		EmbeddingLLMID: testEmbeddingID.String(),
	})
	require.NoError(t, err)
	require.True(t, res.EmbeddingChanged)
	require.True(t, res.Params.EmbeddingLLMID.Valid)
	require.Equal(t, res.Params.EmbeddingLLMID.UUID, testEmbeddingID)
}

func TestBuildSourceFieldUpdates_ExtractionModeSetsReextract(t *testing.T) {
	current := baseKnowledge()
	mode := "internal"
	res, err := BuildSourceFieldUpdates(current, CollectionUpdateRequest{Name: "docs", ExtractionMode: &mode})
	require.NoError(t, err)
	require.True(t, res.ReextractRequired)
	require.True(t, res.Params.ExtractionMode.Valid)
	require.Equal(t, res.Params.ExtractionMode.String, "internal")
}

func TestBuildSourceFieldUpdates_ExtractionInheritNoReextract(t *testing.T) {
	current := baseKnowledge()
	mode := "inherit"
	res, err := BuildSourceFieldUpdates(current, CollectionUpdateRequest{Name: "docs", ExtractionMode: &mode})
	require.NoError(t, err)
	require.False(t, res.ReextractRequired)
}

func TestBuildSourceFieldUpdates_InvalidExtractionMode(t *testing.T) {
	current := baseKnowledge()
	mode := "bogus"
	_, err := BuildSourceFieldUpdates(current, CollectionUpdateRequest{Name: "docs", ExtractionMode: &mode})
	require.Error(t, err)
}

func TestBuildSourceFieldUpdates_SyncScheduleChangeFlags(t *testing.T) {
	current := baseKnowledge()
	schedule := "0 3 * * *"
	res, err := BuildSourceFieldUpdates(current, CollectionUpdateRequest{Name: "docs", SyncSchedule: &schedule})
	require.NoError(t, err)
	require.True(t, res.ScheduleChanged)
	require.True(t, res.SyncSchedule.Valid)
	require.Equal(t, res.SyncSchedule.String, "0 3 * * *")
}

func TestBuildSourceFieldUpdates_InvalidEmbeddingID(t *testing.T) {
	current := baseKnowledge()
	_, err := BuildSourceFieldUpdates(current, CollectionUpdateRequest{Name: "docs", EmbeddingLLMID: "not-a-uuid"})
	require.Error(t, err)
}

func TestBuildSourceFieldUpdates_S3PrefixNormalized(t *testing.T) {
	current := baseKnowledge()
	prefix := "/some/prefix/"
	res, err := BuildSourceFieldUpdates(current, CollectionUpdateRequest{Name: "docs", S3Prefix: &prefix})
	require.NoError(t, err)
	require.True(t, res.Params.S3Prefix.Valid)
	require.Equal(t, res.Params.S3Prefix.String, "some/prefix")
}

func TestBuildSourceFieldUpdates_Init(t *testing.T) {
	testKnowledgeID, _ = uuid.Parse("11111111-2222-4333-8444-555555555555")
	testEmbeddingID, _ = uuid.Parse("aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee")
}
