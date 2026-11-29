package model

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	dbModels "github.com/srlmgr/backend/db/models"
	"github.com/srlmgr/backend/service"
)

type (
	// contains common data for an entry in tables. templates uses these data
	Entry struct {
		ID       int32 // driverID or teamID
		CarNum   string
		Name     string
		Rookie   bool
		CarName  string
		CarClass string
	}
	CarClass struct {
		ID   int
		Name string
	}
	Event struct {
		ID   int
		Name string
		Date time.Time
	}
	SeriesContainer struct {
		Serieses []*Series
	}
	Series struct {
		ID   int
		Name string
	}
	SeasonsContainer struct {
		SeriesContainer *SeriesContainer
		Seasons         []*Season
	}
	Season struct {
		ID   int
		Name string
	}

	SeasonStandingsContainer struct {
		SeasonsContainer *SeasonsContainer
		ServiceData      service.StandingsContainer
		CarClasses       []*CarClass
		PrimaryLookup    map[int32]*Entry
		SecondaryLookup  map[int32]*Entry
		Events           []*Event
		NavData          SeasonNav
	}
	Participant interface {
		CarNumber() string
		Name() string
		CarClass() string
		CarName() string
	}
	SeasonParticipantsContainer struct {
		SeasonsContainer      *SeasonsContainer
		Season                *dbModels.Season
		Drivers               []*dbModels.SeasonDriver
		Teams                 []*dbModels.Team
		PrimaryParticipants   []Participant
		SecondaryParticipants []Participant

		NavData SeasonNav
	}
	SeasonResultsOverviewContainer struct {
		SeasonsContainer      *SeasonsContainer
		ServiceData           *service.SummaryContainer
		PrimaryLookup         map[int32]*Entry
		SecondaryLookup       map[int32]*Entry
		Events                []*Event
		CarClasses            []*CarClass
		PrimaryMatrixLookup   map[IDTuple]int
		SecondaryMatrixLookup map[IDTuple]int
		PrimarySkippedLookup  map[IDTuple]bool
		NavData               SeasonNav
	}
)

// lookup helper
type (
	IDTuple struct {
		ReferenceID int
		// SubID can be eventID, raceID, or other depending on context
		SubID int // find better name
	}
)

// Definitions used for navigation
type (
	ViewType    string
	SubViewType string
	PathContext struct {
		ContextPath string
		ExternalURL string
	}
	CommonNav interface {
		ExternalURL() string // no ending slash, e.g. "https://srlmgr.com"
		ContextPath() string // includes leading slash, e.g. "/vrdb"
		QueryParam() url.Values
		// full path (including ExternalURL and ContextPath)
		// may be used in templ when endpoint stays the same and query param changes
		// (for example: switch between car classes)
		CurrentPath() string
		NavValues() CurrentNavValues
	}

	// contains the current navigation values for a specific request
	// is used by templates to decide the active navigation elements
	CurrentNavValues interface {
		SeriesID() int
		SeasonID() int
		CarClassID() int
		EventID() int
		View() ViewType
		SubView() SubViewType
	}
	SeasonNav interface {
		CommonNav
		Seasons() []*Season
		Season() *dbModels.Season
		CarClasses() []*CarClass
		SeriesContainer() *SeriesContainer
	}
	SeasonNavParam interface {
		NavParam() SeasonNav
	}
)

const (
	ViewPrimary           ViewType    = "prim"
	ViewSecondary         ViewType    = "sec"
	ViewParticipants      ViewType    = "participants"
	ViewPrimaryOverview   ViewType    = "primOverview"
	ViewSecondaryOverview ViewType    = "secOverview"
	ViewDummy             ViewType    = "dummy"
	SubViewPrimRookies    SubViewType = "primRookies"
	SubViewPrimNoSkip     SubViewType = "primNoSkip"
	SubViewPrimSkip       SubViewType = "primSkip"
)

