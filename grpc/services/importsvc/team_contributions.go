package importsvc

import (
	"context"
	"errors"
	"fmt"
	"slices"

	importv1 "buf.build/gen/go/srlmgr/api/protocolbuffers/go/backend/import/v1"
	connect "connectrpc.com/connect/v2"
	"github.com/aarondl/opt/omit"
	"github.com/aarondl/opt/omitnull"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/srlmgr/backend/db/models"
	mytypes "github.com/srlmgr/backend/db/mytypes"
	"github.com/srlmgr/backend/grpc/services/importsvc/points"
)

// ComputeTeamContributions replaces generated team-contribution entries for
// event, season, or all-event scope without changing primary or manual entries.
//
//nolint:whitespace,funlen // editor/linter issue
func (s *service) ComputeTeamContributions(
	ctx context.Context,
	req *importv1.ComputeTeamContributionsRequest,
) (*importv1.ComputeTeamContributionsResponse, error) {
	l := s.logger.WithCtx(ctx)
	l.Debug("ComputeTeamContributions")

	if req == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "request is required")
	}

	eventIDs, err := s.resolveTeamContributionEventIDs(ctx, req)
	if err != nil {
		return nil, err
	}

	if req.HasEventId() {
		createdEntries, err := s.computeTeamContributions(ctx, eventIDs[0])
		if err != nil {
			l.Error("failed to compute team contributions")
			trace.SpanFromContext(ctx).
				SetStatus(codes.Error, "failed to compute team contributions")
			return nil, s.teamContributionsConnectError(err)
		}
		trace.SpanFromContext(ctx).SetStatus(codes.Ok, "team contributions computed")
		return &importv1.ComputeTeamContributionsResponse{
			CreatedEntries: createdEntries,
			Results: []*importv1.TeamContributionsResult{
				{
					EventId:        uint32(eventIDs[0]),
					CreatedEntries: createdEntries,
				},
			},
		}, nil
	}

	results := make([]*importv1.TeamContributionsResult, 0, len(eventIDs))
	for _, eventID := range eventIDs {
		createdEntries, err := s.computeTeamContributions(ctx, eventID)
		result := &importv1.TeamContributionsResult{
			EventId:        uint32(eventID),
			CreatedEntries: createdEntries,
		}
		if err != nil {
			result.Error = err.Error()
		}
		results = append(results, result)
	}

	trace.SpanFromContext(ctx).SetStatus(codes.Ok, "team contributions computed")
	return &importv1.ComputeTeamContributionsResponse{
		Results: results,
	}, nil
}

//nolint:whitespace // editor/linter issue
func (s *service) resolveTeamContributionEventIDs(
	ctx context.Context,
	req *importv1.ComputeTeamContributionsRequest,
) ([]int32, error) {
	switch req.WhichScope() {
	case importv1.ComputeTeamContributionsRequest_EventId_case:
		eventID := int32(req.GetEventId())
		if eventID == 0 {
			return nil, connect.NewError(
				connect.CodeInvalidArgument,
				"event_id must not be zero",
			)
		}
		return []int32{eventID}, nil

	case importv1.ComputeTeamContributionsRequest_SeasonId_case:
		return s.resolveSeasonTeamContributionEventIDs(ctx, int32(req.GetSeasonId()))

	case importv1.ComputeTeamContributionsRequest_AllEvents_case:
		if !req.GetAllEvents() {
			return nil, connect.NewError(
				connect.CodeInvalidArgument,
				"all_events must be true",
			)
		}
		return s.resolveAllTeamContributionEventIDs(ctx)

	case importv1.ComputeTeamContributionsRequest_Scope_not_set_case:
		return nil, connect.NewError(
			connect.CodeInvalidArgument,
			"scope event_id, season_id, or all_events is required",
		)
	}

	return nil, connect.NewError(
		connect.CodeInvalidArgument,
		"scope event_id, season_id, or all_events is required",
	)
}

//nolint:whitespace // editor/linter issue
func (s *service) resolveSeasonTeamContributionEventIDs(
	ctx context.Context,
	seasonID int32,
) ([]int32, error) {
	if seasonID == 0 {
		return nil, connect.NewError(
			connect.CodeInvalidArgument,
			"season_id must not be zero",
		)
	}
	if _, err := s.repo.Seasons().LoadByID(ctx, seasonID); err != nil {
		trace.SpanFromContext(ctx).SetStatus(codes.Error, "failed to load season")
		return nil, s.conversion.ToConnectError(err)
	}
	eventIDs, err := s.repo.BookingEntries().LoadLegacyEventIDs(ctx, &seasonID)
	if err != nil {
		trace.SpanFromContext(ctx).SetStatus(codes.Error, "failed to load legacy events")
		return nil, s.conversion.ToConnectError(err)
	}
	return eventIDs, nil
}

//nolint:whitespace // editor/linter issue
func (s *service) resolveAllTeamContributionEventIDs(
	ctx context.Context,
) ([]int32, error) {
	eventIDs, err := s.repo.BookingEntries().LoadLegacyEventIDs(ctx, nil)
	if err != nil {
		trace.SpanFromContext(ctx).SetStatus(codes.Error, "failed to load legacy events")
		return nil, s.conversion.ToConnectError(err)
	}
	return eventIDs, nil
}

func (s *service) teamContributionsConnectError(err error) error {
	connectErr := &connect.Error{}
	if errors.As(err, &connectErr) {
		return connectErr
	}
	return s.conversion.ToConnectError(err)
}

