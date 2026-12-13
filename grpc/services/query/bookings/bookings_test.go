package bookings

import (
	"testing"

	commonv1 "buf.build/gen/go/srlmgr/api/protocolbuffers/go/backend/common/v1"

	"github.com/srlmgr/backend/db/models"
	mytypes "github.com/srlmgr/backend/db/mytypes"
)

func TestBookingEntryToProtoMapsOfftracksExceededSource(t *testing.T) {
	t.Parallel()

	entry := bookingEntryToProto(&models.BookingEntry{
		SourceType: mytypes.SourceType("offtracks_exceeded"),
	})
	got := entry.GetSourceType()
	want := commonv1.BookingSourceType_BOOKING_SOURCE_TYPE_OFFTRACKS_EXCEEDED
	if got != want {
		t.Fatalf("source type = %v, want %v", got, want)
	}
}

func TestBookingEntryToProtoMapsLegacySources(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		sourceType mytypes.SourceType
		want       commonv1.BookingSourceType
	}{
		{
			name:       "legacy points",
			sourceType: "legacy_points",
			want:       commonv1.BookingSourceType_BOOKING_SOURCE_TYPE_LEGACY_POINTS,
		},
		{
			name:       "legacy bonus points",
			sourceType: "legacy_bonus_points",
			want:       commonv1.BookingSourceType_BOOKING_SOURCE_TYPE_LEGACY_BONUS_POINTS,
		},
		{
			name:       "legacy penalty points",
			sourceType: "legacy_penalty_points",
			want:       commonv1.BookingSourceType_BOOKING_SOURCE_TYPE_LEGACY_PENALTY_POINTS,
		},
		{
			name:       "finished race",
			sourceType: "finished_race",
			want:       commonv1.BookingSourceType_BOOKING_SOURCE_TYPE_FINISHED_RACE,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entry := bookingEntryToProto(&models.BookingEntry{SourceType: tt.sourceType})
			if got := entry.GetSourceType(); got != tt.want {
				t.Fatalf("source type = %v, want %v", got, tt.want)
			}
		})
	}
}
