-- Add legacy booking source types.
BEGIN;

ALTER TABLE booking_entries
    DROP CONSTRAINT booking_entries_source_type_check;

ALTER TABLE booking_entries
    ADD CONSTRAINT booking_entries_source_type_check
    CHECK (source_type IN (
        'finish_pos',
        'fastest_lap',
        'least_incidents',
        'incidents_exceeded',
        'offtracks_exceeded',
        'qualification_pos',
        'top_n_finishers',
        'manual_adjustment',
        'steward_penalty',
        'team_contribution',
        'legacy_points',
        'legacy_bonus_points',
        'legacy_penalty_points'
    ));

COMMIT;
