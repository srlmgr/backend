//nolint:dupl // due to nature of conversion code
package conversion

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	commonv1 "buf.build/gen/go/srlmgr/api/protocolbuffers/go/backend/common/v1"
	queryv1 "buf.build/gen/go/srlmgr/api/protocolbuffers/go/backend/query/v1"
	"connectrpc.com/connect/v2"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/srlmgr/backend/db/dberrors"
	"github.com/srlmgr/backend/db/models"
	mytypes "github.com/srlmgr/backend/db/mytypes"
	"github.com/srlmgr/backend/log"
	"github.com/srlmgr/backend/repository/repoerrors"
	"github.com/srlmgr/backend/service"
	"github.com/srlmgr/backend/service/standings"
)

// ConvService converts database models to gRPC messages.
type ConvService struct {
	logger *log.Logger
}

// New creates a new conversion service.
func New() *ConvService {
	return &ConvService{logger: log.New()}
}

// ImportFormatsToProto converts persisted import format strings to protobuf enums.
func ImportFormatsToProto(formats []string) []commonv1.ImportFormat {
	if len(formats) == 0 {
		return nil
	}

	out := make([]commonv1.ImportFormat, 0, len(formats))
	for _, format := range formats {
		switch format {
		case ImportFormatJSON:
			out = append(out, commonv1.ImportFormat_IMPORT_FORMAT_JSON)
		case ImportFormatCSV:
			out = append(out, commonv1.ImportFormat_IMPORT_FORMAT_CSV)
		default:
			out = append(out, commonv1.ImportFormat_IMPORT_FORMAT_UNSPECIFIED)
		}
	}

	return out
}

// ImportFormatsFromProto converts protobuf enum values to persisted
// import format strings.
func ImportFormatsFromProto(formats []commonv1.ImportFormat) ([]string, error) {
	if len(formats) == 0 {
		return nil, nil
	}

	out := make([]string, 0, len(formats))
	for _, format := range formats {
		switch format {
		case commonv1.ImportFormat_IMPORT_FORMAT_JSON:
			out = append(out, ImportFormatJSON)
		case commonv1.ImportFormat_IMPORT_FORMAT_CSV:
			out = append(out, ImportFormatCSV)
		case commonv1.ImportFormat_IMPORT_FORMAT_XML:
			out = append(out, ImportFormatXML)
		case commonv1.ImportFormat_IMPORT_FORMAT_API:
			out = append(out, ImportFormatAPI)
		case commonv1.ImportFormat_IMPORT_FORMAT_UNSPECIFIED:
			// Skip unspecified formats.
		default:
			return nil, fmt.Errorf("unsupported import format: %s", format.String())
		}
	}

	return out, nil
}

// ImportConfigsToProto converts persisted simulation import config values to
// protobuf import configs.
//
//nolint:lll // readability
func ImportConfigsToProto(formats []mytypes.RaceSimImportFormat) []*commonv1.ImportConfig {
	if len(formats) == 0 {
		return nil
	}

	out := make([]*commonv1.ImportConfig, 0, len(formats))
	for _, format := range formats {
		item := &commonv1.ImportConfig{
			Format:               commonv1.ImportFormat_IMPORT_FORMAT_UNSPECIFIED,
			AllowMultipleUploads: format.AllowMultipleUploads,
		}
		switch string(format.Format) {
		case ImportFormatJSON:
			item.Format = commonv1.ImportFormat_IMPORT_FORMAT_JSON
		case ImportFormatCSV:
			item.Format = commonv1.ImportFormat_IMPORT_FORMAT_CSV
		case ImportFormatXML:
			item.Format = commonv1.ImportFormat_IMPORT_FORMAT_XML
		case ImportFormatAPI:
			item.Format = commonv1.ImportFormat_IMPORT_FORMAT_API
		}
		out = append(out, item)
	}

	return out
}