//nolint:whitespace // editor/linter issue
func (s *service) computeTeamContributions(
	ctx context.Context,
	eventID int32,
) (int32, error) {
	var createdEntries int32
	txErr := s.withTx(ctx, func(txCtx context.Context) error {
		setters, err := s.loadTeamContributionSetters(txCtx, eventID)
		if err != nil {
			return err
		}
		return s.replaceTeamContributions(txCtx, eventID, setters, &createdEntries)
	})
	if txErr != nil {
		return 0, txErr
	}
	return createdEntries, nil
}

//nolint:whitespace // editor/linter issue
func (s *service) loadTeamContributionSetters(
	ctx context.Context,
	eventID int32,
) ([]*models.BookingEntrySetter, error) {
	event, err := s.repo.Events().LoadByID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	season, err := s.repo.Seasons().LoadByID(ctx, event.SeasonID)
	if err != nil {
		return nil, err
	}
	if season.IsTeamBased {
		return nil, connect.NewError(
			connect.CodeFailedPrecondition,
			"team contributions are only supported for driver-based seasons",
		)
	}
	if !season.HasTeams {
		return nil, connect.NewError(
			connect.CodeFailedPrecondition,
			"season does not support team standings",
		)
	}
	bookings, err := s.repo.BookingEntries().LoadByEventID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	teamDrivers, err := s.repo.Queries().QueryTeamDrivers().FindBySeason(ctx, season.ID)
	if err != nil {
		return nil, err
	}
	return computeTeamContributionSetters(
		eventID,
		season,
		bookings,
		teamDrivers,
		s.execUser(ctx),
	), nil
}

//nolint:whitespace // editor/linter issue
func (s *service) replaceTeamContributions(
	ctx context.Context,
	eventID int32,
	setters []*models.BookingEntrySetter,
	createdEntries *int32,
) error {
	if _, err := s.repo.BookingEntries().
		DeleteTeamContributionsByEvent(ctx, eventID); err != nil {
		return err
	}
	if len(setters) == 0 {
		return nil
	}
	created, err := s.repo.BookingEntries().CreateMany(ctx, setters)
	if err != nil {
		return err
	}
	*createdEntries = int32(len(created))
	return nil
}

type teamContributionData struct {
	teamID   int32
	classID  int32
	driverID int32
	points   int32
}

//nolint:whitespace,gocyclo,funlen // complex tasks to do
func computeTeamContributionSetters(
	eventID int32,
	season *models.Season,
	bookings []*models.BookingEntry,
	teamDrivers []*models.TeamDriver,
	execUser string,
) []*models.BookingEntrySetter {
	if season == nil || season.IsTeamBased || !season.HasTeams {
		return nil
	}

	topN := season.TeamPointsTopN.GetOrZero()
	if topN <= 0 {
		return nil
	}

	teamIDByDriverID := make(map[int32]int32, len(teamDrivers))
	for _, teamDriver := range teamDrivers {
		if teamDriver != nil {
			teamIDByDriverID[teamDriver.DriverID] = teamDriver.TeamID
		}
	}

	type contributionKey struct {
		teamID   int32
		classID  int32
		driverID int32
	}
	contributions := make(map[contributionKey]int32)

	for _, booking := range bookings {
		if booking == nil ||
			booking.TargetType != mytypes.TargetType("driver") ||
			!booking.DriverID.IsValue() {

			continue
		}

		driverID := booking.DriverID.MustGet()
		teamID, ok := teamIDByDriverID[driverID]
		if !ok {
			continue
		}

		contributionPoints := booking.Points
		var policy points.PointPolicyType
		if err := policy.UnmarshalText([]byte(booking.SourceType)); err == nil {
			if policy.IsStewardPenalty() && contributionPoints > 0 {
				contributionPoints = -contributionPoints
			}
		}

		classID := int32(0)
		if season.IsMulticlass {
			classID = booking.CarClassID.GetOrZero()
		}
		key := contributionKey{
			teamID:   teamID,
			classID:  classID,
			driverID: driverID,
		}
		contributions[key] += contributionPoints
	}

	data := make([]teamContributionData, 0, len(contributions))
	for key, points := range contributions {
		data = append(data, teamContributionData{
			teamID:   key.teamID,
			classID:  key.classID,
			driverID: key.driverID,
			points:   points,
		})
	}

	slices.SortFunc(data, func(a, b teamContributionData) int {
		if a.teamID != b.teamID {
			return int(a.teamID - b.teamID)
		}
		if a.classID != b.classID {
			return int(a.classID - b.classID)
		}
		if a.points != b.points {
			return int(b.points - a.points)
		}
		return int(a.driverID - b.driverID)
	})

	setters := make([]*models.BookingEntrySetter, 0)
	type teamClassKey struct {
		teamID  int32
		classID int32
	}
	counts := make(map[teamClassKey]int32)
	for _, item := range data {
		key := teamClassKey{
			teamID:  item.teamID,
			classID: item.classID,
		}
		if counts[key] >= topN {
			continue
		}
		counts[key]++

		setter := &models.BookingEntrySetter{
			EventID:    omit.From(eventID),
			TeamID:     omitnull.From(item.teamID),
			SourceType: omit.From(mytypes.SourceType("team_contribution")),
			TargetType: omit.From(mytypes.TargetType("team")),
			Points:     omit.From(item.points),
			Description: omit.From(
				fmt.Sprintf("contribution of driverID %d", item.driverID),
			),
			IsManual:  omit.From(false),
			CreatedBy: omit.From(execUser),
			UpdatedBy: omit.From(execUser),
		}
		if season.IsMulticlass {
			setter.CarClassID = omitnull.From(item.classID)
		}
		setters = append(setters, setter)
	}

	return setters
}
