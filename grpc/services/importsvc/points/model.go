package points

import (
	"fmt"
)

type (
	PointType      float64
	SeasonSettings struct {
		Pointsystem PointSystemSettings
		Standings   StandingsSettings
	}
	StandingsSettings struct {
		SkipResults int32
		PerClass    bool
	}
	PointSystemSettings struct {
		Eligibility EligibilitySettings
		Policies    []RankedPolicySettings
		Races       []RaceSettings
	}
	EligibilitySettings struct {
		RaceDistPct float64
		Guests      bool
	}

	RankedPolicySettings struct {
		Name   string
		Points map[PointPolicyType][]PointType
	}
	PointPenaltySettings struct {
		Name      string
		Arguments map[PointPolicyType]any
	}
	// StewardPenaltySettings represents a penalty imposed by the steward.
	// AffectsSkipCalc: if true, skip_calc_points will be reduced by this penalty
	StewardPenaltySettings struct {
		AffectsSkipCalc bool // if true, skip_calc_points will be reduced by this penalty
	}
	// Race penalty if incidents exceed a certain threshold
	// AffectsSkipCalc: if true, skip_calc_points will be reduced by this penalty
	ThresholdPenaltySettings struct {
		Threshold       int32
		PenaltyPct      float64
		AffectsSkipCalc bool
	}
	// Race penalty if offtracks exceed a certain threshold
	// AffectsSkipCalc: if true, skip_calc_points will be reduced by this penalty
	OfftracksExceededSettings struct {
		Threshold            int32
		PerExceedancePenalty PointType
		GlobalPenalty        PointType
		AffectsSkipCalc      bool
		ApplyHeuristic       bool
	}
	RaceSettings struct {
		Name            string
		Policies        []PointPolicyType
		AwardSettings   []RankedPolicySettings
		PenaltySettings []PointPenaltySettings
	}

	PointPolicyType  int
	PointPolicyClass int
	PointPolicy      interface {
		Type() PointPolicyType
	}
	Input interface {
		FinishPosition() int32
		QualiPosition() int32
		SimulationState() string
		ClassID() int32
		DriverID() int32
		TeamID() int32
		TeamDriverIDs() []int32
		IsGuest() bool
		Ignored() bool
		Incidents() int32
		Offtracks() int32
		LapsCompleted() int32
		FastestLap() int32
		ReferenceID() int32
	}
	InputOpt func(*defaultInputImpl) *defaultInputImpl

	Output interface {
		ReferenceID() int32
		ClassID() int32
		Points() PointType
		Msg() string
		Origin() PointPolicyType
		Meta() MetaType
	}
	MetaType struct {
		Version int
		Data    any
	}
	// Metadata for position based points
	PositionMeta struct {
		Pos int // e.g. finishing position, qualifying position, etc. depending on the policy
	}

	IncidentExceededMeta struct {
		Incidents  int // e.g. number of incidents, penalties, etc. depending on the policy
		Limit      int
		PenaltyPct float64
		// AffectsSkipCalc is read back by the standings computation
		AffectsSkipCalc bool
	}
	OfftrackExceededMeta struct {
		Offtracks            int
		Limit                int
		PerExceedancePenalty PointType
		GlobalPenalty        PointType
		AffectsSkipCalc      bool
	}
	defaultInputImpl struct {
		finishPosition  int32
		qualiPosition   int32
		simulationState string
		classID         int32
		driverID        int32
		teamID          int32
		isGuest         bool
		ignored         bool
		incidents       int32
		offtracks       int32
		lapsCompleted   int32
		fastestLap      int32
		referenceID     int32
		teamDriverIDs   []int32
	}
)

const (
	PointPolicyFinishPos PointPolicyType = iota
	PointPolicyFastestLap
	PointPolicyLeastIncidents
	PointPolicyIncidentsExceeded
	PointPolicyQualificationPos
	PointPolicyTopNFinishers
	PointPolicyStewardPenalty
	PointPolicyManualAdjustment
	PointPolicyOfftracksExceeded
	PointPolicyLegacyPoints
	PointPolicyLegacyBonusPoints
	PointPolicyLegacyPenaltyPoints
	PointPolicyFinishedRace
)

const (
	PointPolicyClassPosition = iota
	PointPolicyClassBonus
	PointPolicyClassRacePenalty
	PointPolicyClassStewardPenalty
)

var (
	_                       Input = (*defaultInputImpl)(nil)
	stringToPointPolicyType       = map[string]PointPolicyType{
		"finish_pos":            PointPolicyFinishPos,
		"fastest_lap":           PointPolicyFastestLap,
		"least_incidents":       PointPolicyLeastIncidents,
		"incidents_exceeded":    PointPolicyIncidentsExceeded,
		"qualification_pos":     PointPolicyQualificationPos,
		"top_n_finishers":       PointPolicyTopNFinishers,
		"steward_penalty":       PointPolicyStewardPenalty,
		"manual_adjustment":     PointPolicyManualAdjustment,
		"offtracks_exceeded":    PointPolicyOfftracksExceeded,
		"legacy_points":         PointPolicyLegacyPoints,
		"legacy_bonus_points":   PointPolicyLegacyBonusPoints,
		"legacy_penalty_points": PointPolicyLegacyPenaltyPoints,
		"finished_race":         PointPolicyFinishedRace,
	}
	pointPolicyTypeToString = func() map[PointPolicyType]string {
		m := make(map[PointPolicyType]string)
		for str, val := range stringToPointPolicyType {
			m[val] = str
		}
		return m
	}()
)

