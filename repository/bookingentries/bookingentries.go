// Package bookingentries provides repositories for the booking_entries migration group.
//
//nolint:lll,whitespace,dupl // repository implementations can be verbose
package bookingentries

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stephenafamo/bob"
	"github.com/stephenafamo/bob/dialect/psql"
	"github.com/stephenafamo/bob/dialect/psql/dialect"
	"github.com/stephenafamo/bob/dialect/psql/dm"
	"github.com/stephenafamo/bob/dialect/psql/sm"
	"github.com/stephenafamo/bob/dialect/psql/um"

	"github.com/srlmgr/backend/db/models"
	"github.com/srlmgr/backend/repository/pgbob"
	"github.com/srlmgr/backend/repository/repoerrors"
)

// Repository defines persistence operations for BookingEntry entities.
type Repository interface {
	LoadByID(ctx context.Context, id int32) (*models.BookingEntry, error)
	LoadBySeasonID(ctx context.Context, seasonID int32) ([]*models.BookingEntry, error)
	LoadLegacyEventIDs(ctx context.Context, seasonID *int32) ([]int32, error)
	LoadByEventID(ctx context.Context, eventID int32) ([]*models.BookingEntry, error)
	LoadByRaceGridID(ctx context.Context, raceGridID int32) ([]*models.BookingEntry, error)
	LoadByEventIDAndSourceType(
		ctx context.Context,
		eventID int32,
		sourceType string,
	) ([]*models.BookingEntry, error)
	LoadByRaceID(ctx context.Context, raceID int32) ([]*models.BookingEntry, error)
	DeleteByID(ctx context.Context, id int32) error
	DeleteByTeamID(ctx context.Context, teamID int32) (int64, error)
	DeleteNonManualByEvent(ctx context.Context, eventID int32) error
	DeleteTeamContributionsByEvent(
		ctx context.Context,
		eventID int32,
	) (int64, error)
	Create(ctx context.Context, input *models.BookingEntrySetter) (*models.BookingEntry, error)
	CreateMany(
		ctx context.Context,
		input []*models.BookingEntrySetter,
	) ([]*models.BookingEntry, error)
	Update(
		ctx context.Context,
		id int32,
		input *models.BookingEntrySetter,
	) (*models.BookingEntry, error)

	CleanupByEventID(ctx context.Context, eventID int32, includeManuals bool) error
	CleanupByRaceIDs(ctx context.Context, raceIDs []int32, includeManuals bool) error
	CleanupByGridIDs(ctx context.Context, gridIDs []int32, includeManuals bool) error
}

type bookingEntriesRepository struct{ exec *pgbob.Executor }

// New returns a postgres-backed Repository.
func New(pool *pgxpool.Pool) Repository {
	return &bookingEntriesRepository{exec: pgbob.New(pool)}
}

func (r *bookingEntriesRepository) LoadByID(
	ctx context.Context,
	id int32,
) (*models.BookingEntry, error) {
	entity, err := models.BookingEntries.Query(sm.Where(models.BookingEntries.Columns.ID.EQ(psql.Arg(id)))).
		One(ctx, r.getExecutor(ctx))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("booking entry %d: %w", id, repoerrors.ErrNotFound)
	}
	return entity, err
}

func (r *bookingEntriesRepository) DeleteByID(ctx context.Context, id int32) error {
	_, err := models.BookingEntries.Delete(dm.Where(models.BookingEntries.Columns.ID.EQ(psql.Arg(id)))).
		Exec(ctx, r.getExecutor(ctx))
	return err
}

func (r *bookingEntriesRepository) DeleteByTeamID(
	ctx context.Context,
	teamID int32,
) (int64, error) {
	res, err := models.BookingEntries.Delete(dm.Where(models.BookingEntries.Columns.TeamID.EQ(psql.Arg(teamID)))).
		Exec(ctx, r.getExecutor(ctx))
	if err != nil {
		return 0, err
	}
	return res, nil
}

