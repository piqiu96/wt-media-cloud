package repository

import (
	"time"

	sharedidentity "github.com/wt-media/wt-media-cloud/internal/shared/identity"
)

// ProxyFilter is the persistence projection of proxy query criteria.
type ProxyFilter struct {
	TeamID      *sharedidentity.TeamID
	TeamSearch  string
	Platform    string
	Supplier    string
	UsageType   string
	Enabled     *bool
	Region      string
	Search      string
	HealthyOnly bool
	UnexpiredAt *time.Time
	Limit       int
	Offset      int
}
