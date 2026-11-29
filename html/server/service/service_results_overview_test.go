package service

import (
	"testing"

	"github.com/srlmgr/backend/html/server/model"
	gs "github.com/srlmgr/backend/service"
	"github.com/srlmgr/backend/service/standings"
	"github.com/srlmgr/backend/service/summary"
)

//nolint:funlen // compact table transformation test
func TestApplyPrimaryStandings(t *testing.T) {
	overview := &gs.SummaryContainer{
		PrimarySummaries: []*summary.SummaryEntry{
			{
				ReferenceID: 1,
				CarClassID:  3,
				Points:      summary.PointSummary{TotalPoints: 30},
			},
			{
				ReferenceID: 2,
				CarClassID:  3,
				Points:      summary.PointSummary{TotalPoints: 20},
			},
		},
	}
	standingsData := &gs.StandingsContainer{
		Primary: []*gs.Standing{
			{
				ReferenceID: 2,
				CarClassID:  3,
				Data:        &standings.StandingData{TotalPoints: 15},
				SkipInfo: &standings.SkipInfo{
					Details: []standings.SkipInfoDetails{{EventID: 11, Points: 5}},
				},
			},
			{
				ReferenceID: 1,
				CarClassID:  3,
				Data:        &standings.StandingData{TotalPoints: 10},
			},
		},
	}

	skipped := applyPrimaryStandings(overview, standingsData)

	if got := overview.PrimarySummaries[0].ReferenceID; got != 2 {
		t.Fatalf("first reference ID = %d, want 2", got)
	}
	if got := overview.PrimarySummaries[0].Points.TotalPoints; got != 15 {
		t.Fatalf("first total = %d, want 15", got)
	}
	if got := overview.PrimarySummaries[1].Points.TotalPoints; got != 10 {
		t.Fatalf("second total = %d, want 10", got)
	}
	if !skipped[model.IDTuple{ReferenceID: 2, SubID: 11}] {
		t.Fatal("expected event 11 to be marked as skipped for reference 2")
	}
}
