package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/appsettings"
	"gratia/internal/autoscaling"
	"gratia/internal/db"
	"gratia/internal/jobcontrol"
	"gratia/internal/knowledgesvc"
	"gratia/internal/llmgateway"
	"gratia/internal/metrics"
	"gratia/internal/observability"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	defaultPollInterval       = 500 * time.Millisecond
	maxPollInterval           = 5 * time.Second
	defaultMaxConcurrentJobs  = int(appsettings.MaxConcurrentJobsDefault)
	jobHeartbeatInterval      = 15 * time.Second
	jobOrphanReclaimSecs      = 120 // running but never heartbeated after claim
	jobStaleReclaimSecs       = 900 // no heartbeat update (long work or zombie)
	reconcileBifrostStaleSecs = 240 // kind-specific: Bifrost bulk sync can run several minutes
)

// Runner polls gratia.background_jobs and executes workers.
type Runner struct {
	Queries  *db.Queries
	Gateway  llmgateway.Gateway
	Stop     chan struct{}
	wakeCh   chan struct{}
	workerID string

	// running tracks in-flight jobs on this process. Cap comes from
	// app_settings.max_concurrent_jobs (live-read; no restart required).
	running atomic.Int32
}

func StartRunner(ctx context.Context, queries *db.Queries, gateway llmgateway.Gateway) *Runner {
	host, _ := os.Hostname()
	if host == "" {
		host = "gratia"
	}
	r := &Runner{
		Queries:  queries,
		Gateway:  gateway,
		Stop:     make(chan struct{}),
		wakeCh:   make(chan struct{}, 1),
		workerID: fmt.Sprintf("%s-%d", host, os.Getpid()),
	}
	go r.listen(ctx)
	go r.loop(ctx)
	_ = observability.RunScheduledTask(ctx, "reconcile_stale_jobs_startup", func(ctx context.Context) error {
		r.reconcileStaleJobs(ctx)
		return nil
	})
	return r
}

func (r *Runner) listen(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		conn, err := openNotifyConn(ctx)
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		if err := listenNotifyLoop(ctx, conn, r.signalWake); err != nil {
			_ = conn.Close(context.WithoutCancel(ctx))
			if ctx.Err() != nil {
				return
			}
			time.Sleep(time.Second)
			continue
		}
		_ = conn.Close(context.WithoutCancel(ctx))
		return
	}
}

// openNotifyConn opens a dedicated session for LISTEN (outside pgxpool) so the
// permanent wait does not consume GRATIA_DB_POOL_MAX_CONNS.
func openNotifyConn(ctx context.Context) (*pgx.Conn, error) {
	connectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(connectCtx, db.DatabaseURL())
	if err != nil {
		return nil, fmt.Errorf("notify connect: %w", err)
	}
	if _, err := conn.Exec(ctx, "LISTEN "+NotifyChannel); err != nil {
		_ = conn.Close(context.WithoutCancel(ctx))
		return nil, fmt.Errorf("notify listen: %w", err)
	}
	return conn, nil
}

func listenNotifyLoop(ctx context.Context, conn *pgx.Conn, onNotify func()) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		if n != nil {
			onNotify()
		}
	}
}

func (r *Runner) signalWake() {
	select {
	case r.wakeCh <- struct{}{}:
	default:
	}
}

