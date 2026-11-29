package standings

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"text/tabwriter"

	"github.com/srlmgr/backend/db/models"
	"github.com/srlmgr/backend/grpc/services/importsvc/points"
)

type (
	Participation interface {
		RaceGridID() int32
		ReferenceID() int32
		FinishPosition() int32
	}
	resultEntryParticipation struct {
		raceGridID     int32
		referenceID    int32
		finishPosition int32
	}
	referenceStandingWork struct {
		referenceID          int32
		standingData         *StandingData
		rawPointsByEventID   map[int32]int32
		finishPositionCounts map[int32]int32
		skipInfo             *SkipInfo
	}
	referenceEventData struct {
		rawPoints     int32
		bonusPoints   int32
		penaltyPoints int32
		// sum of (positive) penalty points already subtracted from rawPoints
		skipCalcPenaltyPoints int32
		participations        []Participation
	}
	ComputedStanding struct {
		ReferenceID  int32
		StandingData *StandingData
		SkipInfo     *SkipInfo
	}
	// SkipModeType defines how to handle skipped events when computing standings
	SkipModeType          int
	ComputeStandingsInput struct {
		Events         []models.Event
		Bookings       []*models.BookingEntry
		Participations []Participation
		NumTotalEvents int
		NumSkip        int
		SkipMode       SkipModeType
		ReferenceID    func(booking *models.BookingEntry) int32
	}
	ComputeStandings struct{}
)

const (
	SkipModeAlways SkipModeType = iota
	SkipModeNever
	SkipModeWhenApplicable
)

func ParseSkipMode(value string) (SkipModeType, error) {
	switch value {
	case "always":
		return SkipModeAlways, nil
	case "never":
		return SkipModeNever, nil
	case "when_applicable":
		return SkipModeWhenApplicable, nil
	default:
		return 0, fmt.Errorf("invalid skip mode: %s", value)
	}
}

func NewComputeStandings() *ComputeStandings {
	return &ComputeStandings{}
}

func (p resultEntryParticipation) RaceGridID() int32     { return p.raceGridID }
func (p resultEntryParticipation) ReferenceID() int32    { return p.referenceID }
func (p resultEntryParticipation) FinishPosition() int32 { return p.finishPosition }

//nolint:whitespace // editor/linter issue
func ParticipationsFromResultEntries(
	resultEntries []*models.ResultEntry,
	referenceID func(entry *models.ResultEntry) int32,
) []Participation {
	if referenceID == nil {
		return nil
	}

	participations := make([]Participation, 0, len(resultEntries))
	for _, entry := range resultEntries {
		if entry == nil {
			continue
		}
		if models.IsResultEntryExcluded(entry) {
			continue
		}
		if referenceID(entry) <= 0 {
			continue
		}

		participations = append(participations, resultEntryParticipation{
			raceGridID:     entry.RaceGridID,
			referenceID:    referenceID(entry),
			finishPosition: entry.FinishPosition,
		})
	}

	return participations
}

