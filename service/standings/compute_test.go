//nolint:whitespace,funlen,lll // editor/linter issue, test logic is long
package standings

import (
	"encoding/json"
	"testing"

	"github.com/aarondl/opt/null"
	"github.com/stephenafamo/bob/types"
	"github.com/stretchr/testify/assert"

	"github.com/srlmgr/backend/db/models"
	mytypes "github.com/srlmgr/backend/db/mytypes"
)

type testParticipation struct {
	raceGridID     int32
	referenceID    int32
	finishPosition int32
}

func (p testParticipation) RaceGridID() int32     { return p.raceGridID }
func (p testParticipation) ReferenceID() int32    { return p.referenceID }
func (p testParticipation) FinishPosition() int32 { return p.finishPosition }

func TestComputeHandlesLegacyBookingTypes(t *testing.T) {
	compute := NewComputeStandings()

	actual := compute.Compute(&ComputeStandingsInput{
		Events: testEvents(10),
		Bookings: []*models.BookingEntry{
			bookingEntry(10, 100, 1, 20, "legacy_points"),
			bookingEntry(10, 100, 1, 5, "legacy_bonus_points"),
			bookingEntry(10, 100, 1, -3, "legacy_penalty_points"),
		},
		ReferenceID: func(booking *models.BookingEntry) int32 {
			return booking.DriverID.GetOrZero()
		},
	})

	if len(actual) != 1 {
		t.Fatalf("expected 1 standings entry, got %d", len(actual))
	}
	assertComputedStanding(t, actual[0], 1, &StandingData{
		Position:       1,
		TotalPoints:    22,
		BonusPoints:    5,
		PenaltyPoints:  3,
		NumPenaltyFree: 0,
	})
}

func TestComputeCarriesStandingsAcrossMissingEvents(t *testing.T) {
	compute := NewComputeStandings()

	actual := compute.Compute(&ComputeStandingsInput{
		Events: testEvents(10, 20, 30),
		Bookings: []*models.BookingEntry{
			bookingEntry(10, 100, 1, 10, "finish_pos"),
			bookingEntry(10, 100, 2, 8, "finish_pos"),
			bookingEntry(10, 100, 2, 1, "fastest_lap"),
			bookingEntry(20, 200, 2, 6, "finish_pos"),
			bookingEntry(30, 300, 1, 7, "finish_pos"),
		},
		Participations: []Participation{
			testParticipation{raceGridID: 100, referenceID: 1, finishPosition: 1},
			testParticipation{raceGridID: 100, referenceID: 2, finishPosition: 2},
			testParticipation{raceGridID: 200, referenceID: 2, finishPosition: 1},
			testParticipation{raceGridID: 300, referenceID: 1, finishPosition: 2},
		},
		ReferenceID: func(booking *models.BookingEntry) int32 {
			return booking.DriverID.GetOrZero()
		},
	})

	if len(actual) != 2 {
		t.Fatalf("expected 2 standings entries, got %d", len(actual))
	}
	assertComputedStanding(t, actual[0], 1, &StandingData{
		Position:       1,
		PrevPosition:   2,
		TotalPoints:    17,
		BonusPoints:    0,
		PenaltyPoints:  0,
		NumEvents:      2,
		NumRaces:       2,
		NumPenaltyFree: 0,
		NumWins:        1,
		NumPodiums:     2,
		NumTop5:        2,
		NumTop10:       2,
	})
	assertComputedStanding(t, actual[1], 2, &StandingData{
		Position:       2,
		PrevPosition:   1,
		TotalPoints:    15,
		BonusPoints:    1,
		PenaltyPoints:  0,
		NumEvents:      2,
		NumRaces:       2,
		NumPenaltyFree: 0,
		NumWins:        1,
		NumPodiums:     2,
		NumTop5:        2,
		NumTop10:       2,
	})
	assertSkippedEvents(t, actual[0].SkipInfo)
	assertSkippedEvents(t, actual[1].SkipInfo)
}