func (r *bookingEntriesRepository) Create(
	ctx context.Context,
	input *models.BookingEntrySetter,
) (*models.BookingEntry, error) {
	return models.BookingEntries.Insert(input).One(ctx, r.getExecutor(ctx))
}

func (r *bookingEntriesRepository) CreateMany(
	ctx context.Context,
	input []*models.BookingEntrySetter,
) ([]*models.BookingEntry, error) {
	return models.BookingEntries.Insert(bob.ToMods(input...)).All(ctx, r.getExecutor(ctx))
}

func (r *bookingEntriesRepository) Update(
	ctx context.Context,
	id int32,
	input *models.BookingEntrySetter,
) (*models.BookingEntry, error) {
	entity, err := models.BookingEntries.Update(
		input.UpdateMod(),
		um.Where(models.BookingEntries.Columns.ID.EQ(psql.Arg(id))),
	).One(ctx, r.getExecutor(ctx))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("booking entry %d: %w", id, repoerrors.ErrNotFound)
	}
	return entity, err
}

func (r *bookingEntriesRepository) LoadByEventID(
	ctx context.Context,
	eventID int32,
) ([]*models.BookingEntry, error) {
	return models.BookingEntries.Query(
		sm.Where(models.BookingEntries.Columns.EventID.EQ(psql.Arg(eventID))),
	).All(ctx, r.getExecutor(ctx))
}

func (r *bookingEntriesRepository) LoadBySeasonID(
	ctx context.Context,
	seasonID int32,
) ([]*models.BookingEntry, error) {
	return models.BookingEntries.Query(
		models.SelectJoins.BookingEntries.InnerJoin.Event,
		models.SelectWhere.Events.SeasonID.EQ(seasonID),
	).All(ctx, r.getExecutor(ctx))
}

func (r *bookingEntriesRepository) LoadLegacyEventIDs(
	ctx context.Context,
	seasonID *int32,
) ([]int32, error) {
	legacySourceTypes := []string{
		"legacy_points",
		"legacy_bonus_points",
		"legacy_penalty_points",
	}
	mods := []bob.Mod[*dialect.SelectQuery]{
		sm.Where(
			models.BookingEntries.Columns.SourceType.EQ(
				psql.F("ANY", psql.Arg(legacySourceTypes)),
			),
		),
	}
	if seasonID != nil {
		mods = append(mods,
			models.SelectJoins.BookingEntries.InnerJoin.Event,
			models.SelectWhere.Events.SeasonID.EQ(*seasonID),
		)
	}

	bookings, err := models.BookingEntries.Query(mods...).All(
		ctx,
		r.getExecutor(ctx),
	)
	if err != nil {
		return nil, err
	}

	eventIDs := make(map[int32]struct{}, len(bookings))
	for _, booking := range bookings {
		if booking != nil && booking.EventID != 0 {
			eventIDs[booking.EventID] = struct{}{}
		}
	}

	result := make([]int32, 0, len(eventIDs))
	for eventID := range eventIDs {
		result = append(result, eventID)
	}
	slices.Sort(result)
	return result, nil
}

func (r *bookingEntriesRepository) LoadByEventIDAndSourceType(
	ctx context.Context,
	eventID int32,
	sourceType string,
) ([]*models.BookingEntry, error) {
	return models.BookingEntries.Query(
		sm.Where(
			models.BookingEntries.Columns.EventID.EQ(psql.Arg(eventID)),
		),
		sm.Where(
			models.BookingEntries.Columns.SourceType.EQ(psql.Arg(sourceType)),
		),
	).All(ctx, r.getExecutor(ctx))
}

func (r *bookingEntriesRepository) LoadByRaceID(
	ctx context.Context,
	raceID int32,
) ([]*models.BookingEntry, error) {
	return models.BookingEntries.Query(
		sm.Where(models.BookingEntries.Columns.RaceID.EQ(psql.Arg(raceID))),
	).All(ctx, r.getExecutor(ctx))
}