//nolint:whitespace,gocyclo,funlen // editor/linter issue, lot of logic
func (c *ComputeStandings) Compute(input *ComputeStandingsInput) (
	ret []*ComputedStanding,
) {
	if input == nil || len(input.Events) == 0 || input.ReferenceID == nil {
		return nil
	}

	bookingsByEventID := make(map[int32][]*models.BookingEntry)
	for _, booking := range input.Bookings {
		if booking == nil {
			continue
		}
		bookingsByEventID[booking.EventID] = append(
			bookingsByEventID[booking.EventID],
			booking,
		)
	}

	workByReferenceID := make(map[int32]*referenceStandingWork)
	processedEventIDs := make([]int32, 0, len(input.Events))
	eventNosByID := make(map[int32]int32, len(input.Events))
	for eventIndex := range input.Events {
		event := &input.Events[eventIndex]
		eventID := event.ID
		eventNosByID[eventID] = event.SequenceNo
		processedEventIDs = append(processedEventIDs, eventID)
		eventBookings := bookingsByEventID[eventID]
		raceGridIDs := make(map[int32]struct{})
		eventDataByReferenceID := make(map[int32]*referenceEventData)

		for _, booking := range eventBookings {
			if booking == nil {
				continue
			}

			if booking.RaceGridID.IsValue() {
				raceGridIDs[booking.RaceGridID.MustGet()] = struct{}{}
			}

			referenceID := input.ReferenceID(booking)
			eventData := getOrCreateReferenceEventData(eventDataByReferenceID, referenceID)
			policy, isPolicy := bookingPolicyType(booking)
			switch {
			case isPolicy && policy.IsPenalty():
				// booking points are negative, for standings we want positives
				penalty := -booking.Points
				eventData.penaltyPoints += penalty
				if bookingAffectsSkipCalc(booking) {
					eventData.skipCalcPenaltyPoints += penalty
					eventData.rawPoints -= penalty
				}
			case isPolicy && policy.IsBonus():
				eventData.bonusPoints += booking.Points
				eventData.rawPoints += booking.Points
			default:
				eventData.rawPoints += booking.Points
			}
		}

		for _, participation := range input.Participations {
			if participation == nil {
				continue
			}
			if _, ok := raceGridIDs[participation.RaceGridID()]; !ok {
				continue
			}
			referenceID := participation.ReferenceID()
			eventData := getOrCreateReferenceEventData(eventDataByReferenceID, referenceID)
			eventData.participations = append(eventData.participations, participation)
		}

		referenceIDs := make(map[int32]struct{})
		maps.Copy(referenceIDs, keysToSet(workByReferenceID))
		maps.Copy(referenceIDs, keysToSet(eventDataByReferenceID))

		for referenceID := range referenceIDs {
			work := getOrCreateReferenceStandingWork(workByReferenceID, referenceID)
			work.standingData.PrevPosition = work.standingData.Position

			eventData := getOrCreateReferenceEventData(eventDataByReferenceID, referenceID)
			work.rawPointsByEventID[eventID] = eventData.rawPoints

			work.standingData.TotalPoints, work.skipInfo = calculateTotalPoints(
				processedEventIDs,
				eventNosByID,
				work.rawPointsByEventID,
				input,
			)
			penaltiesTillHere := computeTotalPenalties(
				processedEventIDs,
				bookingsByEventID,
				referenceID,
				input.ReferenceID,
			)

			work.standingData.BonusPoints += eventData.bonusPoints
			work.standingData.PenaltyPoints += eventData.penaltyPoints
			work.standingData.TotalPoints -= penaltiesTillHere

			if len(eventData.participations) > 0 {
				work.standingData.NumEvents++
			}
			for _, participation := range eventData.participations {
				work.standingData.NumRaces++
				if participation.FinishPosition() > 0 {
					work.finishPositionCounts[participation.FinishPosition()]++
				}
				if participation.FinishPosition() == 1 {
					work.standingData.NumWins++
				}
				if participation.FinishPosition() <= 3 {
					work.standingData.NumPodiums++
				}
				if participation.FinishPosition() <= 5 {
					work.standingData.NumTop5++
				}
				if participation.FinishPosition() <= 10 {
					work.standingData.NumTop10++
				}
			}
		}

		applyPositions(workByReferenceID)
		wantDebug := false
		if wantDebug {
			debug(eventID, workByReferenceID, eventDataByReferenceID)
		}
	}

	return computedStandingsSlice(workByReferenceID)
}

func bookingPolicyType(booking *models.BookingEntry) (points.PointPolicyType, bool) {
	var policy points.PointPolicyType
	if err := policy.UnmarshalText([]byte(booking.SourceType)); err != nil {
		return 0, false
	}
	return policy, true
}

// bookingAffectsSkipCalc reads the flag stored in the booking metadata
// (see points.MetaType). Bookings without the flag don't affect the skip calc.
func bookingAffectsSkipCalc(booking *models.BookingEntry) bool {
	var meta struct {
		Data struct {
			AffectsSkipCalc bool
		}
	}
	if err := json.Unmarshal(booking.MetadataJSON.Val, &meta); err != nil {
		return false
	}
	return meta.Data.AffectsSkipCalc
}

