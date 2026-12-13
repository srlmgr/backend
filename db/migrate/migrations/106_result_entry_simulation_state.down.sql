-- Remove simulation state from result entries, issue #276.
BEGIN;

ALTER TABLE result_entries
    DROP COLUMN simulation_state;

COMMIT;
