package syncstate

import (
	"context"
	"errors"
	"sync"
	"time"
)

var (
	ErrDirectTimeout = errors.New("direct single-work sync timed out")
	ErrDirectNotFound = errors.New("direct sync token not found")
)

// DirectRequest 表示单作品详情/评论抽屉触发的同步直拉请求，不落异步任务表。
type DirectRequest struct {
	Token                string    `json:"lease_token"`
	Kind                 string    `json:"kind"`
	OperatorID           int64     `json:"-"`
	WorkID               uint64    `json:"work_id,string"`
	Platform             string    `json:"platform"`
	PlatformWorkID       string    `json:"platform_work_id"`
	PlatformSubmissionID string    `json:"platform_submission_id,omitempty"`
	PlatformAccountUID   string    `json:"platform_account_uid"`
	MediaAccountID       uint64    `json:"media_account_id,string"`
	BitProfileID         string    `json:"bit_profile_id"`
	BitMainUserID        string    `json:"bit_main_user_id"`
	WorkURL              string    `json:"work_url,omitempty"`
	CreatedAt            time.Time `json:"-"`
}

type DirectResult struct {
	Data any
	Err  error
}

type pendingDirect struct {
	req      DirectRequest
	claimed  bool
	resultCh chan DirectResult
}

// DirectBroker 在内存中桥接“前端单作品直拉请求 ↔ Local Agent 立即抓取”，超时自动清理。
type DirectBroker struct {
	mu      sync.Mutex
	pending map[string]*pendingDirect
}

var defaultBroker = &DirectBroker{pending: make(map[string]*pendingDirect)}

func DefaultDirectBroker() *DirectBroker {
	return defaultBroker
}

func (b *DirectBroker) EnqueueAndWait(ctx context.Context, req DirectRequest, waitTimeout time.Duration) (any, error) {
	token, err := newLeaseToken()
	if err != nil {
		return nil, err
	}
	req.Token = token
	req.CreatedAt = time.Now().UTC()
	entry := &pendingDirect{req: req, resultCh: make(chan DirectResult, 1)}
	b.mu.Lock()
	b.pending[token] = entry
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.pending, token)
		b.mu.Unlock()
	}()

	timer := time.NewTimer(waitTimeout)
	defer timer.Stop()
	select {
	case res := <-entry.resultCh:
		return res.Data, res.Err
	case <-timer.C:
		return nil, ErrDirectTimeout
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (b *DirectBroker) Poll(operatorID int64, kind string, platforms []string) *DirectRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	allowed := make(map[string]bool, len(platforms))
	for _, p := range platforms {
		allowed[p] = true
	}
	var best *pendingDirect
	for _, entry := range b.pending {
		if entry.claimed || entry.req.OperatorID != operatorID || entry.req.Kind != kind {
			continue
		}
		if len(allowed) > 0 && !allowed[entry.req.Platform] {
			continue
		}
		if best == nil || entry.req.CreatedAt.Before(best.req.CreatedAt) {
			best = entry
		}
	}
	if best == nil {
		return nil
	}
	best.claimed = true
	cp := best.req
	return &cp
}

func (b *DirectBroker) Complete(token string, data any, err error) bool {
	b.mu.Lock()
	entry, ok := b.pending[token]
	b.mu.Unlock()
	if !ok {
		return false
	}
	select {
	case entry.resultCh <- DirectResult{Data: data, Err: err}:
	default:
	}
	return true
}

func (b *DirectBroker) Has(token string) bool {
	b.mu.Lock()
	_, ok := b.pending[token]
	b.mu.Unlock()
	return ok
}
