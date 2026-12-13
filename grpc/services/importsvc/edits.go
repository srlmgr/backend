package importsvc

import (
	"context"
	"encoding/json"
	"time"

	commonv1 "buf.build/gen/go/srlmgr/api/protocolbuffers/go/backend/common/v1"
	importv1 "buf.build/gen/go/srlmgr/api/protocolbuffers/go/backend/import/v1"
	"connectrpc.com/connect/v2"
	"github.com/aarondl/opt/null"
	"github.com/aarondl/opt/omit"
	"github.com/aarondl/opt/omitnull"
	"github.com/stephenafamo/bob/types"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/srlmgr/backend/db/models"
	"github.com/srlmgr/backend/grpc/services/conversion"
	"github.com/srlmgr/backend/log"
)

//nolint:whitespace,funlen // editor/linter issue
func (s *service) ApplyResultEdits(
	ctx context.Context,
	req *importv1.ApplyResultEditsRequest,
) (*importv1.ApplyResultEditsResponse, error,
) {
	l := s.logger.WithCtx(ctx)
	l.Debug("ApplyResultEdits")

	gridID := int32(req.GetRaceGridId())

	if gridID == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			"race_id is required")
	}
	if len(req.GetEditedRows()) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			"edited_rows must not be empty")
	}

	// Load event to get current processing state.
	event, err := s.repo.Events().LoadByGridID(ctx, gridID)
	if err != nil {
		l.Error("failed to load event", log.ErrorField(err))
		trace.SpanFromContext(ctx).SetStatus(codes.Error, "failed to load event")
		return nil, s.conversion.ToConnectError(err)
	}

	// Resolve the import batch for the race.
	batch, err := s.repo.ImportBatches().LoadByRaceGridID(ctx, gridID)
	if err != nil {
		l.Error("failed to load import batch", log.ErrorField(err))
		trace.SpanFromContext(ctx).SetStatus(codes.Error, "failed to load import batch")
		return nil, s.conversion.ToConnectError(err)
	}

	fromState := batch.ProcessingState
	toState := conversion.EventProcessingStatePreprocessed
	execUser := s.execUser(ctx)
	emptyJSON := types.JSON[json.RawMessage]{Val: json.RawMessage("{}")}

	var updatedRows int32

	if txErr := s.withTx(ctx, func(ctx context.Context) error {
		for _, row := range req.GetEditedRows() {
			if row.GetId() == 0 {
				return connect.NewError(connect.CodeInvalidArgument,
					"result entry id is required in edited_rows")
			}

			// Verify the entry belongs to the correct race.
			existing, loadErr := s.repo.ResultEntries().LoadByID(ctx, int32(row.GetId()))
			if loadErr != nil {
				return loadErr
			}
			if existing.RaceGridID != gridID {
				return connect.Errorf(connect.CodeInvalidArgument,
					"result entry %d does not belong to race %d",
					row.GetId(), gridID)
			}

			setter := buildResultEntrySetterFromProto(row, execUser)
			if _, updateErr := s.repo.ResultEntries().
				Update(ctx, int32(row.GetId()), setter); updateErr != nil {
				return updateErr
			}
			updatedRows++
		}

		// Advance batch state.
		_, updateErr := s.repo.ImportBatches().Update(
			ctx,
			batch.ID,
			&models.ImportBatchSetter{
				ProcessingState: omit.From(toState),
				ProcessedAt:     omitnull.From(time.Now()),
				UpdatedAt:       omit.From(time.Now()),
				UpdatedBy:       omit.From(execUser),
			},
		)
		if updateErr != nil {
			return updateErr
		}

		// Advance event state.
		_, updateErr = s.repo.Events().Update(
			ctx,
			event.ID,
			&models.EventSetter{
				ProcessingState: omit.From(toState),
				UpdatedAt:       omit.From(time.Now()),
				UpdatedBy:       omit.From(execUser),
			},
		)
		if updateErr != nil {
			return updateErr
		}

		// Write audit row.
		_, updateErr = s.repo.EventProcessingAudit().Create(
			ctx,
			&models.EventProcessingAuditSetter{
				EventID:       omit.From(event.ID),
				ImportBatchID: omitnull.From(batch.ID),
				FromState:     omitnull.From(fromState),
				ToState:       omit.From(toState),
				Action:        omit.From("apply_result_edits"),
				PayloadJSON:   omit.From(emptyJSON),
				CreatedBy:     omit.From(execUser),
				UpdatedBy:     omit.From(execUser),
			},
		)
		return updateErr
	}); txErr != nil {
		l.Error("failed to apply result edits", log.ErrorField(txErr))
		trace.SpanFromContext(ctx).SetStatus(codes.Error, "failed to apply result edits")
		return nil, s.conversion.ToConnectError(txErr)
	}

	trace.SpanFromContext(ctx).SetStatus(codes.Ok, "result edits applied")
	return &importv1.ApplyResultEditsResponse{
		UpdatedRows: updatedRows,
	}, nil
}

