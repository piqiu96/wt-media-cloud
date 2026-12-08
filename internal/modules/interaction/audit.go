package interaction

import (
	"strconv"
	"time"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"gorm.io/gorm"
)

func auditInteraction(tx *gorm.DB, actor identity.UserID, action string, taskID, itemID uint64, status string, now time.Time) error {
	key, err := newLease()
	if err != nil {
		return err
	}
	summary := map[string]string{"status": status}
	if itemID != 0 {
		summary["item_id"] = strconv.FormatUint(itemID, 10)
	}
	return identity.AppendAuditIn(tx, identity.AuditEvent{ID: key, ActorUserID: actor, Action: "interaction." + action,
		TargetType: "interaction_task", TargetID: strconv.FormatUint(taskID, 10), Summary: summary, CreatedAt: now})
}