func (r *Runner) loop(ctx context.Context) {
	reconcileTicker := time.NewTicker(1 * time.Minute)
	purgeTicker := time.NewTicker(1 * time.Hour)
	defer reconcileTicker.Stop()
	defer purgeTicker.Stop()

	_ = observability.RunScheduledTask(ctx, "reconcile_stale_indexes", func(ctx context.Context) error {
		knowledgesvc.ReconcileAllStaleIndexes(ctx, r.Queries)
		return nil
	})
	_ = observability.RunScheduledTask(ctx, "purge_old_jobs", func(ctx context.Context) error {
		days := r.jobRetentionDays(ctx)
		_, err := r.Queries.PurgeOldBackgroundJobs(ctx, days)
		if err != nil {
			return err
		}
		_, err = r.Queries.PurgeOldAutoscalingEvents(ctx, days)
		return err
	})

	pollInterval := defaultPollInterval
	timer := time.NewTimer(pollInterval)
	defer timer.Stop()
	emptyPolls := 0

	for {
		select {
		case <-ctx.Done():
			return
		case <-r.Stop:
			return
		case <-reconcileTicker.C:
			r.reconcileStaleJobs(ctx)
			_ = observability.RunScheduledTask(ctx, "reconcile_stale_indexes", func(ctx context.Context) error {
				knowledgesvc.ReconcileAllStaleIndexes(ctx, r.Queries)
				return nil
			})
		case <-purgeTicker.C:
			_ = observability.RunScheduledTask(ctx, "purge_old_jobs", func(ctx context.Context) error {
				days := r.jobRetentionDays(ctx)
				if n, err := r.Queries.PurgeOldBackgroundJobs(ctx, days); err == nil && n > 0 {
					log.Printf("[Jobs] purged %d background jobs older than %d days", n, days)
				}
				if n, err := r.Queries.PurgeOldAutoscalingEvents(ctx, days); err == nil && n > 0 {
					log.Printf("[Jobs] purged %d autoscaling events older than %d days", n, days)
				}
				PurgeProductRetention(ctx, r.Queries, time.Now())
				BackfillSealedSecrets(ctx, r.Queries)
				if err := ReconcileObjectStorage(ctx, r.Queries); err != nil {
					log.Printf("[Jobs] object reconcile: %v", err)
				}
				return nil
			})
		case <-r.wakeCh:
			pollInterval = defaultPollInterval
			emptyPolls = 0
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(pollInterval)
			r.fillDispatch(ctx)
		case <-timer.C:
			if r.fillDispatch(ctx) {
				pollInterval = defaultPollInterval
				emptyPolls = 0
			} else {
				emptyPolls++
				pollInterval = nextPollInterval(emptyPolls)
			}
			timer.Reset(pollInterval)
		}
	}
}

func nextPollInterval(emptyPolls int) time.Duration {
	switch {
	case emptyPolls >= 4:
		return maxPollInterval
	case emptyPolls >= 2:
		return 2 * time.Second
	case emptyPolls >= 1:
		return time.Second
	default:
		return defaultPollInterval
	}
}

func (r *Runner) maxConcurrentJobs(ctx context.Context) int {
	row, err := r.Queries.GetAppSettings(ctx)
	if err != nil {
		return defaultMaxConcurrentJobs
	}
	n := int(row.MaxConcurrentJobs)
	if n < int(appsettings.MaxConcurrentJobsMin) {
		return defaultMaxConcurrentJobs
	}
	if n > int(appsettings.MaxConcurrentJobsMax) {
		return int(appsettings.MaxConcurrentJobsMax)
	}
	return n
}

func (r *Runner) jobRetentionDays(ctx context.Context) int32 {
	row, err := r.Queries.GetAppSettings(ctx)
	if err != nil {
		return appsettings.JobRetentionDaysDefault
	}
	return appsettings.NormalizeJobRetentionDays(row.JobRetentionDays)
}

func (r *Runner) fillDispatch(ctx context.Context) bool {
	max := r.maxConcurrentJobs(ctx)
	dispatched := false
	for range max {
		if !r.tryDispatch(ctx, max) {
			break
		}
		dispatched = true
	}
	return dispatched
}

func (r *Runner) reconcileStaleJobs(ctx context.Context) {
	var total int64
	if n, err := r.Queries.ReclaimStaleRunningBackgroundJobsByKind(ctx, db.ReclaimStaleRunningBackgroundJobsByKindParams{
		Kind:      KindReconcileBifrost,
		StaleSecs: int32(reconcileBifrostStaleSecs),
	}); err == nil && n > 0 {
		total += n
		log.Printf("[Jobs] reclaimed %d stale %s jobs", n, KindReconcileBifrost)
	}
	if n, err := r.Queries.ReclaimOrphanedRunningBackgroundJobs(ctx, jobOrphanReclaimSecs); err == nil && n > 0 {
		total += n
		log.Printf("[Jobs] reclaimed %d orphaned running background jobs (no heartbeat)", n)
	}
	if n, err := r.Queries.ReclaimStaleRunningBackgroundJobs(ctx, jobStaleReclaimSecs); err == nil && n > 0 {
		total += n
		log.Printf("[Jobs] reclaimed %d stale running background jobs", n)
	}
	if total > 0 {
		metrics.AddReaperReclaimed(total)
		alerts.MaybeJobsReaperReclaimed(ctx, r.Queries, total, "jobs.runner")
	}
}