//nolint:whitespace // editor/linter issue
func buildResultEntrySetterFromProto(
	row *commonv1.ResultEntry,
	execUser string,
) *models.ResultEntrySetter {
	setter := &models.ResultEntrySetter{
		FinishPosition:    omit.From(row.GetFinishingPosition()),
		LapsCompleted:     omit.From(row.GetCompletedLaps()),
		FastestLapTimeMS:  nullOnZero(row.GetFastestLapTimeMs()),
		QualiLapTimeMS:    nullOnZero(row.GetQualiTimeMs()),
		TotalTimeMS:       nullOnZero(row.GetTotalTimeMs()),
		DriverID:          nullOnZero(int32(row.GetDriverId())),
		CarModelVariantID: nullOnZero(int32(row.GetCarModelVariantId())),
		Incidents:         omitnull.From(row.GetIncidents()),
		Offtracks:         omit.From(row.GetOfftracks()),
		State:             omit.From(resultStateToStr(row.GetState())),
		SimulationState: omit.From(
			resultSimulationStateToStr(row.GetSimulationState()),
		),
		IsGuestStarter: omit.From(row.GetIsGuestDriver()),
		AdminNotes:     omitnull.From(row.GetAdminNotes()),
		RawCarName:     omitnull.From(row.GetRawCarName()),
		RawDriverName:  omitnull.From(row.GetRawDriverName()),
		RawTeamName:    omitnull.From(row.GetRawTeamName()),
		CarNumber:      omitnull.From(row.GetCarNumber()),
		UpdatedAt:      omit.From(time.Now()),
		UpdatedBy:      omit.From(execUser),
	}

	return setter
}

func nullOnZero[T comparable](v T) omitnull.Val[T] {
	var zero T
	if v == zero {
		return omitnull.FromNull(null.Val[T]{})
	}
	return omitnull.From(v)
}

//nolint:exhaustive // by design
func resultStateToStr(state commonv1.ResultEntryState) string {
	switch state {
	case commonv1.ResultEntryState_RESULT_ENTRY_STATE_NORMAL:
		return conversion.ResultStateNormal
	case commonv1.ResultEntryState_RESULT_ENTRY_STATE_DQ:
		return conversion.ResultStateDQ
	case commonv1.ResultEntryState_RESULT_ENTRY_STATE_MAPPING_ERROR:
		return conversion.ResultStateMappingError
	case commonv1.ResultEntryState_RESULT_ENTRY_STATE_IGNORE:
		return conversion.ResultStateIgnore
	default:
		return ""
	}
}

//nolint:exhaustive,whitespace // by design; editor/linter issue
func resultSimulationStateToStr(
	state commonv1.ResultEntrySimulationState,
) string {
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
		return conversion.ResultSimulationStateUnspecified
	}
}
