package interaction

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/common/hlog"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/localagent"
	publish "github.com/wt-media/wt-media-cloud/internal/modules/publish/service"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func agentOpenScene(interaction bool) app.HandlerFunc {
	return func(_ context.Context, c *app.RequestContext) {
		auth, _ := localagent.AgentAuthFrom(c)
		var input struct {
			LeaseToken string `json:"lease_token"`
		}
		id, err := parseInteractionID(c.Param("id"))
		if err != nil || decodeInteraction(c, &input) != nil || !validLease(input.LeaseToken) {
			respondInteraction(c, nil, ErrInteractionInvalid)
			return
		}
		var itemID uint64
		if interaction {
			itemID, err = parseInteractionID(c.Param("item_id"))
			if err != nil {
				respondInteraction(c, nil, err)
				return
			}
		}
		permitted, err := authorizeScene(database.DB(), auth.User, auth.Session.ID, id, itemID, input.LeaseToken, config.Get().SConf.Interaction.EnabledPlatforms, time.Now().UTC())
		respondAgentReport(c, map[string]bool{"can_open": permitted}, err)
	}
}

func authorizeScene(db *gorm.DB, actor identity.PublicUser, session string, id, itemID uint64, lease string, platforms []string, now time.Time) (bool, error) {
	var allowed bool
	err := db.Transaction(func(tx *gorm.DB) error {
		var use *uint64
		var boundSession, boundLease *string
		workID := id
		if itemID == 0 {
			var sync syncRecord
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&sync, "work_id=?", id).Error; err != nil {
				return wrapState(err)
			}
			use, boundSession, boundLease = sync.ProfileUseID, sync.AgentSessionID, sync.LeaseToken
		} else {
			var task Task
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&task, "id=? AND operator_id=?", id, actor.ID).Error; err != nil {
				return wrapState(err)
			}
			var item TaskItem
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&item, "id=? AND task_id=?", itemID, id).Error; err != nil {
				return wrapState(err)
			}
			if item.Status != statusRunning {
				return nil
			}
			use, boundSession, boundLease = item.ProfileUseID, item.AgentSessionID, item.LeaseToken
			workID = item.WorkID
		}
		if use == nil || boundLease == nil || *boundLease != lease || boundSession == nil || *boundSession != session {
			return ErrInteractionLeaseStale
		}
		target, err := resolveTarget(tx, actor, workID)
		if errors.Is(err, ErrInteractionBusy) || errors.Is(err, ErrInteractionNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if !slices.Contains(platforms, target.Platform) {
			return nil
		}
		active, err := publish.HoldsInteractionProfile(tx, *use, target.BitMainUserID, target.BitProfileID, false)
		if err != nil {
			return err
		}
		if !active {
			return nil
		}
		allowed, err = publish.AuthorizeInteractionOpen(tx, *use, now)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	return allowed, err
}

func ReconcileUnopenedScenes(ctx context.Context, now time.Time) error {
	return reconcileUnopened(database.DB().WithContext(ctx), now)
}

func reconcileUnopened(db *gorm.DB, now time.Time) error {
	ids, err := publish.ExpiredUnopenedInteractionUses(db, now)
	if err != nil {
		return err
	}
	var errs error
	for _, id := range ids {
		err = db.Transaction(func(tx *gorm.DB) error {
			var item TaskItem
			err := tx.Where("profile_use_id=?", id).Take(&item).Error
			if err == nil {
				var task Task
				if err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&task, "id=?", item.TaskID).Error; err != nil {
					return err
				}
				return settleUnreceived(tx, claimReceipt{OwnerID: int64(task.OperatorID), Kind: claimTaskKind, SubjectID: &item.ID, LeaseToken: item.LeaseToken}, now)
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			var record syncRecord
			err = tx.Where("profile_use_id=?", id).Take(&record).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			return settleUnreceived(tx, claimReceipt{Kind: claimSyncKind, SubjectID: &record.WorkID, LeaseToken: record.LeaseToken}, now)
		}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil && !errors.Is(err, ErrInteractionConflict) {
			hlog.Warnf("module=interaction action=reconcile_unopened profile_use_id=%d error=%v", id, err)
			errs = errors.Join(errs, err)
		}
	}
	return errs
}
