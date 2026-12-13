//nolint:dupl // crud operations are very similar across entities
package command

import (
	"context"
	"time"

	v1 "buf.build/gen/go/srlmgr/api/protocolbuffers/go/backend/command/v1"
	commonv1 "buf.build/gen/go/srlmgr/api/protocolbuffers/go/backend/common/v1"
	"github.com/aarondl/opt/omit"
	"github.com/aarondl/opt/omitnull"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/srlmgr/backend/db/models"
	"github.com/srlmgr/backend/grpc/services/conversion"
	"github.com/srlmgr/backend/log"
)

type resultEntryRequest interface {
	GetRaceGridId() uint32
	GetDriverId() uint32
	GetCarModelVariantId() uint32
	GetFinishingPosition() int32
	GetCompletedLaps() int32
	GetFastestLapTimeMs() int32
	GetIncidents() int32
	GetState() commonv1.ResultEntryState
	GetSimulationState() commonv1.ResultEntrySimulationState
	GetAdminNotes() string
}

type resultEntrySetter = models.ResultEntrySetter

type resultEntrySetterBuilder struct{}

//nolint:lll // readability
func (b resultEntrySetterBuilder) Build(msg resultEntryRequest) *resultEntrySetter {
	setter := &resultEntrySetter{}

	if gridID := msg.GetRaceGridId(); gridID != 0 {
		setter.RaceGridID = omit.From(int32(gridID))
	}

	if driverID := msg.GetDriverId(); driverID != 0 {
		setter.DriverID = omitnull.From(int32(driverID))
	}

	if carModelVariantID := msg.GetCarModelVariantId(); carModelVariantID != 0 {
		setter.CarModelVariantID = omitnull.From(int32(carModelVariantID))
	}

	if pos := msg.GetFinishingPosition(); pos != 0 {
		setter.FinishPosition = omit.From(pos)
	}

	if laps := msg.GetCompletedLaps(); laps != 0 {
		setter.LapsCompleted = omit.From(laps)
	}

	if lapTimeMs := msg.GetFastestLapTimeMs(); lapTimeMs != 0 {
		setter.FastestLapTimeMS = omitnull.From(lapTimeMs)
	}

	if incidents := msg.GetIncidents(); incidents != 0 {
		setter.Incidents = omitnull.From(incidents)
	}

	if state := msg.GetState(); state != commonv1.ResultEntryState_RESULT_ENTRY_STATE_UNSPECIFIED {
		setter.State = omit.From(resultStateToString(state))
	}

	if state := msg.GetSimulationState(); state != commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_UNSPECIFIED {
		setter.SimulationState = omit.From(resultSimulationStateToString(state))
	}

	if notes := msg.GetAdminNotes(); notes != "" {
		setter.AdminNotes = omitnull.From(notes)
	}

	return setter
}

//nolint:exhaustive // by design
func resultStateToString(state commonv1.ResultEntryState) string {
	switch state {
	case commonv1.ResultEntryState_RESULT_ENTRY_STATE_NORMAL:
		return conversion.ResultStateNormal
	case commonv1.ResultEntryState_RESULT_ENTRY_STATE_DQ:
		return conversion.ResultStateDQ
	case commonv1.ResultEntryState_RESULT_ENTRY_STATE_IGNORE:
		return conversion.ResultStateIgnore
	default:
		return ""
	}
}

//nolint:exhaustive // unspecified is handled as unset by the command builder
func resultSimulationStateToString(state commonv1.ResultEntrySimulationState) string {
	switch state {
	case commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_FINISHED:
		return conversion.ResultSimulationStateFinished
	case commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_DNF:
		return conversion.ResultSimulationStateDNF
	case commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_DQ:
		return conversion.ResultSimulationStateDQ
	case commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_DNS:
		return conversion.ResultSimulationStateDNS
	default:
		return ""
	}
}

//nolint:whitespace // editor/linter issue
func (s *service) CreateResultEntry(
	ctx context.Context,
	req *v1.CreateResultEntryRequest,
) (*v1.CreateResultEntryResponse, error) {
	l := s.logger.WithCtx(ctx)
	l.Debug("CreateResultEntry")
	setter := (resultEntrySetterBuilder{}).Build(req)

	var newEntry *models.ResultEntry
	if txErr := s.withTx(ctx, func(ctx context.Context) (err error) {
		setter.CreatedBy = omit.From(s.execUser(ctx))
		setter.UpdatedBy = omit.From(s.execUser(ctx))
		newEntry, err = s.repo.ResultEntries().Create(ctx, setter)
		return err
	}); txErr != nil {
		l.Error("failed to create result entry", log.ErrorField(txErr))
		trace.SpanFromContext(ctx).SetStatus(codes.Error, "failed to create result entry")
		return nil, s.conversion.ToConnectError(txErr)
	}

	trace.SpanFromContext(ctx).SetStatus(codes.Ok, "result entry created")
	return &v1.CreateResultEntryResponse{
		ResultEntry: s.conversion.ResultEntryToResultEntry(newEntry),
	}, nil
}

//nolint:whitespace // editor/linter issue
func (s *service) UpdateResultEntry(
	ctx context.Context,
	req *v1.UpdateResultEntryRequest,
) (*v1.UpdateResultEntryResponse, error) {
	l := s.logger.WithCtx(ctx)
	l.Debug("UpdateResultEntry")
	setter := (resultEntrySetterBuilder{}).Build(req)

	var newEntry *models.ResultEntry
	if txErr := s.withTx(ctx, func(ctx context.Context) (err error) {
		setter.UpdatedAt = omit.From(time.Now())
		setter.UpdatedBy = omit.From(s.execUser(ctx))
		newEntry, err = s.repo.ResultEntries().Update(
			ctx,
			int32(req.GetResultEntryId()),
			setter,
		)
		return err
	}); txErr != nil {
		l.Error("failed to update result entry", log.ErrorField(txErr))
		trace.SpanFromContext(ctx).SetStatus(codes.Error, "failed to update result entry")
		return nil, s.conversion.ToConnectError(txErr)
	}

	trace.SpanFromContext(ctx).SetStatus(codes.Ok, "result entry updated")
	return &v1.UpdateResultEntryResponse{
		ResultEntry: s.conversion.ResultEntryToResultEntry(newEntry),
	}, nil
}

//nolint:whitespace // editor/linter issue
func (s *service) DeleteResultEntry(
	ctx context.Context,
	req *v1.DeleteResultEntryRequest,
) (*v1.DeleteResultEntryResponse, error) {
	l := s.logger.WithCtx(ctx)
	l.Debug("DeleteResultEntry")

	if txErr := s.withTx(ctx, func(ctx context.Context) (err error) {
		err = s.repo.ResultEntries().DeleteByID(
			ctx,
			int32(req.GetResultEntryId()),
		)
		return err
	}); txErr != nil {
		l.Error("failed to delete result entry", log.ErrorField(txErr))
		trace.SpanFromContext(ctx).SetStatus(codes.Error, "failed to delete result entry")
		return nil, s.conversion.ToConnectError(txErr)
	}

	trace.SpanFromContext(ctx).SetStatus(codes.Ok, "result entry deleted")
	return &v1.DeleteResultEntryResponse{
		Deleted: true,
	}, nil
}
