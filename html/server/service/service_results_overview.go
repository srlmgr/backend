package service

import (
	"context"

	"github.com/samber/lo"

	dbModels "github.com/srlmgr/backend/db/models"
	"github.com/srlmgr/backend/html/server/model"
	gs "github.com/srlmgr/backend/service"
	svcStandings "github.com/srlmgr/backend/service/standings"
	"github.com/srlmgr/backend/service/summary"
)

//nolint:whitespace,funlen //editor/linter issue
func (s *serviceImpl) GetResultsOverview(
	ctx context.Context,
	seasonID, classID int,
	skipMode svcStandings.SkipModeType,
) (
	*model.SeasonResultsOverviewContainer, error,
) {
	overview, err := s.svc.SummaryService().GetSeasonSummary(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	events, err := s.r.Events().LoadBySeasonID(ctx, int32(seasonID))
	if err != nil {
		return nil, err
	}
	seasonContainer, err := s.GetSeasonList(ctx, int(overview.Season.SeriesID))
	if err != nil {
		return nil, err
	}
	primarySkippedLookup := make(map[model.IDTuple]bool)
	if skipMode != svcStandings.SkipModeNever {
		standingsData, standingsErr := s.svc.StandingsService().GetSeasonStandings(
			ctx,
			seasonID,
			skipMode,
		)
		if standingsErr != nil {
			return nil, standingsErr
		}
		primarySkippedLookup = applyPrimaryStandings(overview, standingsData)
	}
	ret := &model.SeasonResultsOverviewContainer{
		ServiceData:          overview,
		SeasonsContainer:     seasonContainer,
		PrimarySkippedLookup: primarySkippedLookup,
		Events: lo.Map(events, func(e *dbModels.Event, _ int) *model.Event {
			return &model.Event{
				ID:   int(e.ID),
				Name: e.Name,
				Date: e.EventDate,
			}
		}),
	}

	if overview.Season.IsMulticlass {
		carClasses, ccErr := s.r.Cars().CarClasses().LoadBySeasonID(
			ctx, overview.Season.ID,
		)
		if ccErr != nil {
			return nil, ccErr
		}
		ret.CarClasses = lo.Map(carClasses,
			func(cc *dbModels.CarClass, _ int) *model.CarClass {
				return &model.CarClass{
					ID:   int(cc.ID),
					Name: cc.Name,
				}
			})
		filterByClassID := func(se *summary.SummaryEntry, _ int) bool {
			return se.CarClassID == classID
		}

		for i := range overview.Events {
			overview.Events[i].Summary.Primary = lo.Filter(
				overview.Events[i].Summary.Primary,
				filterByClassID,
			)
			overview.Events[i].Summary.Secondary = lo.Filter(
				overview.Events[i].Summary.Secondary,
				filterByClassID,
			)
		}
		overview.PrimarySummaries = lo.Filter(overview.PrimarySummaries, filterByClassID)
		overview.SecondarySummaries = lo.Filter(overview.SecondarySummaries, filterByClassID)

	}

	entryResolver, err := newSeasonEntryComposer(s.r, ctx, int32(seasonID))
	if err != nil {
		return nil, err
	}
	teamLookup := entryResolver.CreateTeamLookup(ctx)

	if overview.Season.IsTeamBased {
		ret.PrimaryLookup = teamLookup
		driverLookup := entryResolver.CreateDriverLookupByTeams(ctx)
		ret.SecondaryLookup = driverLookup
	} else {
		ids := collectPrimaryIDs(overview)
		driverLookup := entryResolver.CreateDriverLookupByIDs(ctx, ids)
		ret.PrimaryLookup = driverLookup
		ret.SecondaryLookup = teamLookup
	}

	ret.PrimaryMatrixLookup = createPrimaryMatrixLookup(overview)
	ret.SecondaryMatrixLookup = createSecondaryMatrixLookup(overview)
	return ret, nil
}

//nolint:whitespace // editor/linter issue
func applyPrimaryStandings(
	overview *gs.SummaryContainer,
	standingsData *gs.StandingsContainer,
) map[model.IDTuple]bool {
	summariesByID := make(map[int]*summary.SummaryEntry, len(overview.PrimarySummaries))
	for _, entry := range overview.PrimarySummaries {
		summariesByID[entry.ReferenceID] = entry
	}

	primarySummaries := make(
		[]*summary.SummaryEntry,
		0,
		len(standingsData.Primary),
	)
	skippedLookup := make(map[model.IDTuple]bool)
	for _, standing := range standingsData.Primary {
		entry := summariesByID[standing.ReferenceID]
		if entry == nil {
			entry = &summary.SummaryEntry{
				ReferenceID: standing.ReferenceID,
				CarClassID:  standing.CarClassID,
			}
		} else {
			entryCopy := *entry
			entry = &entryCopy
		}
		entry.Points.TotalPoints = int(standing.Data.TotalPoints)
		primarySummaries = append(primarySummaries, entry)

		if standing.SkipInfo == nil {
			continue
		}
		for _, detail := range standing.SkipInfo.Details {
			skippedLookup[model.IDTuple{
				ReferenceID: standing.ReferenceID,
				SubID:       int(detail.EventID),
			}] = true
		}
	}
	overview.PrimarySummaries = primarySummaries
	return skippedLookup
}

//nolint:whitespace //editor/linter issue
func createPrimaryMatrixLookup(
	o *gs.SummaryContainer,
) map[model.IDTuple]int {
	lookup := make(map[model.IDTuple]int)
	for _, s := range o.Events {
		for _, e := range s.Summary.Primary {
			lookup[model.IDTuple{
				ReferenceID: e.ReferenceID, SubID: s.EventID,
			}] = e.Points.TotalPoints
		}
	}
	return lookup
}

//nolint:whitespace //editor/linter issue
func createSecondaryMatrixLookup(
	o *gs.SummaryContainer,
) map[model.IDTuple]int {
	lookup := make(map[model.IDTuple]int)
	for _, s := range o.Events {
		for _, e := range s.Summary.Secondary {
			lookup[model.IDTuple{
				ReferenceID: e.ReferenceID, SubID: s.EventID,
			}] = e.Points.TotalPoints
		}
	}
	return lookup
}

func collectPrimaryIDs(o *gs.SummaryContainer) []int32 {
	work := make(map[int32]struct{})
	for _, s := range o.Events {
		for _, e := range s.Summary.Primary {
			work[int32(e.ReferenceID)] = struct{}{}
		}
	}

	ret := make([]int32, 0, len(work))
	for id := range work {
		ret = append(ret, id)
	}
	return ret
}