// ImportConfigsFromProto converts protobuf import configs to persisted
// simulation import config values.
//
//nolint:whitespace // editor/linter issue
func ImportConfigsFromProto(
	formats []*commonv1.ImportConfig,
) ([]mytypes.RaceSimImportFormat, error) {
	if len(formats) == 0 {
		return nil, nil
	}

	out := make([]mytypes.RaceSimImportFormat, 0, len(formats))
	for _, format := range formats {
		if format == nil {
			continue
		}

		item := mytypes.RaceSimImportFormat{
			AllowMultipleUploads: format.GetAllowMultipleUploads(),
		}
		switch format.GetFormat() {
		case commonv1.ImportFormat_IMPORT_FORMAT_JSON:
			item.Format = mytypes.ImportFormat(ImportFormatJSON)
		case commonv1.ImportFormat_IMPORT_FORMAT_CSV:
			item.Format = mytypes.ImportFormat(ImportFormatCSV)
		case commonv1.ImportFormat_IMPORT_FORMAT_XML:
			item.Format = mytypes.ImportFormat(ImportFormatXML)
		case commonv1.ImportFormat_IMPORT_FORMAT_API:
			item.Format = mytypes.ImportFormat(ImportFormatAPI)
		case commonv1.ImportFormat_IMPORT_FORMAT_UNSPECIFIED:
			continue
		default:
			return nil, fmt.Errorf("unsupported import format: %s",
				format.GetFormat().String())
		}

		out = append(out, item)
	}

	return out, nil
}

func SkipModeFromProto(skipMode commonv1.SkipMode) standings.SkipModeType {
	//nolint:exhaustive // intentionally skipping Unspecified
	switch skipMode {
	case commonv1.SkipMode_SKIP_MODE_NEVER:
		return standings.SkipModeNever
	case commonv1.SkipMode_SKIP_MODE_ALWAYS:
		return standings.SkipModeAlways
	case commonv1.SkipMode_SKIP_MODE_WHEN_APPLICABLE:
		return standings.SkipModeWhenApplicable
	default:
		return standings.SkipModeWhenApplicable
	}
}

//nolint:whitespace // editor/linter issue
func (s *ConvService) ServiceStandingsToProto(
	svcStandings *service.Standing,
) *queryv1.Standing {
	return &queryv1.Standing{
		StandingsType: queryv1.StandingsType(svcStandings.Type),
		ReferenceId:   uint32(svcStandings.ReferenceID),
		CarClassId:    uint32(svcStandings.CarClassID),
		EventId:       uint32(svcStandings.EventID),
		SkipInfo:      serviceSkipInfoToProto(svcStandings.SkipInfo),
		Data: &commonv1.StandingData{
			Position:       svcStandings.Data.Position,
			PrevPosition:   svcStandings.Data.PrevPosition,
			TotalPoints:    svcStandings.Data.TotalPoints,
			BonusPoints:    svcStandings.Data.BonusPoints,
			PenaltyPoints:  svcStandings.Data.PenaltyPoints,
			NumEvents:      svcStandings.Data.NumEvents,
			NumRaces:       svcStandings.Data.NumRaces,
			NumPenaltyFree: svcStandings.Data.NumPenaltyFree,
			NumWins:        svcStandings.Data.NumWins,
			NumPodiums:     svcStandings.Data.NumPodiums,
			NumTop5:        svcStandings.Data.NumTop5,
			NumTop10:       svcStandings.Data.NumTop10,
		},
	}
}

func serviceSkipInfoToProto(skipInfo *standings.SkipInfo) *queryv1.SkipInfo {
	if skipInfo == nil {
		return nil
	}

	return &queryv1.SkipInfo{
		TotalPoints: uint32(skipInfo.TotalPoints),
		Details: lo.Map(skipInfo.Details,
			func(detail standings.SkipInfoDetails, _ int) *queryv1.SkipInfoDetails {
				return &queryv1.SkipInfoDetails{
					EventId: uint32(detail.EventID),
					EventNo: uint32(detail.EventNo),
					Points:  uint32(detail.Points),
				}
			}),
	}
}

// RacingSimToSimulation converts a RacingSim model to a Simulation message.
//
//nolint:whitespace // editor/linter issue
func (s *ConvService) RacingSimToSimulation(
	model *models.RacingSim,
) *commonv1.Simulation {
	if model == nil {
		return nil
	}

	return &commonv1.Simulation{
		Id:       uint32(model.ID),
		Name:     model.Name,
		IsActive: model.IsActive,
		SupportedFormats: ImportConfigsToProto(
			racingSimImportFormats(model.SupportedImportFormats.Val),
		),
	}
}

// racingSimImportFormats extracts simulation import configs from a
// JSON-encoded array of RaceSimImportFormat values.
func racingSimImportFormats(raw json.RawMessage) []mytypes.RaceSimImportFormat {
	var formats []mytypes.RaceSimImportFormat
	if err := json.Unmarshal(raw, &formats); err != nil || len(formats) == 0 {
		return nil
	}

	return formats
}