func TestComputeCountsMultiRaceParticipationPerRace(t *testing.T) {
	compute := NewComputeStandings()

	actual := compute.Compute(&ComputeStandingsInput{
		Events: testEvents(40),
		Bookings: []*models.BookingEntry{
			bookingEntry(40, 401, 1, 5, "finish_pos"),
			bookingEntry(40, 401, 2, 7, "finish_pos"),
			bookingEntry(40, 402, 2, 5, "top_n_finishers"),
			bookingEntry(40, 402, 2, -2, "steward_penalty"),
		},
		Participations: []Participation{
			testParticipation{raceGridID: 401, referenceID: 1, finishPosition: 1},
			testParticipation{raceGridID: 401, referenceID: 2, finishPosition: 2},
			testParticipation{raceGridID: 402, referenceID: 2, finishPosition: 3},
		},
		ReferenceID: func(booking *models.BookingEntry) int32 {
			return booking.DriverID.GetOrZero()
		},
	})

	if len(actual) != 2 {
		t.Fatalf("expected 2 standings entries, got %d", len(actual))
	}
	assertComputedStanding(t, actual[0], 2, &StandingData{
		Position:       1,
		PrevPosition:   0,
		TotalPoints:    10,
		BonusPoints:    5,
		PenaltyPoints:  2,
		NumEvents:      1,
		NumRaces:       2,
		NumPenaltyFree: 0,
		NumWins:        0,
		NumPodiums:     2,
		NumTop5:        2,
		NumTop10:       2,
	})
	assertComputedStanding(t, actual[1], 1, &StandingData{
		Position:       2,
		PrevPosition:   0,
		TotalPoints:    5,
		BonusPoints:    0,
		PenaltyPoints:  0,
		NumEvents:      1,
		NumRaces:       1,
		NumPenaltyFree: 0,
		NumWins:        1,
		NumPodiums:     1,
		NumTop5:        1,
		NumTop10:       1,
	})
	assertSkippedEvents(t, actual[0].SkipInfo)
	assertSkippedEvents(t, actual[1].SkipInfo)
}

func TestComputeSkipModeAlwaysAppliesPerReference(t *testing.T) {
	compute := NewComputeStandings()

	actual := compute.Compute(&ComputeStandingsInput{
		Events: testEvents(10, 20, 30),
		Bookings: []*models.BookingEntry{
			bookingEntry(10, 100, 1, 10, "finish_pos"),
			bookingEntry(10, 100, 2, 8, "finish_pos"),
			bookingEntry(20, 200, 1, 2, "finish_pos"),
			bookingEntry(20, 200, 2, 6, "finish_pos"),
			bookingEntry(30, 300, 1, 7, "finish_pos"),
		},
		Participations: []Participation{
			testParticipation{raceGridID: 100, referenceID: 1, finishPosition: 1},
			testParticipation{raceGridID: 100, referenceID: 2, finishPosition: 2},
			testParticipation{raceGridID: 200, referenceID: 1, finishPosition: 4},
			testParticipation{raceGridID: 200, referenceID: 2, finishPosition: 1},
			testParticipation{raceGridID: 300, referenceID: 1, finishPosition: 2},
		},
		NumSkip:  1,
		SkipMode: SkipModeAlways,
		ReferenceID: func(booking *models.BookingEntry) int32 {
			return booking.DriverID.GetOrZero()
		},
	})

	if len(actual) != 2 {
		t.Fatalf("expected 2 standings entries, got %d", len(actual))
	}
	assertComputedStanding(t, actual[0], 1, &StandingData{
		Position:       1,
		PrevPosition:   1,
		TotalPoints:    17,
		BonusPoints:    0,
		PenaltyPoints:  0,
		NumEvents:      3,
		NumRaces:       3,
		NumPenaltyFree: 0,
		NumWins:        1,
		NumPodiums:     2,
		NumTop5:        3,
		NumTop10:       3,
	})
	assertComputedStanding(t, actual[1], 2, &StandingData{
		Position:       2,
		PrevPosition:   2,
		TotalPoints:    14,
		BonusPoints:    0,
		PenaltyPoints:  0,
		NumEvents:      2,
		NumRaces:       2,
		NumPenaltyFree: 0,
		NumWins:        1,
		NumPodiums:     2,
		NumTop5:        2,
		NumTop10:       2,
	})
	assertSkipInfo(t, actual[0].SkipInfo, 2,
		SkipInfoDetails{EventID: 20, EventNo: 2, Points: 2})
	assertSkipInfo(t, actual[1].SkipInfo, 0,
		SkipInfoDetails{EventID: 30, EventNo: 3, Points: 0})
}