func (r *Runner) tryDispatch(ctx context.Context, max int) bool {
	for {
		cur := r.running.Load()
		if int(cur) >= max {
			return false
		}
		if r.running.CompareAndSwap(cur, cur+1) {
			break
		}
	}

	job, err := r.Queries.ClaimNextBackgroundJob(ctx, db.ClaimNextBackgroundJobParams{
		WorkerID:   r.workerID,
		MaxRunning: int64(max),
	})
	if err != nil {
		r.running.Add(-1)
		if err == pgx.ErrNoRows {
			return false
		}
		return false
	}

	go r.runJob(ctx, job)
	return true
}

func (r *Runner) runJob(parentCtx context.Context, job db.GratiaBackgroundJob) {
	defer r.running.Add(-1)

	workCtx, cancel := context.WithCancel(parentCtx)
	defer cancel()

	var hbWG sync.WaitGroup
	hbWG.Add(1)
	go func() {
		defer hbWG.Done()
		if !r.ownHeartbeat(workCtx, job.ID) {
			cancel()
			return
		}
		ticker := time.NewTicker(jobHeartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-workCtx.Done():
				return
			case <-ticker.C:
				if !r.ownHeartbeat(workCtx, job.ID) {
					cancel()
					return
				}
			}
		}
	}()

	j := &Job{
		ID:          job.ID,
		Args:        job.Args,
		Attempts:    int(job.Attempts),
		MaxAttempts: int(job.MaxAttempts),
		Kind:        job.Kind,
	}

	dlq := &DLQMiddleware{Queries: r.Queries}
	worker := r.workerFor(job.Kind)
	if worker == nil {
		cancel()
		hbWG.Wait()
		r.finishJob(parentCtx, job, fmt.Errorf("%w: unknown job kind: %s", ErrPermanent, job.Kind))
		return
	}

	workErr := observability.RunBackgroundJob(workCtx, job.Kind, job.ID, func(ctx context.Context) error {
		return dlq.Wrap(worker)(ctx, j)
	})
	cancel()
	hbWG.Wait()
	r.finishJob(parentCtx, job, workErr)
	if job.Kind == KindExtractEntities && (workErr == nil || errors.Is(workErr, ErrPermanent)) {
		r.fillExtractBacklog(parentCtx, job.Args)
	}
}

// ownHeartbeat reports whether this process still owns the running row.
// A database error keeps ownership (the reaper handles a dead database).
// Zero rows means the job was reclaimed; the caller must cancel the work.
func (r *Runner) ownHeartbeat(ctx context.Context, jobID int64) bool {
	n, err := r.Queries.TouchBackgroundJobHeartbeat(ctx, db.TouchBackgroundJobHeartbeatParams{
		ID:       jobID,
		WorkerID: pgtype.Text{String: r.workerID, Valid: r.workerID != ""},
	})
	if err != nil {
		log.Printf("[Jobs] heartbeat job_id=%d worker=%s: %v", jobID, r.workerID, err)
		return true
	}
	if n == 0 {
		log.Printf("[Jobs] heartbeat job_id=%d worker=%s: lost ownership; cancelling", jobID, r.workerID)
		return false
	}
	return true
}

// fillExtractBacklog tops up ExtractEntitiesJob pending slots in the same
// queue after a terminal run (success or permanent fail).
func (r *Runner) fillExtractBacklog(ctx context.Context, args []byte) {
	var a ExtractEntitiesJobArgs
	if err := json.Unmarshal(args, &a); err != nil || a.GraphKnowledgeID == uuid.Nil {
		return
	}
	source := a.SourceKnowledgeID
	if source == uuid.Nil {
		source = a.GraphKnowledgeID
	}
	knowledgesvc.MaybeFillExtractEntities(ctx, r.Queries, a.GraphKnowledgeID, source)
}