func ParseViewType(raw string) ViewType {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "prim":
		return ViewPrimary
	case "sec":
		return ViewSecondary
	case "participants":
		return ViewParticipants
	case "primoverview":
		return ViewPrimaryOverview
	case "secoverview":
		return ViewSecondaryOverview
	default:
		return ViewType(raw)
	}
}

func ParseSubViewType(raw string) SubViewType {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "primrookies":
		return SubViewPrimRookies
	case "primnoskip":
		return SubViewPrimNoSkip
	case "primskip":
		return SubViewPrimSkip
	default:
		return SubViewType(raw)
	}
}

var (
	_ SeasonNavParam = (*SeasonParticipantsContainer)(nil)
	_ SeasonNavParam = (*SeasonResultsOverviewContainer)(nil)
	_ SeasonNavParam = (*SeasonStandingsContainer)(nil)
)

func (s *SeasonParticipantsContainer) NavParam() SeasonNav {
	return s.NavData
}

func (s *SeasonResultsOverviewContainer) NavParam() SeasonNav {
	return s.NavData
}

func (s *SeasonStandingsContainer) NavParam() SeasonNav {
	return s.NavData
}

func (s *SeasonStandingsContainer) ResolvePrimary(id int) *Entry {
	ret, ok := s.PrimaryLookup[int32(id)]
	if !ok {
		return &Entry{
			ID:       int32(id),
			Name:     fmt.Sprintf("Unknown referenceId %d", id),
			CarNum:   "n.a.",
			CarName:  "n.a.",
			CarClass: "n.a.",
		}
	}
	return ret
}

func (s *SeasonStandingsContainer) ResolveSecondary(id int) *Entry {
	ret, ok := s.SecondaryLookup[int32(id)]
	if !ok {
		return &Entry{
			ID:       int32(id),
			Name:     fmt.Sprintf("Unknown referenceid %d", id),
			CarNum:   "n.a.",
			CarName:  "n.a.",
			CarClass: "n.a.",
		}
	}
	return ret
}

//nolint:whitespace //editor/linter issue
func (s *SeasonStandingsContainer) FilterByClass(
	data []*service.Standing, classID int,
) []*service.Standing {
	var filtered []*service.Standing
	for _, s := range data {
		if s.CarClassID == classID {
			filtered = append(filtered, s)
		}
	}
	return filtered
}

func (s *SeasonResultsOverviewContainer) ResolvePrimary(id int) *Entry {
	ret, ok := s.PrimaryLookup[int32(id)]
	if !ok {
		return &Entry{
			ID:       int32(id),
			Name:     fmt.Sprintf("Unknown referenceId %d", id),
			CarNum:   "n.a.",
			CarName:  "n.a.",
			CarClass: "n.a.",
		}
	}
	return ret
}

func (s *SeasonResultsOverviewContainer) ResolveSecondary(id int) *Entry {
	ret, ok := s.SecondaryLookup[int32(id)]
	if !ok {
		return &Entry{
			ID:       int32(id),
			Name:     fmt.Sprintf("Unknown referenceId %d", id),
			CarNum:   "n.a.",
			CarName:  "n.a.",
			CarClass: "n.a.",
		}
	}
	return ret
}

func (s *SeasonResultsOverviewContainer) PrimaryMatrix(referenceID, eventID int) int {
	return s.PrimaryMatrixLookup[IDTuple{ReferenceID: referenceID, SubID: eventID}]
}

func (s *SeasonResultsOverviewContainer) SecondaryMatrix(referenceID, eventID int) int {
	return s.SecondaryMatrixLookup[IDTuple{ReferenceID: referenceID, SubID: eventID}]
}

//nolint:whitespace // editor/linter issue
func (s *SeasonResultsOverviewContainer) IsPrimarySkipped(
	referenceID, eventID int,
) bool {
	return s.PrimarySkippedLookup[IDTuple{
		ReferenceID: referenceID,
		SubID:       eventID,
	}]
}