func TestComputeSkipModeWhenApplicableRequiresThreshold(t *testing.T) {
	compute := NewComputeStandings()

	actual := compute.Compute(&ComputeStandingsInput{
		Events: testEvents(10, 20, 30),
		Bookings: []*models.BookingEntry{
			bookingEntry(10, 100, 1, 10, "finish_pos"),
			bookingEntry(20, 200, 1, 2, "finish_pos"),
			bookingEntry(30, 300, 1, 7, "finish_pos"),
		},
		Participations: []Participation{
			testParticipation{raceGridID: 100, referenceID: 1, finishPosition: 1},
			testParticipation{raceGridID: 200, referenceID: 1, finishPosition: 4},
			testParticipation{raceGridID: 300, referenceID: 1, finishPosition: 2},
		},
		NumTotalEvents: 5,
		NumSkip:        1,
		SkipMode:       SkipModeWhenApplicable,
		ReferenceID: func(booking *models.BookingEntry) int32 {
			return booking.DriverID.GetOrZero()
		},
	})

	if len(actual) != 1 {
		t.Fatalf("expected 1 standings entry, got %d", len(actual))
	}
	assertComputedStanding(t, actual[0], 1, &StandingData{
		Position:       1,
		PrevPosition:   1,
		TotalPoints:    19,
		BonusPoints:    0,
		PenaltyPoints:  0,
		NumEvents:      3,
		NumRaces:       3,
		NumPenaltyFree: 0,
		NumWins:        1,
		NumPodiums:     2,
		NumTop5:        3,
		NumTop10:       3,
	})
	assertSkippedEvents(t, actual[0].SkipInfo)
}

func TestComputeSkipEventsPreserveInputOrderAndEarliestTie(t *testing.T) {
	actual := NewComputeStandings().Compute(&ComputeStandingsInput{
		Events: []models.Event{
			{ID: 40, SequenceNo: 4},
			{ID: 30, SequenceNo: 3},
			{ID: 20, SequenceNo: 2},
			{ID: 10, SequenceNo: 1},
		},
		Bookings: []*models.BookingEntry{
			bookingEntry(40, 400, 1, 7, "finish_pos"),
			bookingEntry(30, 300, 1, 2, "finish_pos"),
			bookingEntry(20, 200, 1, 2, "finish_pos"),
			bookingEntry(10, 100, 1, 1, "finish_pos"),
		},
		ReferenceID: func(booking *models.BookingEntry) int32 {
			return booking.DriverID.GetOrZero()
		},
		NumSkip:  2,
		SkipMode: SkipModeAlways,
	})

	if len(actual) != 1 {
		t.Fatalf("expected 1 standings entry, got %d", len(actual))
	}

	assert.Equal(t, int32(9), actual[0].StandingData.TotalPoints)
	assertSkipInfo(t, actual[0].SkipInfo, 3,
		SkipInfoDetails{EventID: 30, EventNo: 3, Points: 2},
		SkipInfoDetails{EventID: 10, EventNo: 1, Points: 1})
}

