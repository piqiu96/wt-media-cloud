package service

import (
	"context"
	"errors"
	"slices"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	outputmodel "github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	production "github.com/wt-media/wt-media-cloud/internal/modules/production/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

// OutputPage is the production service read boundary, without a repository dependency.
type OutputPage struct {
	Items          []outputmodel.CompositeOutput
	Total          int64
	Page, PageSize int
}
type OutputCandidate struct {
	outputmodel.CompositeOutput
	CompositeOutputID int64          `json:"composite_output_id,string"`
	Occupied          bool           `json:"occupied"`
	OccupancyStatus   string         `json:"occupancy_status"`
	ReservedBatch     *ReservedBatch `json:"reserved_batch,omitempty"`
}
type ReservedBatch struct {
	ID   uint64 `json:"id,string"`
	Name string `json:"name"`
}

type OutputCandidatePage struct {
	Items    []OutputCandidate `json:"items"`
	Total    int64             `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"page_size"`
}
type outputOccupancyReader interface {
	OutputOccupancies(string, []int64) ([]model.OutputOccupancy, error)
}
type platformUnavailableOutputReader interface {
	PlatformUnavailableOutputIDs(string, uint64) ([]int64, error)
}

func (s *Service) OutputCandidates(ctx context.Context, a identity.PublicUser, in production.ListComposeOutputsInput) (OutputCandidatePage, error) {
	empty := OutputCandidatePage{}
	if in.Platform == "" {
		return empty, ErrInvalid
	}
	if err := validateFilter(a, Filter{Page: in.Page, PageSize: in.PageSize, Search: in.Search, Platform: in.Platform, CategoryID: int64(in.CategoryID)}); err != nil {
		return empty, err
	}
	if s.OutputPage == nil {
		return empty, errors.New("output candidate provider unavailable")
	}
	// Production still enforces owner and team scope. Senior operators also
	// need a publication category constraint before production counts rows.
	if in.CategoryID > 0 && !a.CanAccess(a.ID, a.TeamID, in.CategoryID) {
		return empty, ErrNotFound
	}
	if a.Role == identity.RoleSeniorOperator {
		allowed := make([]identity.CategoryID, 0, len(a.CategoryIDs))
		for _, category := range a.CategoryIDs {
			if len(in.CategoryIDs) == 0 || slices.Contains(in.CategoryIDs, category) {
				allowed = append(allowed, category)
			}
		}
		if len(allowed) == 0 {
			return OutputCandidatePage{Items: []OutputCandidate{}, Page: in.Page, PageSize: in.PageSize}, nil
		}
		in.CategoryIDs = allowed
	}
	if in.OnlyAvailable && len(in.OutputIDs) == 0 {
		in.VideoStatus = "ready"
		in.ExcludeArchived = true
		if reader, ok := s.Repo.(platformUnavailableOutputReader); ok {
			unavailable, err := reader.PlatformUnavailableOutputIDs(in.Platform, in.ExcludeBatchID)
			if err != nil {
				return empty, err
			}
			in.ExcludeOutputIDs = unavailable
		}
	}
	page, err := s.OutputPage(ctx, a, in)
	if err != nil {
		return empty, err
	}
	result := OutputCandidatePage{Items: []OutputCandidate{}, Total: page.Total, Page: page.Page, PageSize: page.PageSize}
	if len(page.Items) == 0 {
		return result, nil
	}
	ids := make([]int64, 0, len(page.Items))
	for _, item := range page.Items {
		ids = append(ids, item.ID)
	}
	occupied, err := s.outputOccupancy(in.Platform, ids)
	if err != nil {
		return empty, err
	}
	used := make(map[int64]model.OutputOccupancy, len(occupied))
	for _, entry := range occupied {
		used[entry.OutputID] = entry
	}
	for _, item := range page.Items {
		row := OutputCandidate{CompositeOutput: item, CompositeOutputID: item.ID, OccupancyStatus: "none"}
		entry := used[item.ID]
		switch {
		case entry.Hard:
			row.OccupancyStatus = "hard_occupied"
		case entry.BatchID != 0:
			row.OccupancyStatus = "soft_reserved"
			if entry.OperatorID == int64(a.ID) {
				row.ReservedBatch = &ReservedBatch{ID: entry.BatchID, Name: entry.BatchName}
			}
		}
		row.Occupied = entry.Hard || entry.BatchID != 0
		result.Items = append(result.Items, row)
	}
	return result, nil
}

func (s *Service) outputOccupancy(platform string, ids []int64) ([]model.OutputOccupancy, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	reader, ok := s.Repo.(outputOccupancyReader)
	if !ok {
		return nil, errors.New("output occupancy reader unavailable")
	}
	return reader.OutputOccupancies(platform, ids)
}
