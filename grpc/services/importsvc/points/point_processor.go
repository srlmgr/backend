package points

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/samber/lo"

	"github.com/srlmgr/backend/log"
)

//nolint:whitespace // editor/linter issue
func NewPointSystemProcessor(
	ctx context.Context,
	settings *PointSystemSettings,
) *PointSystemProcessor {
	return &PointSystemProcessor{
		logger:   log.GetFromContext(ctx).Named("points"),
		settings: settings,
	}
}

type (
	positionBasedPoints interface {
		Process(inputs []Input, points []PointType) []Output
	}

	PointSystemProcessor struct {
		logger   *log.Logger
		settings *PointSystemSettings
	}

	standardPosBasedProcessor struct {
		policyType PointPolicyType
	}

	workOutput struct {
		refID   int32
		classID int32
		points  PointType
		msg     string
		origin  PointPolicyType
		meta    MetaType
	}
)

var (
	_ positionBasedPoints = (*standardPosBasedProcessor)(nil)
	_ Output              = (*workOutput)(nil)
)

func (w workOutput) ReferenceID() int32      { return w.refID }
func (w workOutput) ClassID() int32          { return w.classID }
func (w workOutput) Points() PointType       { return w.points }
func (w workOutput) Msg() string             { return w.msg }
func (w workOutput) Origin() PointPolicyType { return w.origin }
func (w workOutput) Meta() MetaType          { return w.meta }

//nolint:whitespace // editor/linter issue
func (p *standardPosBasedProcessor) Process(
	inputs []Input, points []PointType,
) []Output {
	ret := make([]Output, 0)
	for i, input := range inputs {
		if i >= len(points) {
			break
		}

		msg := fmt.Sprintf("for pos %d", i+1)

		ret = append(ret, workOutput{
			refID:   input.ReferenceID(),
			classID: input.ClassID(),
			points:  points[i],
			msg:     msg,
			origin:  p.policyType,
			meta:    MetaType{Version: 1, Data: PositionMeta{Pos: i + 1}},
		})
	}
	return ret
}

//nolint:whitespace,funlen // editor/linter issue
func (p *PointSystemProcessor) ProcessPoints(
	inputs []Input,
	policies []PointPolicyType,
	awardSettings map[PointPolicyType][]PointType,
	penaltySettings map[PointPolicyType]any,
) ([]Output, error) {
	ret := make([]Output, 0)
	sortedByFinishPos := lo.Clone(inputs)
	slices.SortFunc(
		sortedByFinishPos, func(a, b Input) int {
			return int(a.FinishPosition() - b.FinishPosition())
		},
	)
	byClass := lo.GroupBy(sortedByFinishPos,
		func(item Input) int32 { return item.ClassID() })
	for _, classInputs := range byClass {
		eligibleInputs := p.collectEligibleInputs(classInputs)
		for _, policyType := range policies {
			//nolint:exhaustive // only position based here
			switch policyType {
			case PointPolicyFinishPos, PointPolicyTopNFinishers:
				worker := &standardPosBasedProcessor{policyType: policyType}
				pInput := p.eligibleForPositionPoints(lo.Clone(eligibleInputs))
				slices.SortFunc(
					pInput, func(a, b Input) int {
						return int(a.FinishPosition() - b.FinishPosition())
					},
				)

				polSettings := awardSettings[policyType]
				ret = append(ret, worker.Process(pInput, polSettings)...)
			case PointPolicyQualificationPos:
				worker := &standardPosBasedProcessor{policyType: policyType}
				pInput := lo.Clone(eligibleInputs)
				slices.SortFunc(
					pInput, func(a, b Input) int {
						return int(a.QualiPosition() - b.QualiPosition())
					},
				)
				polSettings := awardSettings[policyType]
				ret = append(ret, worker.Process(pInput, polSettings)...)

			case PointPolicyFastestLap:
				worker := &standardPosBasedProcessor{policyType: policyType}
				pInput := lo.Filter(lo.Clone(eligibleInputs),
					func(inp Input, _ int) bool {
						return inp.FastestLap() > 0
					})
				slices.SortFunc(
					pInput, func(a, b Input) int {
						return int(a.FastestLap() - b.FastestLap())
					},
				)
				polSettings := awardSettings[policyType]
				ret = append(ret, worker.Process(pInput, polSettings)...)

			case PointPolicyLeastIncidents:
				worker := &standardPosBasedProcessor{policyType: policyType}
				pInput := p.eligibleForPositionPoints(lo.Clone(eligibleInputs))
				slices.SortFunc(
					pInput, func(a, b Input) int {
						ret := a.Incidents() - b.Incidents()
						if ret == 0 {
							// tiebreaker: finish position
							return int(a.FinishPosition() - b.FinishPosition())
						}
						return int(ret)
					},
				)
				polSettings := awardSettings[policyType]
				ret = append(ret, worker.Process(pInput, polSettings)...)
			case PointPolicyFinishedRace:
				polSettings := awardSettings[policyType]
				ret = append(
					ret,
					p.handleFinishedRacePolicy(lo.Clone(eligibleInputs), polSettings)...,
				)
			}
		}
		// next: apply policies on awarded position points
		// e.g. stuff like "10% reduction for more than 3 incidents"
		for _, policyType := range policies {
			//nolint:exhaustive // may be extended with addition policies
			switch policyType {
			case PointPolicyIncidentsExceeded:
				polSettings, ok := penaltySettings[policyType].(ThresholdPenaltySettings)
				if !ok {
					continue
				}
				ret = append(
					ret,
					p.handleIncidentsExceededPolicy(ret, polSettings, eligibleInputs)...,
				)
			case PointPolicyOfftracksExceeded:
				polSettings, ok := penaltySettings[policyType].(OfftracksExceededSettings)
				if !ok {
					continue
				}
				ret = append(
					ret,
					p.handleOfftrackExceededPolicy(polSettings, eligibleInputs)...,
				)
			}
		}
	}

	return ret, nil
}