//nolint:whitespace // editor/linter issue
func debug(
	eventID int32,
	workByReferenceID map[int32]*referenceStandingWork,
	eventDataByReferenceID map[int32]*referenceEventData,
) {
	fmt.Printf("EventID: %d\n", eventID)
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(
		tw,
		"Pos\tReferenceId\tPoints\tRawPoints\tBonusPoints\tPenaltyPoints\tParticipations",
	)

	orderedReferenceIDs := slices.Collect(maps.Keys(workByReferenceID))
	slices.SortFunc(orderedReferenceIDs, func(a, b int32) int {
		return cmp.Compare(
			workByReferenceID[a].standingData.Position,
			workByReferenceID[b].standingData.Position,
		)
	})

	for _, referenceID := range orderedReferenceIDs {
		work := workByReferenceID[referenceID]
		eventData := eventDataByReferenceID[referenceID]
		fmt.Fprintf(
			tw,
			"%d\t%d\t%d\t%d\t%d\t%d\t%v\n",
			work.standingData.Position,
			work.referenceID,
			work.standingData.TotalPoints,
			eventData.rawPoints,
			eventData.bonusPoints,
			eventData.penaltyPoints,
			eventData.participations,
		)
	}
	tw.Flush()
}

//nolint:whitespace // editor/linter issue
func computeTotalPenalties(
	processedEventIDs []int32,
	bookingsByEventID map[int32][]*models.BookingEntry,
	referenceID int32,
	referenceIDFunc func(*models.BookingEntry) int32,
) int32 {
	totalPenalties := int32(0)
	for _, eventID := range processedEventIDs {
		eventBookings := bookingsByEventID[eventID]
		for _, booking := range eventBookings {
			if booking == nil {
				continue
			}
			if referenceID != referenceIDFunc(booking) {
				continue
			}
			// penalties affecting the skip calculation are already part of rawPoints
			policy, ok := bookingPolicyType(booking)
			if ok && policy.IsPenalty() && !bookingAffectsSkipCalc(booking) {
				totalPenalties += -booking.Points
			}
		}
	}

	return totalPenalties
}

//nolint:whitespace // editor/linter issue
func getOrCreateReferenceStandingWork(
	workByReferenceID map[int32]*referenceStandingWork,
	referenceID int32,
) *referenceStandingWork {
	if work, ok := workByReferenceID[referenceID]; ok {
		return work
	}

	work := &referenceStandingWork{
		referenceID:          referenceID,
		standingData:         &StandingData{},
		rawPointsByEventID:   make(map[int32]int32),
		finishPositionCounts: make(map[int32]int32),
	}
	workByReferenceID[referenceID] = work

	return work
}

//nolint:whitespace // editor/linter issue
func getOrCreateReferenceEventData(
	eventDataByReferenceID map[int32]*referenceEventData,
	referenceID int32,
) *referenceEventData {
	if eventData, ok := eventDataByReferenceID[referenceID]; ok {
		return eventData
	}

	eventData := &referenceEventData{}
	eventDataByReferenceID[referenceID] = eventData

	return eventData
}