func (r *bookingEntriesRepository) LoadByRaceGridID(
	ctx context.Context,
	raceGridID int32,
) ([]*models.BookingEntry, error) {
	return models.BookingEntries.Query(
		sm.Where(models.BookingEntries.Columns.RaceGridID.EQ(psql.Arg(raceGridID))),
	).All(ctx, r.getExecutor(ctx))
}

func (r *bookingEntriesRepository) DeleteNonManualByEvent(
	ctx context.Context,
	eventID int32,
) error {
	_, err := models.BookingEntries.Delete(
		dm.Where(models.BookingEntries.Columns.EventID.EQ(psql.Arg(eventID))),
		dm.Where(models.BookingEntries.Columns.IsManual.EQ(psql.Arg(false))),
	).Exec(ctx, r.getExecutor(ctx))
	return err
}

func (r *bookingEntriesRepository) DeleteTeamContributionsByEvent(
	ctx context.Context,
	eventID int32,
) (int64, error) {
	result, err := models.BookingEntries.Delete(
		dm.Where(models.BookingEntries.Columns.EventID.EQ(psql.Arg(eventID))),
		dm.Where(models.BookingEntries.Columns.TargetType.EQ(psql.Arg("team"))),
		dm.Where(models.BookingEntries.Columns.SourceType.EQ(psql.Arg("team_contribution"))),
		dm.Where(models.BookingEntries.Columns.IsManual.EQ(psql.Arg(false))),
	).Exec(ctx, r.getExecutor(ctx))
	if err != nil {
		return 0, err
	}
	return result, nil
}

func (r *bookingEntriesRepository) CleanupByEventID(
	ctx context.Context,
	eventID int32,
	includeManuals bool,
) error {
	deleteMods := []bob.Mod[*dialect.DeleteQuery]{
		dm.Where(models.BookingEntries.Columns.EventID.EQ(psql.Arg(eventID))),
	}

	if !includeManuals {
		deleteMods = append(deleteMods,
			dm.Where(models.BookingEntries.Columns.IsManual.EQ(psql.Arg(false))))
	}
	query := models.BookingEntries.Delete(
		deleteMods...,
	)

	_, err := query.Exec(ctx, r.getExecutor(ctx))
	return err
}

func (r *bookingEntriesRepository) CleanupByRaceIDs(
	ctx context.Context,
	raceIDs []int32,
	includeManuals bool,
) error {
	deleteMods := []bob.Mod[*dialect.DeleteQuery]{
		dm.Where(models.BookingEntries.Columns.RaceID.EQ(psql.F("ANY", psql.Arg(raceIDs)))),
	}

	if !includeManuals {
		deleteMods = append(deleteMods,
			dm.Where(models.BookingEntries.Columns.IsManual.EQ(psql.Arg(false))))
	}
	query := models.BookingEntries.Delete(
		deleteMods...,
	)

	_, err := query.Exec(ctx, r.getExecutor(ctx))
	return err
}

func (r *bookingEntriesRepository) CleanupByGridIDs(
	ctx context.Context,
	gridIDs []int32,
	includeManuals bool,
) error {
	deleteMods := []bob.Mod[*dialect.DeleteQuery]{
		dm.Where(models.BookingEntries.Columns.RaceGridID.EQ(psql.F("ANY", psql.Arg(gridIDs)))),
	}

	if !includeManuals {
		deleteMods = append(deleteMods,
			dm.Where(models.BookingEntries.Columns.IsManual.EQ(psql.Arg(false))))
	}
	query := models.BookingEntries.Delete(
		deleteMods...,
	)

	_, err := query.Exec(ctx, r.getExecutor(ctx))
	return err
}

func (r *bookingEntriesRepository) getExecutor(ctx context.Context) bob.Executor {
	if executor := pgbob.FromContext(ctx); executor != nil {
		return executor
	}
	return r.exec
}