func (r *Runner) finishJob(ctx context.Context, job db.GratiaBackgroundJob, workErr error) {
	lastErr := pgtype.Text{}
	if workErr != nil {
		lastErr = pgtype.Text{String: workErr.Error(), Valid: true}
		var rows int64
		var err error
		if errors.Is(workErr, ErrPermanent) {
			rows, err = r.Queries.FailRunningBackgroundJobPermanent(ctx, db.FailRunningBackgroundJobPermanentParams{
				ID:        job.ID,
				WorkerID:  pgtype.Text{String: r.workerID, Valid: true},
				LastError: lastErr,
			})
			if jobcontrol.IsProviderQuotaError(workErr) {
				_ = jobcontrol.TripCircuit(ctx, r.Queries, job.Kind, workErr.Error())
			}
		} else {
			rows, err = r.Queries.FailRunningBackgroundJob(ctx, db.FailRunningBackgroundJobParams{
				ID:        job.ID,
				WorkerID:  pgtype.Text{String: r.workerID, Valid: true},
				LastError: lastErr,
			})
		}
		if err != nil {
			log.Printf("[Jobs] fail job_id=%d worker=%s: %v", job.ID, r.workerID, err)
			return
		}
		if rows == 0 {
			log.Printf("[Jobs] fail job_id=%d worker=%s: no running row (already reclaimed?)", job.ID, r.workerID)
		}
		return
	}
	rows, err := r.Queries.CompleteRunningBackgroundJob(ctx, db.CompleteRunningBackgroundJobParams{
		ID:       job.ID,
		WorkerID: pgtype.Text{String: r.workerID, Valid: true},
	})
	if err != nil {
		log.Printf("[Jobs] complete job_id=%d worker=%s: %v", job.ID, r.workerID, err)
		return
	}
	if rows == 0 {
		log.Printf("[Jobs] complete job_id=%d worker=%s: no running row (already reclaimed?)", job.ID, r.workerID)
	}
}

