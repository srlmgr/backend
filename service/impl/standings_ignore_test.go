package impl

import (
	"testing"

	"github.com/aarondl/opt/null"
	"github.com/stretchr/testify/assert"

	"github.com/srlmgr/backend/db/models"
	"github.com/srlmgr/backend/grpc/services/importsvc/processor"
	"github.com/srlmgr/backend/service"
	"github.com/srlmgr/backend/service/standings"
)

func TestRecomputeFinishPosByClassAndGridIgnoresExcludedEntries(t *testing.T) {
	t.Parallel()

	normalFirst := &models.ResultEntry{
		CarClassID:     null.From(int32(10)),
		RaceGridID:     20,
		FinishPosition: 1,
	}
	ignored := &models.ResultEntry{
		CarClassID:     null.From(int32(10)),
		RaceGridID:     20,
		FinishPosition: 2,
		State:          models.ResultEntryStateIgnore,
	}
	normalSecond := &models.ResultEntry{
		CarClassID:     null.From(int32(10)),
		RaceGridID:     20,
		FinishPosition: 3,
	}
	disqualified := &models.ResultEntry{
		CarClassID:     null.From(int32(10)),
		RaceGridID:     20,
		FinishPosition: 4,
		State:          models.ResultEntryStateDQ,
	}

	results := (&standingProc{
		resultEntries: []*models.ResultEntry{
			normalFirst,
			ignored,
			normalSecond,
			disqualified,
		},
	}).recomputeFinishPosByClassAndGrid()

	classResults := results[10]
	if len(classResults) != 2 {
		t.Fatalf("unexpected result count: got %d want 2", len(classResults))
	}
	if normalFirst.FinishPosition != 1 || normalSecond.FinishPosition != 2 {
		t.Fatalf(
			"unexpected recomputed positions: got %d and %d",
			normalFirst.FinishPosition,
			normalSecond.FinishPosition,
		)
	}
}

func TestConvertToStandingsPropagatesSkipMetadata(t *testing.T) {
	data := &standings.StandingData{Position: 1, TotalPoints: 12}
	skipInfo := &standings.SkipInfo{
		TotalPoints: 6,
		Details: []standings.SkipInfoDetails{
			{EventID: 10, EventNo: 1, Points: 4},
			{EventID: 30, EventNo: 3, Points: 2},
		},
	}
	computed := []*standings.ComputedStanding{
		{
			ReferenceID:  42,
			StandingData: data,
			SkipInfo:     skipInfo,
		},
	}
	proc := &standingProc{
		epi: &processor.EventProcInfo{
			Event: &models.Event{ID: 50},
		},
	}

	actual := proc.convertToStandings(
		service.StandingsTypeDriver,
		7,
		computed,
	)

	assert.Len(t, actual, 1)
	standing := actual[0]
	assert.Same(t, data, standing.Data)
	assert.Same(t, skipInfo, standing.SkipInfo)
}
