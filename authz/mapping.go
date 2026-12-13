package authz

import "fmt"

const commandServiceName = "backend.command.v1.CommandService"

type scopeKind string

const (
	scopeNone       scopeKind = "none"
	scopeSeries     scopeKind = "series"
	scopeSimulation scopeKind = "simulation"
)

// ProcedurePolicy describes authorization requirements for one RPC procedure.
type ProcedurePolicy struct {
	Capability     string
	AllowAnonymous bool
	Scope          scopeKind
}

func procedure(service, method string) string {
	return fmt.Sprintf("/%s/%s", service, method)
}

func defaultProcedurePolicies() map[string]ProcedurePolicy {
	policies := map[string]ProcedurePolicy{}
	addQueryPolicies(policies)
	addFrontendPolicies(policies)
	addBookingPolicies(policies)
	addStandingsPolicies(policies)
	addCommandPolicies(policies)
	addImportPolicies(policies)
	addAdminPolicies(policies)
	return policies
}

//nolint:funlen // long list of policies
func addQueryPolicies(policies map[string]ProcedurePolicy) {
	queryService := "backend.query.v1.QueryService"
	for _, method := range []string{
		"GetDriverStandings",
		"GetTeamStandings",
		"GetEventResults",
		"GetEventBookingEntries",
		"GetSimulation",
		"GetSeries",
		"GetSeason",
		"GetEvent",
		"GetRace",
		"GetRaceGrid",
		"GetDriver",
		"GetSeasonDriver",
		"GetTeam",
		"GetTeamMembers",
		"GetResultEntry",
		"GetSummary",
		"GetPointSystem",
		"GetTrack",
		"GetTrackLayout",
		"GetCarManufacturer",
		"GetCarModel",
		"GetCarModelVariant",
		"GetCarBrand",
		"GetCarClass",
		"ListCarManufacturers",
		"ListCarBrands", // to be removed and currently replaced by ListCarModelsV2
		"ListCarModels",
		"ListCarModelsV2", // to be removed in the future, use  "ListCarModels" instead
		"ListCarModelVariants",
		"ListCarClasses",
		"ListCarClassModels", // to be removed
		"ListCarClassModelVariants",
		"ListSimulations",
		"ListSeries",
		"ListSeasons",
		"ListEvents",
		"ListRaces",
		"ListRaceGrids",
		"ListDrivers",
		"ListTeams",
		"ListPointSystems",
		"ListTracks",
		"ListTrackLayouts",
		"ResolveSeasonTarget",
	} {
		policies[procedure(queryService, method)] = ProcedurePolicy{
			Capability:     "query.read",
			AllowAnonymous: true,
			Scope:          scopeNone,
		}
	}
}

func addFrontendPolicies(policies map[string]ProcedurePolicy) {
	frontendService := "backend.query.v1.FrontendService"
	for _, method := range []string{
		"ListSeasonsOverview",
		"ListSeasonEvents",
		"ListSeasonDrivers",
		"ListSeasonTeams",
		"ListSeasonCarClasses",
		"ListSeasonCarModels", // to be removed
		"ListSeasonCarModelVariants",
		"ListTrackLayouts",
	} {
		policies[procedure(frontendService, method)] = ProcedurePolicy{
			Capability:     "query.read",
			AllowAnonymous: true,
			Scope:          scopeNone,
		}
	}
}

func addBookingPolicies(policies map[string]ProcedurePolicy) {
	bookingService := "backend.query.v1.BookingsService"
	for _, method := range []string{
		"GetBookingEntries",
	} {
		policies[procedure(bookingService, method)] = ProcedurePolicy{
			Capability:     "query.read",
			AllowAnonymous: true,
			Scope:          scopeNone,
		}
	}
}

func addStandingsPolicies(policies map[string]ProcedurePolicy) {
	standingsService := "backend.query.v1.StandingsService"
	for _, method := range []string{
		"GetStandings",
	} {
		policies[procedure(standingsService, method)] = ProcedurePolicy{
			Capability:     "query.read",
			AllowAnonymous: true,
			Scope:          scopeNone,
		}
	}
}

func addCommandPolicies(policies map[string]ProcedurePolicy) {
	addSeasonWriteCommandPolicies(policies)
	addSimulationScopedCommandPolicies(policies)
	addMasterDataCommandPolicies(policies)
}

