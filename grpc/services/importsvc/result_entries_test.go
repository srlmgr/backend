package importsvc

import (
	"testing"

	commonv1 "buf.build/gen/go/srlmgr/api/protocolbuffers/go/backend/common/v1"

	"github.com/srlmgr/backend/db/models"
	"github.com/srlmgr/backend/grpc/services/conversion"
)

func TestBuildResultEntryCreateSetterPersistsSimulationState(t *testing.T) {
	t.Parallel()

	setter := buildResultEntryCreateSetter(
		&models.ImportBatch{RaceGridID: 10},
		&models.ResultEntry{
			SimulationState: conversion.ResultSimulationStateDNF,
		},
		"user",
	)

	simulationState := setter.SimulationState
	got := simulationState.GetOr("")
	expected := conversion.ResultSimulationStateDNF
	if !simulationState.IsValue() || got != expected {
		t.Fatalf("unexpected simulation state setter: %+v", setter.SimulationState)
	}
}

func TestBuildResultEntryCreateSetterUsesSimulationStateDefault(t *testing.T) {
	t.Parallel()

	setter := buildResultEntryCreateSetter(
		&models.ImportBatch{RaceGridID: 10},
		&models.ResultEntry{},
		"user",
	)

	if !setter.SimulationState.IsUnset() {
		t.Fatalf("expected simulation state to be unset, got %+v", setter.SimulationState)
	}
}

//nolint:funlen // table-driven enum conversion coverage
func TestBuildResultEntrySetterFromProtoPersistsSimulationState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		state commonv1.ResultEntrySimulationState
		want  string
	}{
		{
			name:  "finished",
			state: commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_FINISHED,
			want:  conversion.ResultSimulationStateFinished,
		},
		{
			name:  "dnf",
			state: commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_DNF,
			want:  conversion.ResultSimulationStateDNF,
		},
		{
			name:  "disqualified",
			state: commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_DQ,
			want:  conversion.ResultSimulationStateDQ,
		},
		{
			name:  "did not start",
			state: commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_DNS,
			want:  conversion.ResultSimulationStateDNS,
		},
		{
			name:  "unspecified",
			state: commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_UNSPECIFIED,
			want:  conversion.ResultSimulationStateUnspecified,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			setter := buildResultEntrySetterFromProto(
				&commonv1.ResultEntry{SimulationState: tt.state},
				"user",
			)
			simulationState := setter.SimulationState
			if !simulationState.IsValue() || simulationState.MustGet() != tt.want {
				t.Fatalf(
					"unexpected simulation state setter: got %+v want %q",
					setter.SimulationState,
					tt.want,
				)
			}
		})
	}
}