func (p PointPolicyType) MarshalText() ([]byte, error) {
	str, ok := pointPolicyTypeToString[p]
	if !ok {
		return nil, fmt.Errorf("invalid PointPolicyType: %d", p)
	}
	return []byte(str), nil
}

func (p *PointPolicyType) UnmarshalText(text []byte) error {
	str := string(text)
	val, ok := stringToPointPolicyType[str]
	if !ok {
		return fmt.Errorf("invalid PointPolicyType: %s", str)
	}
	*p = val
	return nil
}

func (p PointPolicyType) String() string {
	str, ok := pointPolicyTypeToString[p]
	if !ok {
		return fmt.Sprintf("unknown(%d)", p)
	}
	return str
}

func (p PointPolicyType) IsPenalty() bool {
	return p.IsStewardPenalty() || p.IsRacePenalty()
}

func (p PointPolicyType) IsStewardPenalty() bool {
	//nolint:exhaustive // default case handles non-penalty policies
	switch p {
	case PointPolicyStewardPenalty, PointPolicyLegacyPenaltyPoints:
		return true
	default:
		return false
	}
}

func (p PointPolicyType) IsRacePenalty() bool {
	//nolint:exhaustive // default case handles non-penalty policies
	switch p {
	case PointPolicyIncidentsExceeded,
		PointPolicyOfftracksExceeded:
		return true
	default:
		return false
	}
}

func (p PointPolicyType) IsBonus() bool {
	//nolint:exhaustive // default case handles non-bonus policies
	switch p {
	case
		PointPolicyFastestLap,
		PointPolicyLeastIncidents,
		PointPolicyQualificationPos,
		PointPolicyTopNFinishers,
		PointPolicyLegacyBonusPoints,
		PointPolicyFinishedRace:
		return true
	default:
		return false
	}
}

func NewInput(opts ...InputOpt) Input {
	input := &defaultInputImpl{}
	for _, opt := range opts {
		opt(input)
	}
	return input
}

func WithFinishPosition(pos int32) InputOpt {
	return func(i *defaultInputImpl) *defaultInputImpl {
		i.finishPosition = pos
		return i
	}
}

func WithQualiPosition(pos int32) InputOpt {
	return func(i *defaultInputImpl) *defaultInputImpl {
		i.qualiPosition = pos
		return i
	}
}

func WithSimulationState(state string) InputOpt {
	return func(i *defaultInputImpl) *defaultInputImpl {
		i.simulationState = state
		return i
	}
}

func WithClassID(id int32) InputOpt {
	return func(i *defaultInputImpl) *defaultInputImpl {
		i.classID = id
		return i
	}
}

func WithDriverID(id int32) InputOpt {
	return func(i *defaultInputImpl) *defaultInputImpl {
		i.driverID = id
		return i
	}
}

func WithTeamID(id int32) InputOpt {
	return func(i *defaultInputImpl) *defaultInputImpl {
		i.teamID = id
		return i
	}
}

func WithTeamDriverIDs(ids []int32) InputOpt {
	return func(i *defaultInputImpl) *defaultInputImpl {
		i.teamDriverIDs = ids
		return i
	}
}

func WithIsGuest(isGuest bool) InputOpt {
	return func(i *defaultInputImpl) *defaultInputImpl {
		i.isGuest = isGuest
		return i
	}
}

func WithIgnored(ignored bool) InputOpt {
	return func(i *defaultInputImpl) *defaultInputImpl {
		i.ignored = ignored
		return i
	}
}

func WithIncidents(incidents int32) InputOpt {
	return func(i *defaultInputImpl) *defaultInputImpl {
		i.incidents = incidents
		return i
	}
}

func WithOfftracks(offtracks int32) InputOpt {
	return func(i *defaultInputImpl) *defaultInputImpl {
		i.offtracks = offtracks
		return i
	}
}

func WithLapsCompleted(laps int32) InputOpt {
	return func(i *defaultInputImpl) *defaultInputImpl {
		i.lapsCompleted = laps
		return i
	}
}

func WithFastestLap(lap int32) InputOpt {
	return func(i *defaultInputImpl) *defaultInputImpl {
		i.fastestLap = lap
		return i
	}
}

func WithReferenceID(id int32) InputOpt {
	return func(i *defaultInputImpl) *defaultInputImpl {
		i.referenceID = id
		return i
	}
}

func (i defaultInputImpl) FinishPosition() int32   { return i.finishPosition }
func (i defaultInputImpl) QualiPosition() int32    { return i.qualiPosition }
func (i defaultInputImpl) SimulationState() string { return i.simulationState }
func (i defaultInputImpl) ReferenceID() int32      { return i.referenceID }
func (i defaultInputImpl) ClassID() int32          { return i.classID }
func (i defaultInputImpl) DriverID() int32         { return i.driverID }
func (i defaultInputImpl) TeamID() int32           { return i.teamID }
func (i defaultInputImpl) IsGuest() bool           { return i.isGuest }
func (i defaultInputImpl) Ignored() bool           { return i.ignored }
func (i defaultInputImpl) Incidents() int32        { return i.incidents }
func (i defaultInputImpl) Offtracks() int32        { return i.offtracks }
func (i defaultInputImpl) LapsCompleted() int32    { return i.lapsCompleted }
func (i defaultInputImpl) FastestLap() int32       { return i.fastestLap }
func (i defaultInputImpl) TeamDriverIDs() []int32  { return i.teamDriverIDs }
