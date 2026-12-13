//nolint:lll,golines // table data remains readable
package iracing

import (
	"testing"

	"github.com/srlmgr/backend/grpc/services/conversion"
)

func TestNormalizeSimulationState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		reasonOutID int
		reasonOut   string
		want        string
	}{
		{name: "blank", reasonOut: "", want: conversion.ResultSimulationStateFinished},
		{name: "running", reasonOut: "Running", want: conversion.ResultSimulationStateFinished},
		{name: "finished", reasonOut: "Finished", want: conversion.ResultSimulationStateFinished},
		{name: "zero", reasonOutID: 0, reasonOut: "0", want: conversion.ResultSimulationStateFinished},
		{name: "dnf", reasonOut: "DNF", want: conversion.ResultSimulationStateDNF},
		{name: "did not finish", reasonOut: "Did Not Finish", want: conversion.ResultSimulationStateDNF},
		{name: "ret", reasonOut: "RET", want: conversion.ResultSimulationStateDNF},
		{name: "retired", reasonOut: "Retired", want: conversion.ResultSimulationStateDNF},
		{name: "disconnected", reasonOut: "Disconnected", want: conversion.ResultSimulationStateDNF},
		{name: "numeric dnf", reasonOutID: 32, reasonOut: "Unknown", want: conversion.ResultSimulationStateDNF},
		{name: "numeric dq", reasonOutID: 29, reasonOut: "Unknown", want: conversion.ResultSimulationStateDQ},
		{name: "dsq", reasonOut: "DSQ", want: conversion.ResultSimulationStateDQ},
		{name: "disqualified", reasonOut: "Disqualified", want: conversion.ResultSimulationStateDQ},
		{name: "dq", reasonOut: "DQ", want: conversion.ResultSimulationStateDQ},
		{name: "numeric dq text", reasonOut: "29", want: conversion.ResultSimulationStateDQ},
		{name: "dns", reasonOut: "DNS", want: conversion.ResultSimulationStateDNS},
		{name: "did not start", reasonOut: "Did Not Start", want: conversion.ResultSimulationStateDNS},
		{name: "unknown", reasonOut: "Unknown Reason", want: conversion.ResultSimulationStateFinished},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := normalizeSimulationState(tt.reasonOutID, tt.reasonOut)
			if got != tt.want {
				t.Fatalf("normalizeSimulationState(%d, %q) = %q; want %q",
					tt.reasonOutID, tt.reasonOut, got, tt.want)
			}
		})
	}
}
