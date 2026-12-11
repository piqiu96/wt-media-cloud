package bootstrap

import (
	"context"
	"errors"
	"os/signal"
	"syscall"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/logger"
	"github.com/wt-media/wt-media-cloud/internal/jobs"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	images "github.com/wt-media/wt-media-cloud/internal/modules/image/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/interaction"
	production "github.com/wt-media/wt-media-cloud/internal/modules/production/service"
	publicationrepo "github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
	publishing "github.com/wt-media/wt-media-cloud/internal/modules/publish/service"
	work "github.com/wt-media/wt-media-cloud/internal/modules/work/service"
	"github.com/wt-media/wt-media-cloud/internal/scheduler"
	"gorm.io/gorm"
)

func newObservedScheduler() *scheduler.Scheduler {
	runner := scheduler.New()
	runner.OnError = func(name string, err error) {
		logger.Job().Warnf("job=%s error=%v", name, err)
	}
	runner.OnPanic = func(name string, recovered any, stack []byte) {
		logger.Panic().Errorf("job=%s panic=%v\n%s", name, recovered, string(stack))
	}
	return runner
}

func runSchedulerProcess() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := config.Get()
	runner := newObservedScheduler()
	runner.Register("discovery-schedule", cfg.Scheduler.DiscoveryInterval.Duration, func(ctx context.Context) error {
		return jobs.RunDiscoverySchedule(ctx)
	})
	runner.Register("proxy-expiry", cfg.Scheduler.ProxyExpiryInterval.Duration, func(ctx context.Context) error {
		return jobs.RunProxyExpiry(ctx)
	})
	runner.Register("session-cleanup", cfg.Scheduler.SessionCleanupInterval.Duration, func(ctx context.Context) error {
		return jobs.RunSessionCleanup(ctx)
	})
	runner.Start(ctx)
	<-ctx.Done()
	return nil
}

func runComposeSchedulerProcess() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	runner := newObservedScheduler()
	runner.Register("compose-schedule", config.Get().Scheduler.ComposeInterval.Duration, jobs.RunComposeSchedule)
	runner.Start(ctx)
	<-ctx.Done()
	return nil
}

func runWorkerProcess() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ConfigureFileReferences()
	cfg := config.Get()
	runner := newObservedScheduler()
	runner.Register("work-replication", cfg.Scheduler.WorkerInterval.Duration, func(ctx context.Context) error { return work.RunReplication(ctx, replicationPublisher{}) })
	runner.Register("discovery-worker", cfg.Scheduler.WorkerInterval.Duration, func(ctx context.Context) error {
		return jobs.RunDiscoveryWorker(ctx, cfg.Scheduler.WorkerBatchSize)
	})
	// The preparation worker shares the discovery worker's interval rather than
	// taking a key of its own. Both drain a queue by polling, both get their own
	// goroutine here and neither overlaps itself, and the interval that suits one
	// suits the other: it is how long an idle worker waits between looks, not how
	// long a job may take. A second key would have to be added to both config trees
	// and to their validation, and the process would refuse to start until an
	// operator edited two files, to tune a number nothing needs to tune separately.
	runner.Register("material-prepare-worker", cfg.Scheduler.WorkerInterval.Duration, func(ctx context.Context) error {
		return jobs.RunMaterialPrepareWorker(ctx)
	})
	// The transfer reconciliation shares the discovery worker's interval for the
	// same reason the preparation worker does: it is a polled sweep, the interval
	// is how long an idle worker waits between looks, and a 5s idempotent UPDATE
	// that usually touches zero rows needs no knob of its own. It lives in the
	// worker process rather than the scheduler process because that is the only
	// one the deployment runs — the reconcile exists to finish tasks the executor
	// abandoned, and a sweep no process runs is exactly the dead code that left
	// cancelled downloads stuck.
	runner.Register("publication-plan-settlement", 5*time.Second, func(ctx context.Context) error {
		return publishing.Wired().ReconcileStoppingPlans(ctx)
	})
	runner.Register("publication-enqueue", 5*time.Second, func(context.Context) error {
		return publishing.ExecutionStore().QueueDue(time.Now().UTC())
	})
	runner.Register("publication-public-check", 30*time.Second, func(context.Context) error {
		return publishing.ExecutionStore().SchedulePublicCheck(time.Now().UTC())
	})
	runner.Register("publication-reconcile", 30*time.Second, func(context.Context) error {
		return publishing.ExecutionStore().InterruptStale(time.Now().UTC())
	})
	runner.Register("interaction-unopened-scene-reconcile", 30*time.Second, func(ctx context.Context) error {
		return interaction.ReconcileUnopenedScenes(ctx, time.Now().UTC())
	})
	runner.Register("interaction-claim-cleanup", time.Hour, func(ctx context.Context) error {
		return interaction.CleanupClaimRequests(ctx, time.Now().UTC())
	})
	runner.Register("work-replication-request-cleanup", time.Hour, func(ctx context.Context) error {
		return work.CleanupReplicationRequests(ctx, time.Now().UTC())
	})
	runner.Register("file-thumbnail", cfg.Scheduler.WorkerInterval.Duration, files.ThumbnailSweep())
	runner.Register("file-replaced-cover-cleanup", cfg.Scheduler.WorkerInterval.Duration, files.ReplacedCoverSweep())
	runner.Register("material-cover-thumbnail", cfg.Scheduler.WorkerInterval.Duration, production.MaterialCoverSweep())
	runner.Register("storage-retention-gc", time.Hour, production.StorageRetentionSweep())
	runner.Register("file-original-retention", cfg.Scheduler.WorkerInterval.Duration, files.CoverReclaimSweep(func(tx *gorm.DB, id int64) (bool, error) {
		for _, check := range []func(*gorm.DB, int64) error{images.CheckFileReferences, production.CheckOutputFileReferences, work.CheckReplicationFileReferences} {
			if err := check(tx, id); err != nil {
				if errors.Is(err, files.ErrInUse) {
					return false, nil
				}
				return false, err
			}
		}
		return publicationrepo.CoverReclaimEligible(tx, id)
	}))
	runner.Register("transfer-reconcile", cfg.Scheduler.WorkerInterval.Duration, func(ctx context.Context) error {
		return jobs.RunTransferReconcile(ctx)
	})
	runner.Start(ctx)
	<-ctx.Done()
	return nil
}