func (r *Runner) workerFor(kind string) func(context.Context, *Job) error {
	switch kind {
	case KindIngestKnowledge:
		return (&IngestKnowledgeWorker{Queries: r.Queries}).Work
	case KindIngestKnowledgeDocument:
		return (&IngestKnowledgeDocumentWorker{Queries: r.Queries}).Work
	case KindSyncKnowledgeS3:
		return (&SyncKnowledgeS3Worker{Queries: r.Queries}).Work
	case KindSyncKnowledgeDrive:
		return (&SyncKnowledgeDriveWorker{Queries: r.Queries}).Work
	case KindSyncKnowledgeGit:
		return (&SyncKnowledgeGitWorker{Queries: r.Queries}).Work
	case KindSyncKnowledgeWeb:
		return (&SyncKnowledgeWebWorker{Queries: r.Queries}).Work
	case KindSyncKnowledgeRSS:
		return (&SyncKnowledgeRSSWorker{Queries: r.Queries}).Work
	case KindSyncKnowledgeMicrosoft365:
		return (&SyncKnowledgeMicrosoft365Worker{Queries: r.Queries}).Work
	case KindSyncKnowledgeAzureBlob:
		return (&SyncKnowledgeAzureBlobWorker{Queries: r.Queries}).Work
	case KindSyncKnowledgeSFTP:
		return (&SyncKnowledgeSFTPWorker{Queries: r.Queries}).Work
	case KindReconcileBifrost:
		return (&ReconcileBifrostWorker{Queries: r.Queries, Gateway: r.Gateway}).Work
	case KindReindexEmbeddings:
		return (&ReindexEmbeddingsWorker{Queries: r.Queries, Gateway: r.Gateway}).Work
	case KindReindexKnowledge:
		return (&ReindexKnowledgeWorker{Queries: r.Queries}).Work
	case KindAgentRun:
		return (&AgentRunWorker{Queries: r.Queries, Gateway: r.Gateway}).Work
	case KindResumeHITL:
		return (&ResumeHITLWorker{Queries: r.Queries}).Work
	case KindGraphMutation:
		return (&GraphMutationWorker{Queries: r.Queries}).Work
	case KindExtractEntities:
		return newExtractEntitiesWorker(r.Queries).Work
	case KindReembedGraphEntities:
		return (&ReembedGraphEntitiesWorker{Queries: r.Queries}).Work
	case KindDiscoverKnowledge:
		return (&discoverKnowledgeWorker{q: r.Queries}).Work
	case KindAutoscaleReconcile:
		return (&AutoscaleWorker{Queries: r.Queries}).Work
	case KindExportConfig:
		return (&ExportConfigWorker{Queries: r.Queries}).Work
	case KindWebhookDelivery:
		return (&WebhookDeliveryWorker{Queries: r.Queries}).Work
	case KindEvalRun:
		return (&EvalRunWorker{Queries: r.Queries}).Work
	case KindPromptImprove:
		return (&PromptImproveWorker{Queries: r.Queries}).Work
	case KindQualityCheck:
		return (&qualityCheckWorker{q: r.Queries}).Work
	case KindAgentMemorySync:
		return (&AgentMemorySyncWorker{Queries: r.Queries}).Work
	case KindRebuildHNSW:
		return (&RebuildHNSWWorker{Queries: r.Queries}).Work
	case KindReconcileObjects:
		return (&ReconcileObjectsWorker{Queries: r.Queries}).Work
	case KindKnowledgeEmbeddingSnapshot:
		return (&KnowledgeEmbeddingSnapshotWorker{Queries: r.Queries}).Work
	case KindKnowledgeEmbeddingRestore:
		return (&KnowledgeEmbeddingRestoreWorker{Queries: r.Queries}).Work
	case KindMaterializeRecords:
		return newMaterializeRecordsWorker(r.Queries).Work
	case KindSandboxHelperInvoke:
		return (&SandboxHelperInvokeWorker{Queries: r.Queries}).Work
	default:
		return nil
	}
}

// ScheduleReconcileEvery starts periodic Bifrost reconcile jobs.
func ScheduleReconcileEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[ScheduleReconcileEvery] panic recovered: %v\n%s", rec, debug.Stack())
			}
		}()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "reconcile_bifrost", func(ctx context.Context) error {
					need, err := BifrostMirrorRequired(ctx, q)
					if err != nil {
						return err
					}
					if !need {
						return nil
					}
					if paused, err := jobcontrol.IsKindPaused(ctx, q, KindReconcileBifrost); err != nil {
						return err
					} else if paused {
						return nil
					}
					if err := EnqueueReconcileBifrost(ctx, q, 2); err != nil {
						if errors.Is(err, jobcontrol.ErrKindPaused) {
							return nil
						}
						return err
					}
					return nil
				})
			}
		}
	}()
}

// ScheduleAutoscaleEvery enqueues AutoscaleReconcileJob on a fixed ticker when enabled in settings.
func ScheduleAutoscaleEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[ScheduleAutoscaleEvery] panic recovered: %v\n%s", rec, debug.Stack())
			}
		}()
		if interval <= 0 {
			interval = 30 * time.Second
		}
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "autoscale_reconcile", func(ctx context.Context) error {
					cfg, err := autoscaling.LoadConfig(ctx, q)
					if err != nil {
						return err
					}
					if !cfg.Enabled {
						return nil
					}
					poll := time.Duration(cfg.PollIntervalSec) * time.Second
					if poll > 0 && poll != interval {
						// Interval is fixed at boot; poll_interval_sec is informational for admins.
						// Re-enqueue still respects enabled flag each tick.
					}
					if err := autoscaling.MaybeEnqueueIfEnabled(ctx, q); err != nil {
						if errors.Is(err, jobcontrol.ErrKindPaused) {
							return nil
						}
						return err
					}
					return nil
				})
			}
		}
	}()
}
