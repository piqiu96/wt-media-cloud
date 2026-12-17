package model

import (
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type VerificationEvidence struct {
	PlatformUID        string `json:"platform_uid"`
	Reason             string `json:"reason"`
	Basis              string `json:"basis"`
	SceneClosed        bool   `json:"scene_closed"`
	WorkMatched        bool   `json:"work_matched"`
	PubliclyAccessible bool   `json:"publicly_accessible"`
	NoPublishableWork  bool   `json:"no_publishable_work"`
}
type ResultResolution struct {
	PlatformCoverURL     string               `json:"platform_cover_url,omitempty"`
	PlatformSubmissionID string               `json:"platform_submission_id,omitempty"`
	TargetURL            string               `json:"target_url,omitempty"`
	PlatformWorkID       string               `json:"platform_work_id,omitempty"`
	WorkURL              string               `json:"work_url,omitempty"`
	PublishedAt          *time.Time           `json:"published_at,omitempty"`
	AttemptID            uint64               `json:"attempt_id,string"`
	ExpectedRevision     uint64               `json:"expected_revision,string"`
	Conclusion           Status               `json:"conclusion"`
	Evidence             VerificationEvidence `json:"evidence"`
}

func (r ResultResolution) Valid() bool {
	return r.ValidFor("baidu")
}

func (r ResultResolution) ValidFor(platform string) bool {
	return r.HasVerificationEvidence() && r.validFor(platform, false)
}

func (r ResultResolution) ValidManualFor(platform string) bool {
	// 简版人工补录：不再强卡 10 字依据与多条勾选，由仓储校验归属与状态边界。
	return (r.Conclusion != StatusUncertain || r.HasVerificationEvidence()) && r.validFor(platform, true)
}

func (r ResultResolution) HasVerificationEvidence() bool {
	e := r.Evidence
	if strings.TrimSpace(e.Reason) == "" || utf8.RuneCountInString(strings.TrimSpace(e.Basis)) < 10 {
		return false
	}
	switch r.Conclusion {
	case StatusFailed:
		return e.SceneClosed && e.NoPublishableWork
	case StatusReviewing:
		return e.SceneClosed && e.WorkMatched && !e.NoPublishableWork
	case StatusPublished:
		return e.SceneClosed && e.WorkMatched && e.PubliclyAccessible && !e.NoPublishableWork
	case StatusUncertain:
		return true
	}
	return false
}

func (r ResultResolution) validFor(platform string, manual bool) bool {
	if platform != "baidu" && platform != "bilibili" {
		return false
	}
	targetURL, workURL := ExactBaiduTargetURL, ExactBaiduWorkURL
	if platform == "bilibili" {
		targetURL, workURL = ExactBilibiliWorkURL, ExactBilibiliWorkURL
	}
	if r.PlatformCoverURL != "" && (r.Conclusion != StatusPublished || platform != "bilibili" || !bilibiliCoverURL(r.PlatformCoverURL)) {
		return false
	}
	e := r.Evidence
	if r.AttemptID == 0 || r.ExpectedRevision == 0 || strings.TrimSpace(e.PlatformUID) == "" || len(e.PlatformUID) > 255 || utf8.RuneCountInString(e.Reason) > 200 || utf8.RuneCountInString(e.Basis) > 2000 {
		return false
	}
	switch r.Conclusion {
	case StatusFailed, StatusUncertain:
		return r.PlatformSubmissionID == "" && r.TargetURL == "" && r.PlatformWorkID == "" && r.WorkURL == "" && r.PublishedAt == nil
	case StatusReviewing:
		return !e.NoPublishableWork && decimalIdentity(r.PlatformSubmissionID) && (r.TargetURL == "" || targetURL(r.PlatformSubmissionID, r.TargetURL)) && r.PlatformWorkID == "" && r.WorkURL == "" && r.PublishedAt == nil
	case StatusPublished:
		return !e.NoPublishableWork && (decimalIdentity(r.PlatformSubmissionID) || manual && r.PlatformSubmissionID == "") && (r.TargetURL == "" || targetURL(r.PlatformSubmissionID, r.TargetURL)) && workURL(r.PlatformWorkID, r.WorkURL) && (platform != "bilibili" || r.PlatformWorkID == r.PlatformSubmissionID) && r.PublishedAt != nil && !r.PublishedAt.IsZero() && !r.PublishedAt.After(time.Now())
	}
	return false
}

// Bilibili's verified public work detail supplies a static image on its CDN.
var bilibiliCoverPath = regexp.MustCompile(`^/bfs/archive/[A-Za-z0-9_.-]+$`)

func bilibiliCoverURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || !bilibiliCoverPath.MatchString(u.Path) {
		return false
	}
	switch u.Host {
	case "i0.hdslb.com", "i1.hdslb.com", "i2.hdslb.com":
		return !strings.Contains(u.Path, "..")
	}
	return false
}

func ExactBilibiliWorkURL(id, raw string) bool {
	if !decimalIdentity(id) {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && len(raw) <= 2048 && u.Scheme == "https" && u.Host == "www.bilibili.com" && u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && u.RawPath == "" && (u.Path == "/video/av"+id || u.Path == "/video/av"+id+"/")
}

type OriginalAttemptState struct {
	AttemptID             uint64  `json:"attempt_id,string"`
	ResultHash            *string `json:"result_hash"`
	SceneResolved         bool    `json:"scene_resolved"`
	ResolvedStatus        Status  `json:"resolved_status"`
	TaskLogCleanupAllowed bool    `json:"task_log_cleanup_allowed,omitempty"`
}

func decimalIdentity(id string) bool {
	if len(id) == 0 || len(id) > 255 || id[0] == '0' {
		return false
	}
	for _, c := range id {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// URL shape binds the supplied identity; it never proves public availability.
func ExactBaiduWorkURL(id, raw string) bool {
	if !decimalIdentity(id) {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.Host != "mbd.baidu.com" || u.User != nil || u.Fragment != "" || u.Path != "/newspage/data/videolanding" {
		return false
	}
	q, err := url.ParseQuery(u.RawQuery)
	return err == nil && len(q) == 1 && len(q["nid"]) == 1 && q.Get("nid") == "sv_"+id
}
func ExactBaiduTargetURL(id, raw string) bool {
	if !decimalIdentity(id) {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.Host != "baijiahao.baidu.com" || u.User != nil || u.Fragment != "" || u.Path != "/builder/preview/s" {
		return false
	}
	q, err := url.ParseQuery(u.RawQuery)
	return err == nil && len(q) == 1 && len(q["id"]) == 1 && q.Get("id") == id
}
