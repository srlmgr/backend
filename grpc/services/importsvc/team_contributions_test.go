package importsvc

import (
	"testing"

	"github.com/aarondl/opt/null"

	"github.com/srlmgr/backend/db/models"
	mytypes "github.com/srlmgr/backend/db/mytypes"
)

func TestComputeTeamContributionSettersUsesLegacyAndTopN(t *testing.T) {
	t.Parallel()

	season := &models.Season{
		ID:             1,
		HasTeams:       true,
		TeamPointsTopN: null.From(int32(2)),
		IsTeamBased:    false,
		IsMulticlass:   false,
	}
	teamDrivers := []*models.TeamDriver{
		{TeamID: 10, DriverID: 1},
		{TeamID: 10, DriverID: 2},
		{TeamID: 20, DriverID: 3},
	}
	bookings := []*models.BookingEntry{
		driverBooking(1, 20, "legacy_points"),
		driverBooking(1, 5, "legacy_bonus_points"),
		driverBooking(1, -3, "legacy_penalty_points"),
		driverBooking(2, 25, "legacy_points"),
		driverBooking(3, 10, "legacy_points"),
		{
			TargetType: mytypes.TargetType("team"),
			TeamID:     null.From(int32(10)),
			SourceType: mytypes.SourceType("team_contribution"),
			Points:     999,
		},
	}

	setters := computeTeamContributionSetters(
		100,
		season,
		bookings,
		teamDrivers,
		"test",
	)
	if len(setters) != 3 {
		t.Fatalf("created setters = %d, want 3", len(setters))
	}

	teamPoints := make(map[int32]int32)
	for _, setter := range setters {
		teamID := setter.TeamID.GetOrZero()
		teamPoints[teamID] += setter.Points.GetOrZero()
	}
	if teamPoints[10] != 47 {
		t.Fatalf("team 10 points = %d, want 47", teamPoints[10])
	}
	if teamPoints[20] != 10 {
		t.Fatalf("team 20 points = %d, want 10", teamPoints[20])
	}
}

func TestComputeTeamContributionSettersNormalizesPositiveLegacyPenalty(t *testing.T) {
	t.Parallel()

	season := &models.Season{
		ID:             1,
		HasTeams:       true,
		TeamPointsTopN: null.From(int32(1)),
		IsTeamBased:    false,
		IsMulticlass:   false,
	}
	setters := computeTeamContributionSetters(
		100,
		season,
		[]*models.BookingEntry{
			driverBooking(1, 10, "legacy_points"),
			driverBooking(1, 3, "legacy_penalty_points"),
		},
		[]*models.TeamDriver{{TeamID: 10, DriverID: 1}},
		"test",
	)

	if len(setters) != 1 {
		t.Fatalf("created setters = %d, want 1", len(setters))
	}
	if got := setters[0].Points.GetOrZero(); got != 7 {
		t.Fatalf("contribution points = %d, want 7", got)
	}
}

func driverBooking(
	driverID int32,
	points int32,
	sourceType string,
) *models.BookingEntry {
	return &models.BookingEntry{
		EventID:    100,
		TargetType: mytypes.TargetType("driver"),
		DriverID:   null.From(driverID),
		SourceType: mytypes.SourceType(sourceType),
		Points:     points,
	}
}