func TestComputeSkipEventsRemainEmptyWhenSkippingIsDisabled(t *testing.T) {
	tests := []struct {
		name     string
		numSkip  int
		skipMode SkipModeType
	}{
		{
			name:     "skip mode never",
			numSkip:  1,
			skipMode: SkipModeNever,
		},
		{
			name:     "no configured skips",
			numSkip:  0,
			skipMode: SkipModeAlways,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := NewComputeStandings().Compute(&ComputeStandingsInput{
				Events: testEvents(10, 20),
				Bookings: []*models.BookingEntry{
					bookingEntry(10, 100, 1, 7, "finish_pos"),
					bookingEntry(20, 200, 1, 5, "finish_pos"),
				},
				ReferenceID: func(booking *models.BookingEntry) int32 {
					return booking.DriverID.GetOrZero()
				},
				NumSkip:  tt.numSkip,
				SkipMode: tt.skipMode,
			})

			if len(actual) != 1 {
				t.Fatalf("expected 1 standings entry, got %d", len(actual))
			}
			assert.Nil(t, actual[0].SkipInfo)
		})
	}
}

func TestComputeBreaksTiesByFinishPositionsThenPenaltyThenBonus(t *testing.T) {
	compute := NewComputeStandings()

	actual := compute.Compute(&ComputeStandingsInput{
		Events: testEvents(10, 20),
		Bookings: []*models.BookingEntry{
			bookingEntry(10, 100, 1, 10, "finish_pos"),
			bookingEntry(10, 100, 2, 10, "finish_pos"),
			bookingEntry(20, 200, 1, 5, "finish_pos"),
			bookingEntry(20, 200, 2, 5, "finish_pos"),
		},
		Participations: []Participation{
			testParticipation{raceGridID: 100, referenceID: 1, finishPosition: 1},
			testParticipation{raceGridID: 100, referenceID: 2, finishPosition: 2},
			testParticipation{raceGridID: 200, referenceID: 1, finishPosition: 4},
			testParticipation{raceGridID: 200, referenceID: 2, finishPosition: 3},
		},
		ReferenceID: func(booking *models.BookingEntry) int32 {
			return booking.DriverID.GetOrZero()
		},
	})

	if len(actual) != 2 {
		t.Fatalf("expected 2 standings entries, got %d", len(actual))
	}
	assertComputedStanding(t, actual[0], 1, &StandingData{
		Position:       1,
		PrevPosition:   1,
		TotalPoints:    15,
		BonusPoints:    0,
		PenaltyPoints:  0,
		NumEvents:      2,
		NumRaces:       2,
		NumPenaltyFree: 0,
		NumWins:        1,
		NumPodiums:     1,
		NumTop5:        2,
		NumTop10:       2,
	})
	assertComputedStanding(t, actual[1], 2, &StandingData{
		Position:       2,
		PrevPosition:   2,
		TotalPoints:    15,
		BonusPoints:    0,
		PenaltyPoints:  0,
		NumEvents:      2,
		NumRaces:       2,
		NumPenaltyFree: 0,
		NumWins:        0,
		NumPodiums:     2,
		NumTop5:        2,
		NumTop10:       2,
	})

	actual = compute.Compute(&ComputeStandingsInput{
		Events: testEvents(30),
		Bookings: []*models.BookingEntry{
			bookingEntry(30, 300, 1, 10, "finish_pos"),
			bookingEntry(30, 300, 1, -2, "steward_penalty"),
			bookingEntry(30, 300, 2, 10, "finish_pos"),
		},
		Participations: []Participation{
			testParticipation{raceGridID: 300, referenceID: 1, finishPosition: 2},
			testParticipation{raceGridID: 300, referenceID: 2, finishPosition: 2},
		},
		ReferenceID: func(booking *models.BookingEntry) int32 {
			return booking.DriverID.GetOrZero()
		},
	})

	assertComputedStanding(t, actual[0], 2, &StandingData{
		Position:       1,
		PrevPosition:   0,
		TotalPoints:    10,
		BonusPoints:    0,
		PenaltyPoints:  0,
		NumEvents:      1,
		NumRaces:       1,
		NumPenaltyFree: 0,
		NumWins:        0,
		NumPodiums:     1,
		NumTop5:        1,
		NumTop10:       1,
	})
	assertComputedStanding(t, actual[1], 1, &StandingData{
		Position:       2,
		PrevPosition:   0,
		TotalPoints:    8,
		BonusPoints:    0,
		PenaltyPoints:  2,
		NumEvents:      1,
		NumRaces:       1,
		NumPenaltyFree: 0,
		NumWins:        0,
		NumPodiums:     1,
		NumTop5:        1,
		NumTop10:       1,
	})

	actual = compute.Compute(&ComputeStandingsInput{
		Events: testEvents(40),
		Bookings: []*models.BookingEntry{
			bookingEntry(40, 400, 1, 10, "finish_pos"),
			bookingEntry(40, 400, 1, 2, "fastest_lap"),
			bookingEntry(40, 400, 2, 10, "finish_pos"),
		},
		Participations: []Participation{
			testParticipation{raceGridID: 400, referenceID: 1, finishPosition: 2},
			testParticipation{raceGridID: 400, referenceID: 2, finishPosition: 2},
		},
		ReferenceID: func(booking *models.BookingEntry) int32 {
			return booking.DriverID.GetOrZero()
		},
	})

	assertComputedStanding(t, actual[0], 1, &StandingData{
		Position:       1,
		PrevPosition:   0,
		TotalPoints:    12,
		BonusPoints:    2,
		PenaltyPoints:  0,
		NumEvents:      1,
		NumRaces:       1,
		NumPenaltyFree: 0,
		NumWins:        0,
		NumPodiums:     1,
		NumTop5:        1,
		NumTop10:       1,
	})
	assertComputedStanding(t, actual[1], 2, &StandingData{
		Position:       2,
		PrevPosition:   0,
		TotalPoints:    10,
		BonusPoints:    0,
		PenaltyPoints:  0,
		NumEvents:      1,
		NumRaces:       1,
		NumPenaltyFree: 0,
		NumWins:        0,
		NumPodiums:     1,
		NumTop5:        1,
		NumTop10:       1,
	})
}