//nolint:whitespace // editor/linter issue
func (p *PointSystemProcessor) handleFinishedRacePolicy(
	inputs []Input,
	bonuses []PointType,
) []Output {
	if len(bonuses) == 0 {
		return nil
	}

	pointsForFinishedRace := PointType(0)
	for _, bonus := range bonuses {
		pointsForFinishedRace += bonus
	}
	ret := make([]Output, 0, len(inputs))
	for _, input := range inputs {
		if input.SimulationState() != "finished" {
			continue
		}
		ret = append(ret, workOutput{
			refID:   input.ReferenceID(),
			classID: input.ClassID(),
			points:  pointsForFinishedRace,
			msg:     "finished race",
			origin:  PointPolicyFinishedRace,
			meta:    MetaType{Version: 1},
		})
	}
	return ret
}

// uses already produced outputs from previous steps
func (p *PointSystemProcessor) handleIncidentsExceededPolicy(
	outputs []Output, settings ThresholdPenaltySettings, inputs []Input,
) []Output {
	// here we are interested in output produced by PointsPolicyFinishPos
	filtered := lo.Filter(outputs, func(output Output, _ int) bool {
		return output.Origin() == PointPolicyFinishPos
	})
	byRef := lo.SliceToMap(filtered, func(item Output) (int32, PointType) {
		return item.ReferenceID(), item.Points()
	})
	ret := make([]Output, 0)
	for _, inp := range inputs {
		// TODO: need to figure out how handle different policy type settings
		// and how to extract the parameter values
		// here we need: incidentThreshold, reductionPct, and maybe others in the future
		threshold := settings.Threshold
		penaltyPct := settings.PenaltyPct
		if inp.Incidents() > threshold {
			refID := inp.ReferenceID()
			points, ok := byRef[refID]
			if ok {
				out := workOutput{
					refID:   refID,
					classID: inp.ClassID(),
					points:  PointType(math.Round(float64(points) * -penaltyPct)),
					msg: fmt.Sprintf("%d%% reduction for %d incidents (limit: %d)",
						int(penaltyPct*100), inp.Incidents(), threshold),
					origin: PointPolicyIncidentsExceeded,
					meta: MetaType{
						Version: 1,
						Data: IncidentExceededMeta{
							Incidents:       int(inp.Incidents()),
							Limit:           int(threshold),
							PenaltyPct:      penaltyPct,
							AffectsSkipCalc: settings.AffectsSkipCalc,
						},
					},
				}
				ret = append(ret, out)
			}
		}
	}
	return ret
}

//nolint:whitespace // editor/linter issue
func (p *PointSystemProcessor) handleOfftrackExceededPolicy(
	settings OfftracksExceededSettings, inputs []Input,
) []Output {
	ret := make([]Output, 0)
	for _, inp := range inputs {
		offtracks := inp.Offtracks()
		if offtracks <= settings.Threshold {
			continue
		}

		exceeded := offtracks - settings.Threshold
		penalty := PointType(0)
		if settings.PerExceedancePenalty > 0 {
			penalty += PointType(exceeded) * settings.PerExceedancePenalty
		}
		if settings.GlobalPenalty > 0 {
			penalty += settings.GlobalPenalty
		}
		if penalty == 0 {
			continue
		}
		penalty = -penalty

		ret = append(ret, workOutput{
			refID:   inp.ReferenceID(),
			classID: inp.ClassID(),
			points:  penalty,
			msg: fmt.Sprintf("%g points penalty for %d offtracks (limit: %d)",
				-penalty, offtracks, settings.Threshold),
			origin: PointPolicyOfftracksExceeded,
			meta: MetaType{
				Version: 1,
				Data: OfftrackExceededMeta{
					Offtracks:            int(offtracks),
					Limit:                int(settings.Threshold),
					PerExceedancePenalty: settings.PerExceedancePenalty,
					GlobalPenalty:        settings.GlobalPenalty,
					AffectsSkipCalc:      settings.AffectsSkipCalc,
				},
			},
		})
	}
	return ret
}

func (p *PointSystemProcessor) collectEligibleInputs(inputs []Input) []Input {
	if len(inputs) == 0 {
		return inputs
	}

	ret := lo.Filter(inputs, func(inp Input, _ int) bool {
		if inp.Ignored() {
			return false
		}
		if !p.settings.Eligibility.Guests && inp.IsGuest() {
			return false
		}
		return true
	})
	return ret
}

func (p *PointSystemProcessor) eligibleForPositionPoints(inputs []Input) []Input {
	if len(inputs) == 0 {
		return inputs
	}

	first := inputs[0]
	needsLaps := int32(0)
	if p.settings.Eligibility.RaceDistPct > 0 {
		raw := float64(first.LapsCompleted()) * p.settings.Eligibility.RaceDistPct
		needsLaps = int32(math.Ceil(raw))
	}
	ret := lo.Filter(inputs, func(inp Input, _ int) bool {
		if !p.settings.Eligibility.Guests && inp.IsGuest() {
			return false
		}
		if needsLaps > 0 && inp.LapsCompleted() < needsLaps {
			return false
		}
		return true
	})
	return ret
}
