package interaction

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"time"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	accounts "github.com/wt-media/wt-media-cloud/internal/modules/mediaaccount/service"
	profiles "github.com/wt-media/wt-media-cloud/internal/modules/profilebinding/service"
	publish "github.com/wt-media/wt-media-cloud/internal/modules/publish/service"
	workmodel "github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	work "github.com/wt-media/wt-media-cloud/internal/modules/work/service"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
	"gorm.io/gorm"
)

type platformTarget struct {
	WorkID               uint64 `json:"work_id,string"`
	Platform             string `json:"platform"`
	PlatformWorkID       string `json:"platform_work_id"`
	PlatformSubmissionID string `json:"platform_submission_id"`
	PlatformAccountUID   string `json:"platform_account_uid"`
	MediaAccountID       uint64 `json:"media_account_id,string"`
	BitMainUserID        string `json:"bit_main_user_id"`
	BitProfileID         string `json:"bit_profile_id"`
	WorkURL              string `json:"work_url"`
	work                 workmodel.Work
}

func resolveTarget(tx *gorm.DB, actor identity.PublicUser, workID uint64) (platformTarget, error) {
	var target platformTarget
	w, err := work.ReadInteractionWork(tx, actor, workID, false)
	if err != nil {
		return target, wrapState(err)
	}
	if !ownerWork(actor, w) || w.WorkStatus == workmodel.StatusUnavailable || !platform.IsPublishable(w.Platform) {
		return target, ErrInteractionNotFound
	}
	if !validPlatformID(w.PlatformWorkID) || !validPlatformID(w.PlatformAccountUID) || w.Platform == platform.Baidu && !validPlatformID(w.PlatformSubmissionID) {
		return target, ErrInteractionBusy
	}
	account, err := accounts.GetOwnedAccountRecord(actor, strconv.FormatUint(w.MediaAccountID, 10), tx)
	if errors.Is(err, accounts.ErrForbidden) || errors.Is(err, accounts.ErrNotFound) {
		return target, ErrInteractionNotFound
	}
	if err != nil {
		return target, err
	}
	if account.TeamID == nil || *account.TeamID != *actor.TeamID || !account.Enabled || string(account.Platform) != w.Platform ||
		account.PlatformAccountID != w.PlatformAccountUID || account.BrowserProfileID == "" || !slices.Contains(account.CategoryIDs, identity.CategoryID(w.CategoryID)) {
		return target, ErrInteractionBusy
	}
	profile, found, err := profiles.GetProfileInScope(account.BrowserProfileID, tx)
	if err != nil {
		return target, err
	}
	if !found || profile.UserID != actor.ID || !profile.Enabled || profile.LocalState != profiles.ProfileActive ||
		profile.ReservedProxyID != "" || profile.CookieOperationID != "" || profile.BitProfileID == "" || profile.BitMainUserID == "" {
		return target, ErrInteractionBusy
	}
	return platformTarget{WorkID: w.ID, Platform: w.Platform, PlatformWorkID: w.PlatformWorkID, PlatformSubmissionID: w.PlatformSubmissionID, PlatformAccountUID: w.PlatformAccountUID,
		MediaAccountID: w.MediaAccountID, BitMainUserID: profile.BitMainUserID, BitProfileID: profile.BitProfileID, WorkURL: w.WorkURL, work: w}, nil
}

func takeProfile(tx *gorm.DB, target platformTarget, kind string, now time.Time) (uint64, error) {
	id, err := publish.ReserveInteractionProfile(tx, target.work.OperatorID, target.work.PublicationID, target.BitMainUserID, target.BitProfileID, kind, now)
	if errors.Is(err, publish.ErrInteractionProfileBusy) {
		return 0, ErrInteractionBusy
	}
	return id, err
}

func newLease() (string, error) {
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(secret[:]), nil
}

func validLease(value string) bool {
	key, err := hex.DecodeString(value)
	return err == nil && len(key) == 32
}
