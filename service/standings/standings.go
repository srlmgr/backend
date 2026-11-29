package standings

type (
	// SkipInfo describes event contributions excluded by the skip calculation.
	SkipInfo struct {
		TotalPoints int32
		Details     []SkipInfoDetails
	}
	// SkipInfoDetails describes one event contribution excluded by the skip calculation.
	SkipInfoDetails struct {
		EventID int32
		EventNo int32
		Points  int32
	}
	StandingData struct {
		Position       int32
		PrevPosition   int32
		TotalPoints    int32
		BonusPoints    int32
		PenaltyPoints  int32
		NumEvents      int32
		NumRaces       int32
		NumPenaltyFree int32
		NumWins        int32
		NumPodiums     int32
		NumTop5        int32
		NumTop10       int32
	}
)