// PointSystemToPointSystem converts a PointSystem model to a PointSystem message.
//
//nolint:lll // readability
func (s *ConvService) PointSystemToPointSystem(model *models.PointSystem) *commonv1.PointSystem {
	if model == nil {
		return nil
	}

	return &commonv1.PointSystem{
		Id:          uint32(model.ID),
		Name:        model.Name,
		Description: model.Description.GetOr(""),
		Eligibility: &commonv1.PointEligibility{
			Guests:                 model.GuestPoints,
			MinRaceDistancePercent: model.RaceDistancePCT.InexactFloat64(),
		},
		RaceSettings: s.pointSystemRaceSettings(model),
	}
}

// PointRuleToPointRule converts a PointRule model to a PointRule message.
// The full conversion from MetadataJSON to proto fields is deferred to
// a follow-up issue.
func (s *ConvService) PointRuleToPointRule(_ *models.PointRule) *commonv1.PointRule {
	return &commonv1.PointRule{}
}

// SeriesToSeries converts a Series model to a Series message.
func (s *ConvService) SeriesToSeries(model *models.Series) *commonv1.Series {
	if model == nil {
		return nil
	}

	return &commonv1.Series{
		Id:           uint32(model.ID),
		SimulationId: uint32(model.SimulationID),
		Name:         model.Name,
		Description:  model.Description.GetOr(""),
		IsActive:     model.IsActive,
	}
}

// SeasonToSeason converts a Season model to a Season message.
func (s *ConvService) SeasonToSeason(model *models.Season) *commonv1.Season {
	if model == nil {
		return nil
	}

	var startsAt *timestamppb.Timestamp
	if value := model.StartsAt.Ptr(); value != nil {
		startsAt = timestamppb.New(*value)
	}

	var endsAt *timestamppb.Timestamp
	if value := model.EndsAt.Ptr(); value != nil {
		endsAt = timestamppb.New(*value)
	}

	return &commonv1.Season{
		Id:             uint32(model.ID),
		SeriesId:       uint32(model.SeriesID),
		Name:           model.Name,
		PointSystemId:  uint32(model.PointSystemID),
		HasTeams:       model.HasTeams,
		NumRaces:       model.NumRaces,
		NumGrids:       model.NumGrids,
		IsTeamBased:    model.IsTeamBased,
		IsMulticlass:   model.IsMulticlass,
		TeamPointsTopN: model.TeamPointsTopN.GetOrZero(),
		SkipEvents:     model.SkipEvents,
		Status:         model.Status,
		StartsAt:       startsAt,
		EndsAt:         endsAt,
	}
}

// RacingSimsToSimulations converts RacingSim models to Simulation messages.
//
//nolint:lll // readability
func (s *ConvService) RacingSimsToSimulations(items []*models.RacingSim) []*commonv1.Simulation {
	if len(items) == 0 {
		return []*commonv1.Simulation{}
	}

	out := make([]*commonv1.Simulation, 0, len(items))
	for _, item := range items {
		converted := s.RacingSimToSimulation(item)
		if converted != nil {
			out = append(out, converted)
		}
	}

	return out
}

// TrackToTrack converts a Track model to a Track message.
func (s *ConvService) TrackToTrack(model *models.Track) *commonv1.Track {
	if model == nil {
		return nil
	}

	return &commonv1.Track{
		Id:         uint32(model.ID),
		Name:       model.Name,
		Country:    model.Country.GetOr(""),
		Latitude:   model.Latitude.GetOr(decimal.Zero).InexactFloat64(),
		Longitude:  model.Longitude.GetOr(decimal.Zero).InexactFloat64(),
		WebsiteUrl: model.WebsiteURL.GetOr(""),
	}
}

// TrackLayoutToTrackLayout converts a TrackLayout model to a TrackLayout message.
//
//nolint:lll // readability
func (s *ConvService) TrackLayoutToTrackLayout(model *models.TrackLayout) *commonv1.TrackLayout {
	if model == nil {
		return nil
	}

	return &commonv1.TrackLayout{
		Id:             uint32(model.ID),
		TrackId:        uint32(model.TrackID),
		Name:           model.Name,
		LengthMeters:   model.LengthMeters.GetOr(0),
		LayoutImageUrl: model.LayoutImageURL.GetOr(""),
	}
}

