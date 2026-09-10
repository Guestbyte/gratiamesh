package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/discovery"
	"gratia/internal/graphsvc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// discoverKnowledgeWorker runs L0+L1 Data Intelligence scan for one collection.
type discoverKnowledgeWorker struct {
	q *db.Queries
}

func (w *discoverKnowledgeWorker) Work(ctx context.Context, job *Job) error {
	var args DiscoverKnowledgeJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	if args.KnowledgeID == uuid.Nil {
		return fmt.Errorf("%w: knowledge_id required", ErrPermanent)
	}

	k, err := w.q.GetKnowledgeByID(ctx, args.KnowledgeID)
	if err != nil {
		return fmt.Errorf("load knowledge: %w", err)
	}
	profile := k.DiscoveryProfile
	if args.Profile != "" {
		if p, perr := discovery.NormalizeProfile(args.Profile); perr == nil {
			profile = p
		}
	}
	if !discovery.ProfileRunsDiscovery(profile) {
		return nil
	}
	runProfile := profile
	if discovery.EffectiveScanProfile(profile) == "lite" && profile != "lite" {
		runProfile = "lite"
	}

	run, err := w.q.CreateDiscoveryRun(ctx, db.CreateDiscoveryRunParams{
		KnowledgeID: args.KnowledgeID,
		Profile:     runProfile,
	})
	if err != nil {
		return fmt.Errorf("create discovery run: %w", err)
	}

	start := time.Now()
	counts := map[string]int{"documents": 0, "findings": 0, "graph_collections": 0}
	docs, err := w.q.ListKnowledgeDocuments(ctx, args.KnowledgeID)
	if err != nil {
		return w.failRun(ctx, run.ID, fmt.Errorf("list documents: %w", err))
	}

	for _, doc := range docs {
		if doc.Status != "ready" {
			continue
		}
		counts["documents"]++
		text := ""
		if doc.ExtractedText.Valid {
			text = doc.ExtractedText.String
		}
		ct := ""
		if doc.ContentType.Valid {
			ct = doc.ContentType.String
		}
		input := discovery.DocumentInput{
			ID:            doc.ID.String(),
			FileName:      doc.FileName,
			ContentType:   ct,
			ExtractedText: text,
		}
		for _, cand := range discovery.ScanDocument(input) {
			docID := uuid.NullUUID{UUID: doc.ID, Valid: true}
			if err := w.upsertFinding(ctx, args.KnowledgeID, run.ID, docID, cand); err != nil {
				log.Printf("[DiscoverKnowledgeJob] upsert finding knowledge=%s: %v", args.KnowledgeID, err)
				continue
			}
			counts["findings"]++
		}
	}

	graphTargets, gerr := graphsvc.GraphExtractionTargets(ctx, w.q, args.KnowledgeID)
	if gerr != nil {
		return w.failRun(ctx, run.ID, fmt.Errorf("graph targets: %w", gerr))
	}
	for _, graphID := range graphTargets {
		counts["graph_collections"]++
		gFindings, gerr := w.scanLinkedGraph(ctx, graphID)
		if gerr != nil {
			log.Printf("[DiscoverKnowledgeJob] graph scan knowledge=%s graph=%s: %v", args.KnowledgeID, graphID, gerr)
			continue
		}
		for _, cand := range gFindings {
			if err := w.upsertFinding(ctx, args.KnowledgeID, run.ID, uuid.NullUUID{}, cand); err != nil {
				log.Printf("[DiscoverKnowledgeJob] upsert graph finding knowledge=%s: %v", args.KnowledgeID, err)
				continue
			}
			counts["findings"]++
		}
	}

	details, _ := json.Marshal(map[string]any{
		"documents_scanned": counts["documents"],
		"findings_upserted": counts["findings"],
		"graph_collections": counts["graph_collections"],
		"requested_profile": profile,
		"scan_profile":      runProfile,
		"duration_ms":       time.Since(start).Milliseconds(),
	})
	_, err = w.q.CompleteDiscoveryRun(ctx, db.CompleteDiscoveryRunParams{
		ID:        run.ID,
		Status:    "completed",
		ErrorText: pgtype.Text{Valid: false},
		Details:   details,
	})
	if err != nil {
		return fmt.Errorf("complete discovery run: %w", err)
	}
	log.Printf("[DiscoverKnowledgeJob] knowledge=%s profile=%s docs=%d findings=%d",
		args.KnowledgeID, runProfile, counts["documents"], counts["findings"])
	return nil
}

