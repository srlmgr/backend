-- Remove legacy booking source types.
BEGIN;

ALTER TABLE booking_entries
    DROP CONSTRAINT booking_entries_source_type_check;

UPDATE booking_entries
    SET source_type = 'finish_pos'
    WHERE source_type = 'legacy_points';

UPDATE booking_entries
    SET source_type = 'qualification_pos'
    WHERE source_type = 'legacy_bonus_points';

UPDATE booking_entries
    SET source_type = 'steward_penalty'
    WHERE source_type = 'legacy_penalty_points';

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
        'team_contribution'
    ));

COMMIT;