//nolint:whitespace // editor/linter issue
func (s *ConvService) SimulationTrackAliasToProto(
	items []*models.SimulationTrackLayoutAlias,
) []*commonv1.SimulationAliases {
	if len(items) == 0 {
		return nil
	}

	grouped := lo.GroupBy(items, func(item *models.SimulationTrackLayoutAlias) int32 {
		return item.SimulationID
	})

	simulationIDs := make([]int32, 0, len(grouped))
	for simulationID := range grouped {
		simulationIDs = append(simulationIDs, simulationID)
	}
	sort.Slice(simulationIDs, func(i, j int) bool {
		return simulationIDs[i] < simulationIDs[j]
	})

	aliases := make([]*commonv1.SimulationAliases, 0, len(grouped))
	for _, simulationID := range simulationIDs {
		group := grouped[simulationID]
		groupAliases := make([]string, 0, len(group))
		for _, item := range group {
			groupAliases = append(groupAliases, item.ExternalName)
		}
		sort.Strings(groupAliases)
		aliases = append(aliases, &commonv1.SimulationAliases{
			SimulationId: uint32(simulationID),
			Identifiers:  groupAliases,
		})
	}
	return aliases
}

//nolint:whitespace // editor/linter issue
func (s *ConvService) SimulationCarAliasToProto(
	items []*models.SimulationCarAlias,
) []*commonv1.SimulationAliases {
	if len(items) == 0 {
		return nil
	}

	grouped := lo.GroupBy(items, func(item *models.SimulationCarAlias) int32 {
		return item.SimulationID
	})

	simulationIDs := make([]int32, 0, len(grouped))
	for simulationID := range grouped {
		simulationIDs = append(simulationIDs, simulationID)
	}
	sort.Slice(simulationIDs, func(i, j int) bool {
		return simulationIDs[i] < simulationIDs[j]
	})

	aliases := make([]*commonv1.SimulationAliases, 0, len(grouped))
	for _, simulationID := range simulationIDs {
		group := grouped[simulationID]
		groupAliases := make([]string, 0, len(group))
		for _, item := range group {
			groupAliases = append(groupAliases, item.ExternalName)
		}
		sort.Strings(groupAliases)
		aliases = append(aliases, &commonv1.SimulationAliases{
			SimulationId: uint32(simulationID),
			Identifiers:  groupAliases,
		})
	}
	return aliases
}

// CarManufacturerToCarManufacturer converts a CarManufacturer model to a
// CarManufacturer message.
//
//nolint:whitespace // editor/linter issue
func (s *ConvService) CarManufacturerToCarManufacturer(
	model *models.CarManufacturer,
) *commonv1.CarManufacturer {
	if model == nil {
		return nil
	}

	return &commonv1.CarManufacturer{
		Id:   uint32(model.ID),
		Name: model.Name,
	}
}

// CarModelToCarModel converts a CarModel model to a CarModel message.
//

func (s *ConvService) CarModelToCarModel(model *models.CarModel) *commonv1.CarModel {
	if model == nil {
		return nil
	}

	return &commonv1.CarModel{
		Id:             uint32(model.ID),
		ManufacturerId: uint32(model.ManufacturerID),
		Name:           model.Name,
	}
}

// CarModelVariantToCarModelVariant converts a CarModelVariant model
// to a CarModelVariant message.
//
//nolint:whitespace // editor/linter issue
func (s *ConvService) CarModelVariantToCarModelVariant(
	model *models.CarModelVariant,
) *commonv1.CarModelVariant {
	if model == nil {
		return nil
	}

	return &commonv1.CarModelVariant{
		Id:      uint32(model.ID),
		ModelId: uint32(model.CarModelID),
		Name:    model.Name,
	}
}

// CarClassToCarClass converts a CarClass model to a CarClass message.
func (s *ConvService) CarClassToCarClass(model *models.CarClass) *commonv1.CarClass {
	if model == nil {
		return nil
	}

	return &commonv1.CarClass{
		Id:   uint32(model.ID),
		Name: model.Name,
	}
}

// DriverToDriver converts a Driver model to a Driver message.
func (s *ConvService) DriverToDriver(model *models.Driver) *commonv1.Driver {
	if model == nil {
		return nil
	}

	return &commonv1.Driver{
		Id:         uint32(model.ID),
		ExternalId: model.ExternalID,
		Name:       model.Name,
		IsActive:   model.IsActive,
	}
}