//nolint:funlen // long list
func addSeasonWriteCommandPolicies(policies map[string]ProcedurePolicy) {
	commandService := commandServiceName
	for _, method := range []string{
		"CreateSeason",
		"UpdateSeason",
		"DeleteSeason",
		"CreateEvent",
		"UpdateEvent",
		"DeleteEvent",
		"CreateRace",
		"UpdateRace",
		"DeleteRace",
		"CreateRaceGrid",
		"UpdateRaceGrid",
		"DeleteRaceGrid",
		"CreateDriver",
		"UpdateDriver",
		"DeleteDriver",
		"SetSimulationDriverAliases",
		"AddSeasonDriver",
		"RemoveSeasonDriver",
		"DeleteSeasonDriver",
		"SetSeasonDrivers",
		"CreateCarClass",
		"UpdateCarClass",
		"DeleteCarClass",
		"AssignCarModelVariantToCarClass",
		"UnassignCarModelVariantFromCarClass",
		"AssignCarClassToSeason",
		"UnassignCarClassFromSeason",
		"SetSeasonCarClasses",
		"SetSeasonCarModels",
		"SetSeasonCarModelVariants",
		"CreateTeam",
		"UpdateTeam",
		"DeleteTeam",
		"SetTeamMembers",
		"AddTeamMember",
		"RemoveTeamMember",
		"DeleteTeamMember",
		"CreatePointSystem",
		"UpdatePointSystem",
		"DeletePointSystem",
		"CreateResultEntry",
		"UpdateResultEntry",
		"DeleteResultEntry",
	} {
		policies[procedure(commandService, method)] = ProcedurePolicy{
			Capability: "season.write",
			Scope:      scopeSeries,
		}
	}
}

func addSimulationScopedCommandPolicies(policies map[string]ProcedurePolicy) {
	commandService := commandServiceName
	for _, method := range []string{
		"CreateSimulation",
		"UpdateSimulation",
		"DeleteSimulation",
		"SetSimulationTrackLayoutAliases",
		"SetSimulationCarAliases",
	} {
		policies[procedure(commandService, method)] = ProcedurePolicy{
			Capability: "simulation.write",
			Scope:      scopeSimulation,
		}
	}

	for _, method := range []string{
		"CreateSeries",
		"UpdateSeries",
		"DeleteSeries",
	} {
		policies[procedure(commandService, method)] = ProcedurePolicy{
			Capability: "series.write",
			Scope:      scopeSimulation,
		}
	}
}

func addMasterDataCommandPolicies(policies map[string]ProcedurePolicy) {
	commandService := commandServiceName
	for _, method := range []string{
		"CreateTrack",
		"UpdateTrack",
		"DeleteTrack",
		"CreateTrackLayout",
		"UpdateTrackLayout",
		"DeleteTrackLayout",
		"CreateCarManufacturer",
		"UpdateCarManufacturer",
		"DeleteCarManufacturer",
		"CreateCarBrand", // to be removed and currently replaced by CreateCarModel
		"UpdateCarBrand", // to be removed and currently replaced by UpdateCarModel
		"DeleteCarBrand", // to be removed and currently replaced by DeleteCarModel
		"CreateCarModel",
		"CreateCarModelV2", // tmp workaround for CreateCarModel
		"CreateCarModelVariant",
		"UpdateCarModelVariant",
		"DeleteCarModelVariant",
		"UpdateCarModel",
		"DeleteCarModel",
	} {
		policies[procedure(commandService, method)] = ProcedurePolicy{
			Capability: "master_data.write",
			Scope:      scopeNone,
		}
	}
}

func addImportPolicies(policies map[string]ProcedurePolicy) {
	importService := "backend.import.v1.ImportService"
	for _, method := range []string{
		"UploadResultsFile",
		"ResolveMappings",
		"GetPreprocessPreview",
		"ApplyResultEdits",
		"ComputeBookingEntries",
		"ComputeTeamContributions",
		"CleanupProcessingData",
		"AddPenalty",
		"UpdatePenalty",
		"DeletePenalty",
	} {
		policies[procedure(importService, method)] = ProcedurePolicy{
			Capability: "import.write",
			Scope:      scopeSeries,
		}
	}
	policies[procedure(importService, "FinalizeEventProcessing")] = ProcedurePolicy{
		Capability: "import.finalize",
		Scope:      scopeSeries,
	}
}

func addAdminPolicies(policies map[string]ProcedurePolicy) {
	adminService := "backend.admin.v1.AdminService"
	for _, method := range []string{
		"MarkResultState",
		"UpdateBookingEntryPoints",
		"CreateManualBookingEntry",
	} {
		policies[procedure(adminService, method)] = ProcedurePolicy{
			Capability: "admin.write",
			Scope:      scopeSeries,
		}
	}
}
