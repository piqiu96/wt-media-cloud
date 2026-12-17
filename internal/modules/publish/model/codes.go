package model

// 10 类带前缀统一错误码 / 阻塞码字典。
const (
	CodeQueueCapacityFull      = "queue_capacity_full"
	CodeQueueAccountCooldown   = "queue_account_cooldown"
	CodeQueueAccountRiskPaused = "queue_account_risk_paused"
	CodeQueueNotBefore         = "queue_not_before"
	CodeQueueBatchWaitingGroup = "queue_batch_waiting_group"
	CodeQueueBatchPaused       = "queue_batch_paused"
	CodeQueueBatchStopped      = "queue_batch_stopped"
	CodeQueueAdmissionClosed   = "queue_admission_closed"

	CodeAgentOffline         = "agent_offline"
	CodeAgentUpgradeRequired = "agent_upgrade_required"
	CodeAgentTokenInvalid    = "agent_token_invalid"
	CodeAgentHeartbeatLost    = "agent_heartbeat_timeout"
	CodeAgentDownloadFailed   = "agent_download_failed"
	CodeAgentStoppedPreSubmit = "agent_stopped_pre_submit"

	CodeBrowserUnavailable     = "browser_service_unavailable"
	CodeBrowserProfileBusy     = "browser_profile_busy"
	CodeBrowserProfileMaint    = "browser_profile_maintenance"
	CodeBrowserOpenUnconfirmed = "browser_open_unconfirmed"
	CodeBrowserCloseUnconfirm  = "browser_close_unconfirmed"
	CodeBrowserClosedUnexpect  = "browser_closed_unexpectedly"
	CodeBrowserUploadTimeout   = "browser_upload_timeout"
	CodeBrowserDomBroken       = "browser_dom_broken"

	CodeNetworkProxyError = "network_proxy_error"
	CodeNetworkConnFailed = "network_connection_failed"
	CodeNetworkTimeout    = "network_timeout"

	CodeAccountNotLoggedIn = "account_not_logged_in"
	CodeAccountAuthExpired = "account_auth_expired"
	CodeAccountUIDMismatch = "account_uid_mismatch"
	CodeAccountBanned      = "account_banned"
	CodeAccountDisabled    = "account_disabled"

	CodePlatformCaptchaRequired = "platform_captcha_required"
	CodePlatformRateLimited     = "platform_rate_limited"
	CodePlatformRiskBlocked     = "platform_risk_blocked"
	CodePlatformDraftExists     = "platform_draft_exists"
	CodePlatformTagRejected     = "platform_tag_rejected"
	CodePlatformCoverRejected   = "platform_cover_rejected"
	CodePlatformScheduleInvalid = "platform_schedule_invalid"
	CodePlatformAPIError        = "platform_api_error"

	CodeContentOutputOccupied = "content_output_occupied"
	CodeContentInputChanged   = "content_input_changed"
	CodeContentInvalid        = "content_invalid"

	CodeSubmitManualPending   = "submit_manual_pending"
	CodeSubmitResultUncertain = "submit_result_uncertain"

	CodeCheckNotFound3x = "check_not_found_3x"
	CodeCheckBlocked    = "check_blocked"
	CodeCheckTimeout24h = "check_timeout_24h"

	CodeConflictRevision      = "conflict_revision"
	CodeConflictState         = "conflict_state"
	CodeConflictParentBlocked = "conflict_parent_blocked"
)

func IsManualSubmissionPendingCode(code string) bool {
	return code == CodeSubmitManualPending || code == "MANUAL_SUBMISSION_PENDING"
}

func IsInputChangedCode(code string) bool {
	return code == CodeContentInputChanged || code == "PUBLICATION_INPUT_CHANGED"
}

func BlockCodeMessage(code string) string {
	switch code {
	case CodeQueueCapacityFull:
		return "并发槽已满，等待空位"
	case CodeQueueAccountCooldown:
		return "账号发稿冷却中"
	case CodeQueueAccountRiskPaused:
		return "账号风控暂停中"
	case CodeQueueNotBefore:
		return "未到最早执行时间"
	case CodeQueueBatchWaitingGroup:
		return "等待安排执行组"
	case CodeQueueBatchPaused:
		return "批次已暂停"
	case CodeQueueBatchStopped:
		return "批次已停止派发"
	case CodeQueueAdmissionClosed:
		return "等待已有窗口收尾"
	case CodeBrowserProfileBusy:
		return "账号窗口被占用"
	case CodeBrowserProfileMaint:
		return "窗口正在同步维护"
	default:
		return ""
	}
}