// SeasonDriverToSeasonDriver converts a SeasonDriver model to a SeasonDriver
// message.
//
//nolint:whitespace // editor/linter issue
func (s *ConvService) SeasonDriverToSeasonDriver(
	model *models.SeasonDriver,
) *commonv1.SeasonDriver {
	if model == nil {
		return nil
	}

	seasonDriver := &commonv1.SeasonDriver{
		Id:                uint32(model.ID),
		DriverId:          uint32(model.DriverID),
		SeasonId:          uint32(model.SeasonID),
		CarModelVariantId: uint32(model.CarModelVariantID),
		CarNumber:         model.CarNumber,
		IsGuestDriver:     model.IsGuestStarter,
		IsRookieDriver:    model.IsRookie,
		JoinedAt:          timestamppb.New(model.JoinedAt),
	}

	if value := model.LeftAt.Ptr(); value != nil {
		seasonDriver.LeftAt = timestamppb.New(*value)
	}

	return seasonDriver
}

// TeamToTeam converts a Team model to a Team message.
func (s *ConvService) TeamToTeam(model *models.Team) *commonv1.Team {
	if model == nil {
		return nil
	}

	team := &commonv1.Team{
		Id:       uint32(model.ID),
		SeasonId: uint32(model.SeasonID),
		Name:     model.Name,
		IsActive: model.IsActive,
		JoinedAt: timestamppb.New(model.JoinedAt),
	}
	if value := model.LeftAt.Ptr(); value != nil {
		team.LeftAt = timestamppb.New(*value)
	}
	if value := model.CarModelVariantID.Ptr(); value != nil {
		team.CarModelVariantId = uint32(*value)
	}
	if value := model.CarNumber.Ptr(); value != nil {
		team.CarNumber = *value
	}

	return team
}

// EventToEvent converts an Event model to an Event message.
//
//nolint:funlen // many fields to convert and validate
func (s *ConvService) EventToEvent(model *models.Event) *commonv1.Event {
	if model == nil {
		return nil
	}

	event := &commonv1.Event{
		Id:            uint32(model.ID),
		SeasonId:      uint32(model.SeasonID),
		TrackLayoutId: uint32(model.TrackLayoutID),
		Name:          model.Name,
		EventDate:     timestamppb.New(model.EventDate),
		PointSystemId: uint32(model.PointSystemID),
	}

	status := model.Status
	if !isKnownEventStatus(status) {
		s.logger.Warn(
			"unknown event status, mapping to UNSPECIFIED",
			log.String("status", model.Status),
			log.Int32("event_id", model.ID),
		)
		status = ""
	}
	if err := SetProtoFieldStringOrEnum(
		event.ProtoReflect(), "status", status,
	); err != nil {
		s.logger.Warn(
			"unknown event status, mapping to UNSPECIFIED",
			log.String("status", status),
			log.Int32("event_id", model.ID),
			log.ErrorField(err),
		)
	}

	processingState := model.ProcessingState
	if !isKnownEventProcessingState(processingState) {
		s.logger.Warn(
			"unknown event processing_state, mapping to UNSPECIFIED",
			log.String("processing_state", model.ProcessingState),
			log.Int32("event_id", model.ID),
		)
		processingState = ""
	}
	if err := SetProtoFieldStringOrEnum(
		event.ProtoReflect(),
		"processing_state",
		processingState,
	); err != nil {
		s.logger.Warn(
			"unknown event processing_state, mapping to UNSPECIFIED",
			log.String("processing_state", processingState),
			log.Int32("event_id", model.ID),
			log.ErrorField(err),
		)
	}

	return event
}

func isKnownEventStatus(status string) bool {
	switch status {
	case EventStatusScheduled, EventStatusCompleted, EventStatusCancelled:
		return true
	default:
		return false
	}
}

func isKnownEventProcessingState(processingState string) bool {
	switch processingState {
	case EventProcessingStateDraft,
		EventProcessingStateRawImported,
		EventProcessingStatePreprocessed,
		EventProcessingStateDriverEntriesComputed,
		EventProcessingStateTeamEntriesComputed,
		EventProcessingStateFinalized:
		return true
	default:
		return false
	}
}

