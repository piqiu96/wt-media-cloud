package repository

import (
	"fmt"
	"strings"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/infra/logger"
)

type publishLogFields struct {
	Event        string
	TaskID       uint64
	AttemptID    uint64
	Platform     string
	UID          string
	ProfileID    uint64
	Stage        string
	Code         string
	LogID        string
	DurationMS   int64
	HTTPStatus   int
	PlatformCode string
	Site         string
}

// logPublishEvent 输出统一结构化 KV 系统日志（严禁打印 Cookie/Token/代理密码）。
func logPublishEvent(level string, f publishLogFields) {
	parts := []string{
		"ts=" + time.Now().UTC().Format(time.RFC3339Nano),
		"level=" + level,
		"src=cloud",
		"event=" + f.Event,
	}
	if f.TaskID > 0 {
		parts = append(parts, fmt.Sprintf("task_id=%d", f.TaskID))
	}
	if f.AttemptID > 0 {
		parts = append(parts, fmt.Sprintf("attempt_id=%d", f.AttemptID))
	}
	if f.Platform != "" {
		parts = append(parts, "platform="+f.Platform)
	}
	if f.UID != "" {
		parts = append(parts, "uid="+f.UID)
	}
	if f.ProfileID > 0 {
		parts = append(parts, fmt.Sprintf("profile_id=%d", f.ProfileID))
	}
	if f.Stage != "" {
		parts = append(parts, "stage="+f.Stage)
	}
	if f.Code != "" {
		parts = append(parts, "code="+f.Code)
	}
	if f.LogID != "" {
		parts = append(parts, "logid="+f.LogID)
	} else if f.TaskID > 0 {
		parts = append(parts, fmt.Sprintf("logid=pub-%d-%d", f.TaskID, f.AttemptID))
	}
	if f.DurationMS > 0 {
		parts = append(parts, fmt.Sprintf("duration_ms=%d", f.DurationMS))
	}
	if f.HTTPStatus > 0 {
		parts = append(parts, fmt.Sprintf("http=%d", f.HTTPStatus))
	}
	if f.PlatformCode != "" {
		parts = append(parts, "platform_code="+f.PlatformCode)
	}
	if f.Site != "" {
		parts = append(parts, "site="+f.Site)
	}
	msg := strings.Join(parts, " ")
	switch level {
	case "warn":
		logger.Job().Warn(msg)
	case "error":
		logger.Job().Error(msg)
	default:
		logger.Job().Info(msg)
	}
}
