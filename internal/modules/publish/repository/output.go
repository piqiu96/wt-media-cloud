package repository

import "github.com/wt-media/wt-media-cloud/internal/modules/publish/model"

// Use the same generated ownership column as the formal create constraint.
// Terminal tasks retain ownership; abandoned tasks release it. Actor/list scope
// does not affect whether an output is already held by another task.
func (s Store) OccupiedOutputIDs(platform string, ids []int64) ([]int64, error) {
	occupied := []int64{}
	if len(ids) == 0 {
		return occupied, nil
	}
	err := s.DB.Model(&model.Task{}).Where("platform=? AND occupied_output_id IN ?", platform, ids).Distinct().Pluck("occupied_output_id", &occupied).Error
	return occupied, err
}

// OutputOccupancies reads both levels in one statement so an upgrade cannot
// appear momentarily available or expose details from an occupying task.
func (s Store) OutputOccupancies(platform string, ids []int64) ([]model.OutputOccupancy, error) {
	occupied := []model.OutputOccupancy{}
	if len(ids) == 0 {
		return occupied, nil
	}
	err := s.DB.Table("composite_outputs o").
		Select("o.id AS output_id, t.id IS NOT NULL AS hard, b.id AS batch_id, b.name AS batch_name, b.operator_id").
		Joins("LEFT JOIN publication_task t ON t.platform=? AND t.occupied_output_id=o.id", platform).
		Joins("LEFT JOIN publication_batch_reservation r ON r.platform=? AND r.composite_output_id=o.id", platform).
		Joins("LEFT JOIN publication_batch b ON b.id=r.batch_id").
		Where("o.id IN ? AND (t.id IS NOT NULL OR b.id IS NOT NULL)", ids).Scan(&occupied).Error
	return occupied, err
}
