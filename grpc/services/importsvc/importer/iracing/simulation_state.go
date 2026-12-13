package iracing

import (
	"strconv"
	"strings"

	"github.com/srlmgr/backend/grpc/services/conversion"
)

func normalizeSimulationState(reasonOutID int, reasonOut string) string {
	if reasonOutID == 29 {
		return conversion.ResultSimulationStateDQ
	}
	if reasonOutID != 0 {
		return conversion.ResultSimulationStateDNF
	}

	reasonOut = strings.ToLower(strings.TrimSpace(reasonOut))
	if reasonOut == "" || reasonOut == "0" ||
		reasonOut == "running" || reasonOut == "finished" {

		return conversion.ResultSimulationStateFinished
	}

	switch reasonOut {
	case "dns", "did not start":
		return conversion.ResultSimulationStateDNS
	case "dsq", "disqualified", "dq":
		return conversion.ResultSimulationStateDQ
	case "dnf", "did not finish", "ret", "retired", "disconnected":
		return conversion.ResultSimulationStateDNF
	}

	if numericReason, err := strconv.Atoi(reasonOut); err == nil {
		switch {
		case numericReason == 29:
			return conversion.ResultSimulationStateDQ
		case numericReason != 0:
			return conversion.ResultSimulationStateDNF
		default:
			return conversion.ResultSimulationStateFinished
		}
	}

	return conversion.ResultSimulationStateFinished
}