func TestComputeWithSkipEvents(t *testing.T) {
	compute := NewComputeStandings()

	// we check the following
	// in effect: driver 1 has 0 points if penalties are included for skip results
	// we don't want this. Accumulated penalties should be applied at the end
	actual := compute.Compute(&ComputeStandingsInput{
		Events: testEvents(10, 20, 30),
		Bookings: []*models.BookingEntry{
			bookingEntry(10, 100, 1, 7, "finish_pos"),
			bookingEntry(10, 100, 1, -7, "steward_penalty"),
			bookingEntry(10, 100, 2, 10, "finish_pos"),
			bookingEntry(20, 200, 1, 5, "finish_pos"),
			bookingEntry(20, 200, 2, 5, "finish_pos"),
			bookingEntry(30, 200, 1, 6, "finish_pos"),
		},
		// not needed here
		Participations: []Participation{
			// testParticipation{raceGridID: 100, referenceID: 1, finishPosition: 1},
			// testParticipation{raceGridID: 100, referenceID: 2, finishPosition: 2},
			// testParticipation{raceGridID: 200, referenceID: 1, finishPosition: 4},
			// testParticipation{raceGridID: 200, referenceID: 2, finishPosition: 3},
		},
		ReferenceID: func(booking *models.BookingEntry) int32 {
			return booking.DriverID.GetOrZero()
		},
		NumSkip:  1,
		SkipMode: SkipModeAlways,
	})

	if len(actual) != 2 {
		t.Fatalf("expected 2 standings entries, got %d", len(actual))
	}
	check := actual[0]
	assert.Equal(t, int32(2), check.ReferenceID, "unexpected reference ID")
	assert.Equal(t, int32(1), check.StandingData.Position, "unexpected position")
	assert.Equal(t, int32(15), check.StandingData.TotalPoints, "unexpected total points")
	assert.Equal(t, int32(0), check.StandingData.BonusPoints, "unexpected bonus points")
	assert.Equal(t, int32(0), check.StandingData.PenaltyPoints, "unexpected penalty points")
	assertSkipInfo(t, check.SkipInfo, 0,
		SkipInfoDetails{EventID: 30, EventNo: 3, Points: 0})

	check = actual[1]
	assert.Equal(t, int32(1), check.ReferenceID, "unexpected reference ID")
	assert.Equal(t, int32(2), check.StandingData.Position, "unexpected position")
	assert.Equal(t, int32(6), check.StandingData.TotalPoints, "unexpected total points")
	assert.Equal(t, int32(0), check.StandingData.BonusPoints, "unexpected bonus points")
	assert.Equal(t, int32(7), check.StandingData.PenaltyPoints, "unexpected penalty points")
	assertSkipInfo(t, check.SkipInfo, 5,
		SkipInfoDetails{EventID: 20, EventNo: 2, Points: 5})
}

