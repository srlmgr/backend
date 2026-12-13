BEGIN;

ALTER TABLE booking_entries
    DROP CONSTRAINT booking_entries_source_type_check;

UPDATE booking_entries
    SET source_type = 'finish_pos'
    WHERE source_type = 'finished_race';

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
