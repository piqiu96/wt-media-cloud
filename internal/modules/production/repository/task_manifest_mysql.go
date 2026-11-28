package repository

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"gorm.io/gorm"
)

var ErrComposeManifestChanged = errors.New("execution manifest differs from the first preparation")

func (ComposeTaskStore) FreezeComposeManifest(taskID, nodeID int64, attempt int, raw json.RawMessage) error {
	return freezeComposeManifest(database.DB(), taskID, nodeID, attempt, raw)
}
func freezeComposeManifest(db *gorm.DB, taskID, nodeID int64, attempt int, raw json.RawMessage) error {
	if !json.Valid(raw) {
		return errors.New("invalid manifest JSON")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		// MySQL's JSON number representation can differ from Go's by a
		// rounding bit. Compare the candidate in the same representation
		// as the stored manifest while holding the current attempt's lock.
		var matches sql.NullBool
		row := tx.Raw(`SELECT execution_manifest_json = CAST(? AS JSON) FROM compose_tasks WHERE id = ? AND claimed_node_id = ? AND attempt_count = ? AND status = 'running' AND cancel_requested = 0 AND lease_expires_at > NOW(3) FOR UPDATE`, string(raw), taskID, nodeID, attempt).Row()
		if err := row.Scan(&matches); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrComposeCommitLost
			}
			return err
		}
		if matches.Valid {
			if !matches.Bool {
				return ErrComposeManifestChanged
			}
			return nil
		}
		update := tx.Exec(`UPDATE compose_tasks SET execution_manifest_json = ?, updated_at = NOW(3) WHERE id = ? AND claimed_node_id = ? AND attempt_count = ? AND status = 'running' AND cancel_requested = 0 AND lease_expires_at > NOW(3) AND execution_manifest_json IS NULL`, string(raw), taskID, nodeID, attempt)
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return ErrComposeCommitLost
		}
		return nil
	})
}