// ResultEntryToResultEntry converts a ResultEntry model to a ResultEntry message.
//
//nolint:lll,funlen // readability
func (s *ConvService) ResultEntryToResultEntry(model *models.ResultEntry) *commonv1.ResultEntry {
	if model == nil {
		return nil
	}

	entry := &commonv1.ResultEntry{
		Id:                uint32(model.ID),
		RaceGridId:        uint32(model.RaceGridID),
		DriverId:          uint32(model.DriverID.GetOr(0)),
		TeamId:            uint32(model.TeamID.GetOr(0)),
		CarModelVariantId: uint32(model.CarModelVariantID.GetOr(0)),
		CarClassId:        uint32(model.CarClassID.GetOr(0)),
		CarNumber:         model.CarNumber.GetOr(""),
		StartingPosition:  model.StartPosition.GetOr(0),
		FinishingPosition: model.FinishPosition,
		CompletedLaps:     model.LapsCompleted,
		QualiTimeMs:       model.QualiLapTimeMS.GetOr(0),
		FastestLapTimeMs:  model.FastestLapTimeMS.GetOr(0),
		TotalTimeMs:       model.TotalTimeMS.GetOr(0),
		Incidents:         model.Incidents.GetOr(0),
		Offtracks:         model.Offtracks,
		AdminNotes:        model.AdminNotes.GetOr(""),
		RawDriverName:     model.RawDriverName.GetOr(""),
		RawTeamName:       model.RawTeamName.GetOr(""),
		RawCarName:        model.RawCarName.GetOr(""),
		IsGuestDriver:     model.IsGuestStarter,
	}

	switch model.State {
	case ResultStateNormal:
		entry.State = commonv1.ResultEntryState_RESULT_ENTRY_STATE_NORMAL
	case ResultStateDQ:
		entry.State = commonv1.ResultEntryState_RESULT_ENTRY_STATE_DQ
	case ResultStateMappingError:
		entry.State = commonv1.ResultEntryState_RESULT_ENTRY_STATE_MAPPING_ERROR
	case ResultStateIgnore:
		entry.State = commonv1.ResultEntryState_RESULT_ENTRY_STATE_IGNORE
	default:
		entry.State = commonv1.ResultEntryState_RESULT_ENTRY_STATE_UNSPECIFIED
	}

	switch model.SimulationState {
	case ResultSimulationStateFinished:
		entry.SimulationState = commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_FINISHED
	case ResultSimulationStateDNF:
		entry.SimulationState = commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_DNF
	case ResultSimulationStateDQ:
		entry.SimulationState = commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_DQ
	case ResultSimulationStateDNS:
		entry.SimulationState = commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_DNS
	default:
		entry.SimulationState = commonv1.ResultEntrySimulationState_RESULT_ENTRY_SIMULATION_STATE_UNSPECIFIED
	}

	return entry
}

// RaceToRace converts a Race model to a Race message.
// Unknown session_type strings map to UNSPECIFIED and emit a warning log.
func (s *ConvService) RaceToRace(model *models.Race) *commonv1.Race {
	if model == nil {
		return nil
	}

	var sessionType commonv1.RaceSessionType
	switch model.SessionType {
	case RaceSessionTypeQualifying:
		sessionType = commonv1.RaceSessionType_RACE_SESSION_TYPE_QUALIFYING
	case RaceSessionTypeHeat:
		sessionType = commonv1.RaceSessionType_RACE_SESSION_TYPE_HEAT
	case RaceSessionTypeRace:
		sessionType = commonv1.RaceSessionType_RACE_SESSION_TYPE_RACE
	default:
		s.logger.Warn(
			"unknown race session_type, mapping to UNSPECIFIED",
			log.String("session_type", model.SessionType),
			log.Int32("race_id", model.ID),
		)
		sessionType = commonv1.RaceSessionType_RACE_SESSION_TYPE_UNSPECIFIED
	}

	return &commonv1.Race{
		Id:          uint32(model.ID),
		EventId:     uint32(model.EventID),
		Name:        model.Name,
		SessionType: sessionType,
		SequenceNo:  model.SequenceNo,
	}
}