type expectation struct {
	referenceID   int32
	position      int32
	totalPoints   int32
	bonusPoints   int32
	penaltyPoints int32
	skipEvents    []int32
}

func TestComputeStandings_Compute(t *testing.T) {
	type args struct {
		eventIDs []int32
		numSkip  int
		skipMode SkipModeType
	}
	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		input args
		want  expectation // expected results
	}{
		{
			name: "all",
			input: args{
				eventIDs: []int32{10, 20, 30},
				numSkip:  1,
				skipMode: SkipModeAlways,
			},
			want: expectation{
				referenceID:   1,
				position:      1,
				totalPoints:   5,
				bonusPoints:   0,
				penaltyPoints: 8,
				skipEvents:    []int32{20},
			},
		},

		{
			name: "event 10",
			input: args{
				eventIDs: []int32{10},
				numSkip:  1,
				skipMode: SkipModeAlways,
			},
			// note: totalPoints -7 looks strange, but here's why
			// due to SkipModeAlways we lose event 1, but penalties always apply and
			// can't be skipped.
			want: expectation{
				referenceID:   1,
				position:      1,
				totalPoints:   -7,
				bonusPoints:   0,
				penaltyPoints: 7,
				skipEvents:    []int32{10},
			},
		},

		{
			name: "event 20",
			input: args{
				eventIDs: []int32{10, 20},
				numSkip:  1,
				skipMode: SkipModeAlways,
			},
			want: expectation{
				referenceID:   1,
				position:      1,
				totalPoints:   -1,
				bonusPoints:   0,
				penaltyPoints: 8,
				skipEvents:    []int32{20},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewComputeStandings()
			computeInput := &ComputeStandingsInput{
				Events: testEvents(tt.input.eventIDs...),
				Bookings: []*models.BookingEntry{
					bookingEntry(10, 100, 1, 7, "finish_pos"),
					bookingEntry(10, 100, 1, -7, "steward_penalty"),
					bookingEntry(20, 200, 1, 5, "finish_pos"),
					bookingEntry(20, 200, 1, -1, "steward_penalty"),
					bookingEntry(30, 200, 1, 6, "finish_pos"),
				},
				// not needed here
				Participations: []Participation{},
				ReferenceID: func(booking *models.BookingEntry) int32 {
					return booking.DriverID.GetOrZero()
				},
				NumSkip:  tt.input.numSkip,
				SkipMode: tt.input.skipMode,
			}

			got := c.Compute(computeInput)

			assertComputeStanding(t, got[0], tt.want)
		})
	}
}

func assertComputeStanding(t *testing.T, standing *ComputedStanding, expected expectation) {
	t.Helper()
	check := standing
	assert.Equal(t, expected.referenceID, check.ReferenceID, "unexpected reference ID")
	assert.Equal(t, expected.position, check.StandingData.Position, "unexpected position")
	assert.Equal(t, expected.totalPoints, check.StandingData.TotalPoints, "unexpected total points")
	assert.Equal(t, expected.bonusPoints, check.StandingData.BonusPoints, "unexpected bonus points")
	assert.Equal(
		t,
		expected.penaltyPoints,
		check.StandingData.PenaltyPoints,
		"unexpected penalty points",
	)
	assertSkippedEvents(t, check.SkipInfo, expected.skipEvents...)
}

