-- Add simulation state to result entries, issue #276.
BEGIN;

ALTER TABLE result_entries
    ADD COLUMN simulation_state text NOT NULL DEFAULT 'unspecified';

ALTER TABLE result_entries
    ADD CONSTRAINT result_entries_simulation_state_check
    CHECK (simulation_state IN ('unspecified', 'finished', 'dnf', 'dq', 'dns'));

COMMIT;