// RaceGridToRaceGrid converts a RaceGrid model to a RaceGrid message.
// Unknown session_type strings map to UNSPECIFIED and emit a warning log.
func (s *ConvService) RaceGridToRaceGrid(model *models.RaceGrid) *commonv1.RaceGrid {
	if model == nil {
		return nil
	}

	var sessionType commonv1.RaceSessionType
	switch model.SessionType {
	case RaceSessionTypeQualifying:
		sessionType = commonv1.RaceSessionType_RACE_SESSION_TYPE_QUALIFYING
	case RaceSessionTypeHeat:
		sessionType = commonv1.RaceSessionType_RACE_SESSION_TYPE_HEAT
	case RaceSessionTypeRace:
		sessionType = commonv1.RaceSessionType_RACE_SESSION_TYPE_RACE
	default:
		s.logger.Warn(
			"unknown race grid session_type, mapping to UNSPECIFIED",
			log.String("session_type", model.SessionType),
			log.Int32("race_grid_id", model.ID),
		)
		sessionType = commonv1.RaceSessionType_RACE_SESSION_TYPE_UNSPECIFIED
	}

	return &commonv1.RaceGrid{
		Id:          uint32(model.ID),
		RaceId:      uint32(model.RaceID),
		Name:        model.Name,
		SessionType: sessionType,
		SequenceNo:  model.SequenceNo,
	}
}

// ToConnectError wraps err into a connect error with the code from
// MapErrorToRPCCode. The error message is sent to the client and err is kept
// as cause for errors.Is/errors.As on the server side.
func (s *ConvService) ToConnectError(err error) *connect.Error {
	return connect.NewError(s.MapErrorToRPCCode(err), err.Error()).WithCause(err)
}

//nolint:gocyclo,funlen,lll // many different error types to check for
func (s *ConvService) MapErrorToRPCCode(err error) connect.Code {
	// Map specific error types to gRPC codes here.
	if errors.Is(err, repoerrors.ErrNotFound) {
		return connect.CodeNotFound
	}
	if errors.Is(dberrors.RacingSimErrors.ErrUniqueRacingSimsNameUnique, err) {
		return connect.CodeAlreadyExists
	}
	if errors.Is(dberrors.SeriesErrors.ErrUniqueSeriesSimulationIdNameUnique, err) {
		return connect.CodeAlreadyExists
	}
	if errors.Is(dberrors.PointSystemErrors.ErrUniquePointSystemsNameUnique, err) {
		return connect.CodeAlreadyExists
	}
	if errors.Is(dberrors.CarManufacturerErrors.ErrUniqueCarManufacturersNameUnique, err) {
		return connect.CodeAlreadyExists
	}

	if errors.Is(dberrors.CarModelErrors.ErrUniqueCarModelsManufacturerIdNameUnique, err) {
		return connect.CodeAlreadyExists
	}
	if errors.Is(
		dberrors.CarModelVariantErrors.ErrUniqueCarModelVariantsCarModelIdNameUnique,
		err,
	) {

		return connect.CodeAlreadyExists
	}
	if errors.Is(dberrors.CarClassErrors.ErrUniqueCarClassesNameUnique, err) {
		return connect.CodeAlreadyExists
	}
	if errors.Is(
		dberrors.CarClassesToCarModelErrors.ErrUniqueCarClassesToCarModelsCarClassIdCarModelVariantIdUni,
		err,
	) {

		return connect.CodeAlreadyExists
	}
	if errors.Is(dberrors.TrackErrors.ErrUniqueTracksNameUnique, err) {
		return connect.CodeAlreadyExists
	}
	if errors.Is(dberrors.TrackLayoutErrors.ErrUniqueTrackLayoutsTrackIdNameUnique, err) {
		return connect.CodeAlreadyExists
	}
	if errors.Is(dberrors.SeasonErrors.ErrUniqueSeasonsSeriesIdNameUnique, err) {
		return connect.CodeAlreadyExists
	}
	if errors.Is(dberrors.EventErrors.ErrUniqueEventsSeasonIdNameUnique, err) {
		return connect.CodeAlreadyExists
	}
	if errors.Is(dberrors.DriverErrors.ErrUniqueDriversExternalIdUnique, err) {
		return connect.CodeAlreadyExists
	}

	if errors.Is(dberrors.RaceErrors.ErrUniqueRacesEventIdNameUnique, err) {
		return connect.CodeAlreadyExists
	}
	if errors.Is(dberrors.RaceErrors.ErrUniqueRacesEventIdSequenceNoUnique, err) {
		return connect.CodeAlreadyExists
	}
	//nolint:staticcheck // by design
	if errors.Is(dberrors.ErrUniqueResultEntriesRaceIDDriverIDUnique, err) {
		return connect.CodeAlreadyExists
	}

	// If we haven't mapped the error to a specific gRPC code,
	// return Internal for all errors.
	return connect.CodeInternal
}