// this is used for debugging single test cases
// (for example,when param testsuites are too big)
func TestComputeWithSingleDriver(t *testing.T) {
	compute := NewComputeStandings()

	// we check the following
	// in effect: driver 1 has 0 points if penalties are included for skip results
	// we don't want this. Accumulated penalties should be applied at the end
	actual := compute.Compute(&ComputeStandingsInput{
		Events: testEvents(10, 20, 30),
		Bookings: []*models.BookingEntry{
			bookingEntry(10, 100, 1, 7, "finish_pos"),
			bookingEntry(10, 100, 1, -7, "steward_penalty"),
			bookingEntry(20, 200, 1, 5, "finish_pos"),
			bookingEntry(20, 200, 1, -1, "steward_penalty"),
			bookingEntry(30, 200, 1, 6, "finish_pos"),
		},
		// not needed here
		Participations: []Participation{},
		ReferenceID: func(booking *models.BookingEntry) int32 {
			return booking.DriverID.GetOrZero()
		},
		NumSkip:  1,
		SkipMode: SkipModeAlways,
	})

	if len(actual) != 1 {
		t.Fatalf("expected 1 standings entry, got %d", len(actual))
	}

	check := actual[0]
	assert.Equal(t, int32(1), check.ReferenceID, "unexpected reference ID")
	assert.Equal(t, int32(1), check.StandingData.Position, "unexpected position")
	assert.Equal(t, int32(5), check.StandingData.TotalPoints, "unexpected total points")
	assert.Equal(t, int32(0), check.StandingData.BonusPoints, "unexpected bonus points")
	assert.Equal(t, int32(8), check.StandingData.PenaltyPoints, "unexpected penalty points")
	assertSkippedEvents(t, check.SkipInfo, 20)
}

func TestComputeSkipAffectingPenalty(t *testing.T) {
	affecting := bookingEntry(10, 100, 1, -7, "incidents_exceeded")
	affecting.MetadataJSON = types.JSON[json.RawMessage]{
		Val: json.RawMessage(`{"Version":1,"Data":{"AffectsSkipCalc":true}}`),
	}
	actual := NewComputeStandings().Compute(&ComputeStandingsInput{
		Events: testEvents(10, 20, 30),
		Bookings: []*models.BookingEntry{
			bookingEntry(10, 100, 1, 7, "finish_pos"),
			affecting,
			bookingEntry(20, 200, 1, 5, "finish_pos"),
			bookingEntry(20, 200, 1, -1, "incidents_exceeded"),
			bookingEntry(30, 300, 1, 6, "finish_pos"),
		},
		ReferenceID: func(booking *models.BookingEntry) int32 {
			return booking.DriverID.GetOrZero()
		},
		NumSkip:  1,
		SkipMode: SkipModeAlways,
	})

	if len(actual) != 1 {
		t.Fatalf("expected 1 standings entry, got %d", len(actual))
	}
	check := actual[0]
	// event 10 has raw 0 and is skipped; the other penalty is applied at the end
	assertSkipInfo(t, check.SkipInfo, 0,
		SkipInfoDetails{EventID: 10, EventNo: 1, Points: 0})
	assert.Equal(t, int32(10), check.StandingData.TotalPoints, "unexpected total points")
	assert.Equal(t, int32(8), check.StandingData.PenaltyPoints, "unexpected penalty points")
}

func assertComputedStanding(
	t *testing.T,
	standing *ComputedStanding,
	referenceID int32,
	expected *StandingData,
) {
	t.Helper()

	if standing.ReferenceID != referenceID {
		t.Fatalf(
			"unexpected reference ID: got %d want %d",
			standing.ReferenceID,
			referenceID,
		)
	}

	assertStanding(t, standing.StandingData, expected)
}

func bookingEntry(
	eventID int32,
	raceGridID int32,
	driverID int32,
	points int32,
	sourceType string,
) *models.BookingEntry {
	return &models.BookingEntry{
		EventID:    eventID,
		RaceGridID: null.From(raceGridID),
		DriverID:   null.From(driverID),
		SourceType: mytypes.SourceType(sourceType),
		Points:     points,
	}
}

