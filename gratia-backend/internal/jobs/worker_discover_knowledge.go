package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/discovery"
	"gratia/internal/graphsvc"
	"gratia/internal/metrics"
	"gratia/internal/textgraphsvc"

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
	if !discovery.KnowledgeDIOn(k) && !discovery.ProfileRunsDiscovery(k.DiscoveryProfile) {
		return nil
	}
	runProfile := discovery.EffectiveDIScanProfile(k)
	if runProfile == "paused" {
		run, perr := w.q.CreateDiscoveryRun(ctx, db.CreateDiscoveryRunParams{
			KnowledgeID: args.KnowledgeID,
			Profile:     "paused",
		})
		if perr != nil {
			return fmt.Errorf("create discovery run: %w", perr)
		}
		details, _ := json.Marshal(map[string]any{
			"paused":  true,
			"reason":  "di_enabled but di_llm_probed=false",
			"trigger": args.Trigger,
			"mode":    args.Mode,
		})
		_, _ = w.q.CompleteDiscoveryRun(ctx, db.CompleteDiscoveryRunParams{
			ID:        run.ID,
			Status:    "completed",
			ErrorText: pgtype.Text{String: "DI paused until LLM probe", Valid: true},
			Details:   details,
		})
		log.Printf("[DiscoverKnowledgeJob] knowledge=%s paused until DI LLM probe", args.KnowledgeID)
		metrics.IncDIDiscoverRun("paused")
		return nil
	}
	if args.Profile != "" {
		if p, perr := discovery.NormalizeProfile(args.Profile); perr == nil {
			runProfile = discovery.EffectiveScanProfile(p)
		}
	}

	run, err := w.q.CreateDiscoveryRun(ctx, db.CreateDiscoveryRunParams{
		KnowledgeID: args.KnowledgeID,
		Profile:     runProfile,
	})
	if err != nil {
		return fmt.Errorf("create discovery run: %w", err)
	}

	start := time.Now()
	counts := map[string]int{"documents": 0, "findings": 0, "graph_collections": 0, "llm_proposals": 0}
	mode := strings.TrimSpace(args.Mode)
	if mode == "" {
		mode = "full"
	}
	docs, err := w.q.ListKnowledgeDocuments(ctx, args.KnowledgeID)
	if err != nil {
		return w.failRun(ctx, run.ID, fmt.Errorf("list documents: %w", err))
	}

	rejected := map[string]struct{}{}
	if keys, kerr := w.q.ListKnowledgeDIRejectedKeys(ctx, args.KnowledgeID); kerr == nil {
		for _, pk := range keys {
			rejected[pk] = struct{}{}
		}
	}

	diReady := discovery.KnowledgeDIReady(k)
	var llmClient textgraphsvc.LLMClient
	modelID := ""
	if diReady {
		var lerr error
		llmClient, modelID, lerr = LLMClientForKnowledgeDI(ctx, w.q, k)
		if lerr != nil {
			log.Printf("[DiscoverKnowledgeJob] knowledge=%s DI LLM route: %v", args.KnowledgeID, lerr)
			llmClient = nil
			modelID = ""
		}
	}

	const maxLLMDocs = 50
	llmDocs := 0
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
		cands := discovery.ScanDocument(input)
		if diReady && mode != "off" && text != "" && llmDocs < maxLLMDocs {
			// Skip pure tabular CSV/JSON for LLM when structural already proposed.
			name := strings.ToLower(doc.FileName)
			tabular := strings.HasSuffix(name, ".csv") || strings.HasSuffix(name, ".json")
			if !tabular || mode == "schema_only" {
				props, perr := discovery.ProposeDataProductsFromText(ctx, llmClient, modelID, doc.FileName, text)
				if perr != nil {
					log.Printf("[DiscoverKnowledgeJob] LLM propose doc=%s: %v", doc.ID, perr)
				} else {
					llmDocs++
					counts["llm_proposals"] += len(props)
					filtered := props[:0]
					for _, p := range props {
						if _, skip := rejected[p.ProductKey]; skip {
							continue
						}
						filtered = append(filtered, p)
					}
					cands = append(cands, discovery.CandidatesFromProposed(doc.ID.String(), doc.FileName, filtered)...)
					if mode == "schema_only" || k.DiSchemaDriftOnSync {
						w.applyPendingFields(ctx, args.KnowledgeID, filtered)
					}
				}
			}
		}
		for _, cand := range cands {
			if cand.FindingType == discovery.FindingDataProductCandidate {
				if pk, _ := cand.Payload["product_key"].(string); pk != "" {
					if _, skip := rejected[pk]; skip {
						continue
					}
				}
			}
			docID := uuid.NullUUID{UUID: doc.ID, Valid: true}
			if err := w.upsertFinding(ctx, args.KnowledgeID, run.ID, docID, cand); err != nil {
				log.Printf("[DiscoverKnowledgeJob] upsert finding knowledge=%s: %v", args.KnowledgeID, err)
				continue
			}
			counts["findings"]++
			if k.DiAutoCreateDp && cand.FindingType == discovery.FindingDataProductCandidate {
				w.maybeAutoCreateDP(ctx, args.KnowledgeID, cand)
			}
		}
	}

	if mode == "full" {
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
	}

	details, _ := json.Marshal(map[string]any{
		"documents_scanned": counts["documents"],
		"findings_upserted": counts["findings"],
		"graph_collections": counts["graph_collections"],
		"llm_proposals":     counts["llm_proposals"],
		"scan_profile":      runProfile,
		"mode":              mode,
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
	metrics.IncDIDiscoverRun("completed")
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
	Mode        string    `json:"mode,omitempty"` // full | schema_only
}

func (w *discoverKnowledgeWorker) maybeAutoCreateDP(ctx context.Context, knowledgeID uuid.UUID, cand discovery.Candidate) {
	pk, _ := cand.Payload["product_key"].(string)
	if pk == "" {
		pk, _ = cand.Payload["name"].(string)
	}
	if pk == "" {
		return
	}
	if _, err := w.q.GetDataProductByKnowledgeProductKey(ctx, db.GetDataProductByKnowledgeProductKeyParams{
		KnowledgeID: uuid.NullUUID{UUID: knowledgeID, Valid: true},
		ProductKey:  pgtype.Text{String: pk, Valid: true},
	}); err == nil {
		return
	}
	// Synthetic finding row for promote path.
	payload, _ := json.Marshal(cand.Payload)
	evidence, _ := json.Marshal(cand.Evidence)
	finding := db.GratiaDiscoveryFinding{
		ID:          uuid.New(),
		KnowledgeID: knowledgeID,
		FindingType: cand.FindingType,
		Payload:     payload,
		Evidence:    evidence,
		Confidence:  cand.Confidence,
		DetectedBy:  cand.DetectedBy,
		Fingerprint: cand.Fingerprint,
	}
	id, err := discovery.PromoteFinding(ctx, w.q, finding, uuid.NullUUID{})
	if err != nil || id == uuid.Nil {
		log.Printf("[DiscoverKnowledgeJob] auto-create dp key=%s: %v", pk, err)
		return
	}
	_, _ = w.q.UpdateDataProductProductKey(ctx, db.UpdateDataProductProductKeyParams{
		ID:         id,
		ProductKey: pgtype.Text{String: pk, Valid: true},
	})
	// Certify gate requires owner_function; default to the knowledge collection name.
	if k, kerr := w.q.GetKnowledgeByID(ctx, knowledgeID); kerr == nil && strings.TrimSpace(k.Name) != "" {
		_, _ = w.q.UpdateDataProductMetricContract(ctx, db.UpdateDataProductMetricContractParams{
			ID:            id,
			OwnerFunction: pgtype.Text{String: strings.TrimSpace(k.Name), Valid: true},
		})
	}
	_, _ = w.q.UpsertKnowledgeDataProductLink(ctx, db.UpsertKnowledgeDataProductLinkParams{
		KnowledgeID:          knowledgeID,
		DataProductID:        id,
		MaterializeOnReindex: true,
	})
}

func (w *discoverKnowledgeWorker) applyPendingFields(ctx context.Context, knowledgeID uuid.UUID, props []discovery.ProposedDP) {
	for _, p := range props {
		if p.ProductKey == "" || len(p.Fields) == 0 {
			continue
		}
		dp, err := w.q.GetDataProductByKnowledgeProductKey(ctx, db.GetDataProductByKnowledgeProductKeyParams{
			KnowledgeID: uuid.NullUUID{UUID: knowledgeID, Valid: true},
			ProductKey:  pgtype.Text{String: p.ProductKey, Valid: true},
		})
		if err != nil {
			continue
		}
		schema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
		existing := map[string]struct{}{}
		for _, f := range dataproducts.UserFieldsExcludingSystem(schema) {
			existing[strings.ToLower(f.Name)] = struct{}{}
		}
		var pending []map[string]any
		_ = json.Unmarshal(dp.PendingFields, &pending)
		pendingNames := map[string]struct{}{}
		for _, pf := range pending {
			if n, _ := pf["name"].(string); n != "" {
				pendingNames[strings.ToLower(n)] = struct{}{}
			}
		}
		changed := false
		for _, f := range p.Fields {
			name := strings.ToLower(strings.TrimSpace(f.Name))
			if name == "" {
				continue
			}
			if _, ok := existing[name]; ok {
				continue
			}
			if _, ok := pendingNames[name]; ok {
				continue
			}
			pending = append(pending, map[string]any{
				"name":         f.Name,
				"type":         f.Type,
				"description":  f.Description,
				"pii_handling": f.PIIHandling,
			})
			pendingNames[name] = struct{}{}
			changed = true
		}
		if !changed {
			continue
		}
		raw, _ := json.Marshal(pending)
		_, _ = w.q.UpdateDataProductPendingFields(ctx, db.UpdateDataProductPendingFieldsParams{
			ID:            dp.ID,
			PendingFields: raw,
		})
	}
}