func (w *discoverKnowledgeWorker) upsertFinding(
	ctx context.Context,
	knowledgeID, runID uuid.UUID,
	documentID uuid.NullUUID,
	cand discovery.Candidate,
) error {
	_, err := w.q.UpsertDiscoveryFinding(ctx, db.UpsertDiscoveryFindingParams{
		KnowledgeID: knowledgeID,
		RunID:       uuid.NullUUID{UUID: runID, Valid: true},
		DocumentID:  documentID,
		FindingType: cand.FindingType,
		Payload:     discovery.PayloadJSON(cand),
		Evidence:    discovery.EvidenceJSON(cand),
		Confidence:  cand.Confidence,
		DetectedBy:  cand.DetectedBy,
		Fingerprint: cand.Fingerprint,
	})
	if err == nil {
		alerts.MaybeDiscoveryFindingPII(ctx, w.q, knowledgeID, cand.Fingerprint, cand.FindingType)
		alerts.MaybeDiscoveryFindingDataProduct(ctx, w.q, knowledgeID, cand.Fingerprint, cand.FindingType)
	}
	return err
}

func (w *discoverKnowledgeWorker) scanLinkedGraph(ctx context.Context, graphKnowledgeID uuid.UUID) ([]discovery.Candidate, error) {
	const graphNodeLimit = 10000
	rows, err := w.q.ListGraphNodesForRender(ctx, db.ListGraphNodesForRenderParams{
		KnowledgeID: graphKnowledgeID,
		Limit:       graphNodeLimit,
	})
	if err != nil {
		return nil, err
	}
	edgeRows, err := w.q.ListGraphEdgesForRender(ctx, graphKnowledgeID)
	if err != nil {
		return nil, err
	}

	nodes := make([]discovery.GraphNodeInput, 0, len(rows))
	nameByID := make(map[string]string, len(rows))
	for _, row := range rows {
		id := row.ID.String()
		var props map[string]any
		if len(row.Properties) > 0 {
			_ = json.Unmarshal(row.Properties, &props)
		}
		nodes = append(nodes, discovery.GraphNodeInput{
			ID:         id,
			Label:      row.Label,
			Name:       row.Name,
			Properties: props,
		})
		nameByID[id] = row.Name
	}
	edges := make([]discovery.GraphEdgeInput, 0, len(edgeRows))
	for _, row := range edgeRows {
		edges = append(edges, discovery.GraphEdgeInput{
			ID:           row.ID.String(),
			RelType:      row.RelType,
			SourceNodeID: row.SourceNodeID.String(),
			TargetNodeID: row.TargetNodeID.String(),
		})
	}
	return discovery.ScanGraph(graphKnowledgeID.String(), nodes, edges, nameByID), nil
}

func (w *discoverKnowledgeWorker) failRun(ctx context.Context, runID uuid.UUID, runErr error) error {
	msg := runErr.Error()
	_, _ = w.q.CompleteDiscoveryRun(ctx, db.CompleteDiscoveryRunParams{
		ID:        runID,
		Status:    "failed",
		ErrorText: pgtype.Text{String: msg, Valid: true},
		Details:   []byte(`{}`),
	})
	return runErr
}

// DiscoverKnowledgeJobArgs is the background_jobs payload.
type DiscoverKnowledgeJobArgs struct {
	KnowledgeID uuid.UUID `json:"knowledge_id"`
	Profile     string    `json:"profile,omitempty"`
	Force       bool      `json:"force,omitempty"`
	Trigger     string    `json:"trigger,omitempty"`
}