func testEvents(eventIDs ...int32) []models.Event {
	events := make([]models.Event, len(eventIDs))
	for index, eventID := range eventIDs {
		events[index] = models.Event{
			ID:         eventID,
			SequenceNo: int32(index + 1),
		}
	}
	return events
}

func assertStanding(
	t *testing.T,
	standing *StandingData,
	expected *StandingData,
) {
	t.Helper()

	if standing.Position != expected.Position {
		t.Fatalf(
			"unexpected position: got %d want %d",
			standing.Position,
			expected.Position,
		)
	}
	if standing.PrevPosition != expected.PrevPosition {
		t.Fatalf(
			"unexpected prev position: got %d want %d",
			standing.PrevPosition,
			expected.PrevPosition,
		)
	}
	if standing.TotalPoints != expected.TotalPoints {
		t.Fatalf(
			"unexpected total points: got %d want %d",
			standing.TotalPoints,
			expected.TotalPoints,
		)
	}
	if standing.BonusPoints != expected.BonusPoints {
		t.Fatalf(
			"unexpected bonus points: got %d want %d",
			standing.BonusPoints,
			expected.BonusPoints,
		)
	}
	if standing.PenaltyPoints != expected.PenaltyPoints {
		t.Fatalf(
			"unexpected penalty points: got %d want %d",
			standing.PenaltyPoints,
			expected.PenaltyPoints,
		)
	}
	if standing.NumEvents != expected.NumEvents {
		t.Fatalf(
			"unexpected num events: got %d want %d",
			standing.NumEvents,
			expected.NumEvents,
		)
	}
	if standing.NumRaces != expected.NumRaces {
		t.Fatalf(
			"unexpected num races: got %d want %d",
			standing.NumRaces,
			expected.NumRaces,
		)
	}
	if standing.NumPenaltyFree != expected.NumPenaltyFree {
		t.Fatalf(
			"unexpected num penalty free: got %d want %d",
			standing.NumPenaltyFree,
			expected.NumPenaltyFree,
		)
	}
	if standing.NumWins != expected.NumWins {
		t.Fatalf(
			"unexpected num wins: got %d want %d",
			standing.NumWins,
			expected.NumWins,
		)
	}
	if standing.NumPodiums != expected.NumPodiums {
		t.Fatalf(
			"unexpected num podiums: got %d want %d",
			standing.NumPodiums,
			expected.NumPodiums,
		)
	}
	if standing.NumTop5 != expected.NumTop5 {
		t.Fatalf(
			"unexpected num top5: got %d want %d",
			standing.NumTop5,
			expected.NumTop5,
		)
	}
	if standing.NumTop10 != expected.NumTop10 {
		t.Fatalf(
			"unexpected num top10: got %d want %d",
			standing.NumTop10,
			expected.NumTop10,
		)
	}
}

func assertSkippedEvents(
	t *testing.T,
	skipInfo *SkipInfo,
	expected ...int32,
) {
	t.Helper()

	if len(expected) == 0 {
		assert.Nil(t, skipInfo)
		return
	}
	if skipInfo == nil {
		t.Fatal("expected skip info")
	}

	actual := make([]int32, len(skipInfo.Details))
	for index, detail := range skipInfo.Details {
		actual[index] = detail.EventID
	}

	if len(actual) != len(expected) {
		t.Fatalf(
			"unexpected skipped event count: got %d want %d",
			len(actual),
			len(expected),
		)
	}

	for index := range expected {
		if actual[index] != expected[index] {
			t.Fatalf(
				"unexpected skipped event at %d: got %d want %d",
				index,
				actual[index],
				expected[index],
			)
		}
	}
}

func assertSkipInfo(
	t *testing.T,
	actual *SkipInfo,
	totalPoints int32,
	details ...SkipInfoDetails,
) {
	t.Helper()

	if actual == nil {
		t.Fatal("expected skip info")
	}
	assert.Equal(t, totalPoints, actual.TotalPoints)
	assert.Equal(t, details, actual.Details)
}