//nolint:whitespace,funlen // editor/linter issue
func calculateTotalPoints(
	processedEventIDs []int32,
	eventNosByID map[int32]int32,
	rawPointsByEventID map[int32]int32,
	input *ComputeStandingsInput,
) (rawTotal int32, skipInfo *SkipInfo) {
	rawTotal = 0
	for _, eventID := range processedEventIDs {
		rawTotal += rawPointsByEventID[eventID]
	}

	if !shouldApplySkipMode(input) || input.NumSkip <= 0 {
		return rawTotal, nil
	}

	type eventPoints struct {
		eventID int32
		points  int32
		index   int
	}

	events := make([]eventPoints, 0, len(processedEventIDs))
	for index, eventID := range processedEventIDs {
		events = append(events, eventPoints{
			eventID: eventID,
			points:  rawPointsByEventID[eventID],
			index:   index,
		})
	}

	sorted := slices.Clone(events)
	slices.SortFunc(sorted, func(a, b eventPoints) int {
		if diff := cmp.Compare(a.points, b.points); diff != 0 {
			return diff
		}

		return cmp.Compare(a.index, b.index)
	})

	numSkipped := min(input.NumSkip, len(sorted))
	skippedByEventID := make(map[int32]struct{}, numSkipped)
	skipInfo = &SkipInfo{
		Details: make([]SkipInfoDetails, 0, numSkipped),
	}
	for _, item := range sorted[:numSkipped] {
		skippedByEventID[item.eventID] = struct{}{}
		rawTotal -= item.points
		skipInfo.TotalPoints += item.points
	}

	for _, item := range events {
		if _, ok := skippedByEventID[item.eventID]; ok {
			skipInfo.Details = append(skipInfo.Details, SkipInfoDetails{
				EventID: item.eventID,
				EventNo: eventNosByID[item.eventID],
				Points:  item.points,
			})
		}
	}

	return rawTotal, skipInfo
}

func shouldApplySkipMode(input *ComputeStandingsInput) bool {
	if input == nil {
		return false
	}

	//nolint:exhaustive // skip mode is intentionally not exhaustive
	switch input.SkipMode {
	case SkipModeAlways:
		return true
	case SkipModeWhenApplicable:
		return len(input.Events) >= (input.NumTotalEvents - input.NumSkip)
	default:
		return false
	}
}

func applyPositions(workByReferenceID map[int32]*referenceStandingWork) {
	orderedReferenceIDs := slices.Collect(maps.Keys(workByReferenceID))
	slices.SortFunc(orderedReferenceIDs, func(a, b int32) int {
		left := workByReferenceID[a].standingData
		right := workByReferenceID[b].standingData

		if diff := cmp.Compare(right.TotalPoints, left.TotalPoints); diff != 0 {
			return diff
		}
		if diff := compareFinishPositions(
			workByReferenceID[a].finishPositionCounts,
			workByReferenceID[b].finishPositionCounts,
		); diff != 0 {
			return diff
		}
		if diff := cmp.Compare(left.PenaltyPoints, right.PenaltyPoints); diff != 0 {
			return diff
		}
		if diff := cmp.Compare(right.BonusPoints, left.BonusPoints); diff != 0 {
			return diff
		}

		return cmp.Compare(a, b)
	})

	for index, referenceID := range orderedReferenceIDs {
		workByReferenceID[referenceID].standingData.Position = int32(index + 1)
	}
}

func compareFinishPositions(left, right map[int32]int32) int {
	positions := make(map[int32]struct{})
	for position := range left {
		positions[position] = struct{}{}
	}
	for position := range right {
		positions[position] = struct{}{}
	}

	orderedPositions := slices.Collect(maps.Keys(positions))
	slices.Sort(orderedPositions)
	for _, position := range orderedPositions {
		if diff := cmp.Compare(right[position], left[position]); diff != 0 {
			return diff
		}
	}

	return 0
}

//nolint:whitespace // editor/linter issue
func computedStandingsSlice(
	workByReferenceID map[int32]*referenceStandingWork,
) []*ComputedStanding {
	orderedReferenceIDs := slices.Collect(maps.Keys(workByReferenceID))
	slices.SortFunc(orderedReferenceIDs, func(a, b int32) int {
		left := workByReferenceID[a].standingData
		right := workByReferenceID[b].standingData

		if diff := cmp.Compare(left.Position, right.Position); diff != 0 {
			return diff
		}

		return cmp.Compare(a, b)
	})

	result := make([]*ComputedStanding, 0, len(orderedReferenceIDs))
	for _, referenceID := range orderedReferenceIDs {
		work := workByReferenceID[referenceID]
		result = append(result, &ComputedStanding{
			ReferenceID:  work.referenceID,
			StandingData: work.standingData,
			SkipInfo:     work.skipInfo,
		})
	}

	return result
}

func keysToSet[V any](items map[int32]V) map[int32]struct{} {
	set := make(map[int32]struct{}, len(items))
	for key := range items {
		set[key] = struct{}{}
	}

	return set
}
