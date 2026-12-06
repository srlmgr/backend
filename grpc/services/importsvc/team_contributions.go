package importsvc

import (
	"context"
	"fmt"
	"slices"

	importv1 "buf.build/gen/go/srlmgr/api/protocolbuffers/go/backend/import/v1"
	connect "connectrpc.com/connect/v2"
	"github.com/aarondl/opt/omit"
	"github.com/aarondl/opt/omitnull"

	"github.com/srlmgr/backend/db/models"
	mytypes "github.com/srlmgr/backend/db/mytypes"
	"github.com/srlmgr/backend/grpc/services/importsvc/points"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// ComputeTeamContributions replaces generated team-contribution entries for
// an event without changing primary or manual booking entries.
func (s *service) ComputeTeamContributions(
	ctx context.Context,
	req *importv1.ComputeTeamContributionsRequest,
) (*importv1.ComputeTeamContributionsResponse, error) {
	l := s.logger.WithCtx(ctx)
	l.Debug("ComputeTeamContributions")

	if req == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "request is required")
	}

	eventID := int32(req.GetEventId())
	if eventID == 0 {
		return nil, connect.NewError(
			connect.CodeInvalidArgument,
			"event_id is required",
		)
	}

	event, err := s.repo.Events().LoadByID(ctx, eventID)
	if err != nil {
		trace.SpanFromContext(ctx).SetStatus(codes.Error, "failed to load event")
		return nil, s.conversion.ToConnectError(err)
	}

	season, err := s.repo.Seasons().LoadByID(ctx, event.SeasonID)
	if err != nil {
		trace.SpanFromContext(ctx).SetStatus(codes.Error, "failed to load season")
		return nil, s.conversion.ToConnectError(err)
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
		trace.SpanFromContext(ctx).SetStatus(codes.Error, "failed to load bookings")
		return nil, s.conversion.ToConnectError(err)
	}

	teamDrivers, err := s.repo.Queries().QueryTeamDrivers().FindBySeason(
		ctx,
		season.ID,
	)
	if err != nil {
		trace.SpanFromContext(ctx).SetStatus(codes.Error, "failed to load team drivers")
		return nil, s.conversion.ToConnectError(err)
	}

	setters := computeTeamContributionSetters(
		eventID,
		season,
		bookings,
		teamDrivers,
		s.execUser(ctx),
	)

	var createdEntries int32
	if txErr := s.withTx(ctx, func(txCtx context.Context) error {
		if _, err := s.repo.BookingEntries().
			DeleteTeamContributionsByEvent(txCtx, eventID); err != nil {
			return err
		}
		if len(setters) == 0 {
			return nil
		}
		created, err := s.repo.BookingEntries().CreateMany(txCtx, setters)
		if err != nil {
			return err
		}
		createdEntries = int32(len(created))
		return nil
	}); txErr != nil {
		l.Error("failed to compute team contributions")
		trace.SpanFromContext(ctx).
			SetStatus(codes.Error, "failed to compute team contributions")
		return nil, s.conversion.ToConnectError(txErr)
	}

	trace.SpanFromContext(ctx).SetStatus(codes.Ok, "team contributions computed")
	return &importv1.ComputeTeamContributionsResponse{
		CreatedEntries: createdEntries,
	}, nil
}

type teamContributionData struct {
	teamID   int32
	classID  int32
	driverID int32
	points   int32
}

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
