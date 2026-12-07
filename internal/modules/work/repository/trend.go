package repository

import (
	"fmt"
	"strings"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
)

func trendColumns() string {
	columns := []string{"point.collected_at"}
	for _, hours := range []int{1, 6, 24} {
		columns = append(columns, fmt.Sprintf(`GREATEST(0, CAST(point.view AS SIGNED) - CAST(COALESCE((
			SELECT baseline.view FROM work_metric_snapshot baseline
			WHERE baseline.work_id=point.work_id AND baseline.collected_at<=point.collected_at - INTERVAL %[1]d HOUR
			AND baseline.collected_at>=w.published_at
			ORDER BY baseline.collected_at DESC, baseline.id DESC LIMIT 1
		), 0) AS SIGNED)) AS delta_view_%[1]dh`, hours))
	}
	return strings.Join(columns, ", ")
}

func (s Store) Snapshots(a identity.PublicUser, id uint64) ([]model.TrendPoint, error) {
	if _, err := s.visibleWork(a, id, false); err != nil {
		return nil, err
	}
	points := []model.TrendPoint{}
	// 保留近期趋势，并让窗口基线仍可查到更早的快照。
	query := `SELECT ` + trendColumns() + ` FROM (
		SELECT id, work_id, collected_at, view FROM work_metric_snapshot WHERE work_id=?
		ORDER BY collected_at DESC, id DESC LIMIT 500
	) point JOIN work w ON w.id=point.work_id ORDER BY point.collected_at, point.id`
	err := s.DB.Raw(query, id).Scan(&points).Error
	return points, err
}
