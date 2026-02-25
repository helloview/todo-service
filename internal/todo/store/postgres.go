package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"todo-service/internal/todo/model"
)

var (
	ErrNotFound = errors.New("not found")
)

const defaultTimezone = "America/New_York"

type PostgresStore struct {
	db *sql.DB
}

type ItemFilters struct {
	Status string
	Days   int
	Limit  int
	Offset int
}

func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	dsn := strings.TrimSpace(databaseURL)
	if dsn == "" {
		return nil, fmt.Errorf("database url is required")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(10 * time.Minute)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}

	store := &PostgresStore{db: db}
	if err := store.bootstrap(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *PostgresStore) Close() error {
	return s.db.Close()
}

func (s *PostgresStore) bootstrap(ctx context.Context) error {
	bootstrapSQL := []string{
		`CREATE EXTENSION IF NOT EXISTS pgcrypto`,
		`CREATE TABLE IF NOT EXISTS user_settings (
			user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			timezone text NOT NULL DEFAULT 'America/New_York',
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now()
		)`,
		`CREATE TABLE IF NOT EXISTS todo_items (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			title text NOT NULL,
			note text NOT NULL DEFAULT '',
			status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done')),
			priority smallint NOT NULL DEFAULT 0 CHECK (priority BETWEEN 0 AND 3),
			start_at timestamptz,
			due_at timestamptz,
			completed_at timestamptz,
			deleted_at timestamptz,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			CHECK (start_at IS NULL OR due_at IS NULL OR start_at <= due_at),
			CHECK (
				(status = 'open' AND completed_at IS NULL)
				OR
				(status = 'done' AND completed_at IS NOT NULL)
			)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_todo_items_user_active
		 ON todo_items(user_id, created_at DESC)
		 WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_todo_items_user_done_completed
		 ON todo_items(user_id, completed_at DESC)
		 WHERE deleted_at IS NULL AND status = 'done'`,
		`CREATE INDEX IF NOT EXISTS idx_todo_items_user_schedule
		 ON todo_items(user_id, start_at, due_at)
		 WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_todo_items_user_completed_at
		 ON todo_items(user_id, completed_at)
		 WHERE deleted_at IS NULL AND status = 'done' AND completed_at IS NOT NULL`,
		`CREATE OR REPLACE FUNCTION set_updated_at()
		 RETURNS TRIGGER AS $$
		 BEGIN
		   NEW.updated_at = now();
		   RETURN NEW;
		 END;
		 $$ LANGUAGE plpgsql`,
	}

	for _, statement := range bootstrapSQL {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}

	if err := s.ensureUpdateTrigger(ctx, "todo_items", "trg_todo_items_updated"); err != nil {
		return err
	}
	if err := s.ensureUpdateTrigger(ctx, "user_settings", "trg_user_settings_updated"); err != nil {
		return err
	}

	return s.seedTodoScopes(ctx)
}

func (s *PostgresStore) ensureUpdateTrigger(ctx context.Context, tableName, triggerName string) error {
	statement := fmt.Sprintf(`
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_trigger
    WHERE tgname = '%s'
  ) THEN
    CREATE TRIGGER %s
    BEFORE UPDATE ON %s
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
  END IF;
END
$$;`, triggerName, triggerName, tableName)
	_, err := s.db.ExecContext(ctx, statement)
	return err
}

func (s *PostgresStore) seedTodoScopes(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO roles (name, description) VALUES
		 ('user', 'registered user role'),
		 ('basic', 'legacy user role'),
		 ('admin', 'administrator role')
		 ON CONFLICT (name) DO NOTHING`,
	); err != nil {
		return err
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO scopes (name, description) VALUES
		 ('todo:item:create', 'create todo item'),
		 ('todo:item:read', 'read todo items'),
		 ('todo:item:update', 'update todo items'),
		 ('todo:item:delete', 'delete todo items'),
		 ('todo:heatmap:read', 'read todo heatmap')
		 ON CONFLICT (name) DO NOTHING`,
	); err != nil {
		return err
	}

	todoScopes := []string{"todo:item:create", "todo:item:read", "todo:item:update", "todo:item:delete", "todo:heatmap:read"}
	for _, role := range []string{"user", "basic", "admin"} {
		for _, scope := range todoScopes {
			if _, err := tx.ExecContext(
				ctx,
				`INSERT INTO role_scopes (role_id, scope_id)
				 SELECT r.id, s.id
				 FROM roles r, scopes s
				 WHERE r.name = $1 AND s.name = $2
				 ON CONFLICT (role_id, scope_id) DO NOTHING`,
				role,
				scope,
			); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

func (s *PostgresStore) ensureUserSettings(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO user_settings (user_id, timezone) VALUES ($1, $2)
		 ON CONFLICT (user_id) DO NOTHING`,
		userID,
		defaultTimezone,
	)
	return err
}

func (s *PostgresStore) GetTimezone(ctx context.Context, userID string) (string, error) {
	if err := s.ensureUserSettings(ctx, userID); err != nil {
		return "", err
	}

	var timezone string
	if err := s.db.QueryRowContext(
		ctx,
		`SELECT timezone FROM user_settings WHERE user_id = $1`,
		userID,
	).Scan(&timezone); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return defaultTimezone, nil
		}
		return "", err
	}
	if strings.TrimSpace(timezone) == "" {
		return defaultTimezone, nil
	}
	return timezone, nil
}

func (s *PostgresStore) CreateItem(ctx context.Context, item *model.Item) (*model.Item, error) {
	created := &model.Item{}
	var status string
	err := s.db.QueryRowContext(
		ctx,
		`INSERT INTO todo_items (user_id, title, note, status, priority, start_at, due_at, completed_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		 RETURNING id, user_id, title, note, status, priority, start_at, due_at, completed_at, created_at, updated_at`,
		item.UserID,
		item.Title,
		item.Note,
		string(item.Status),
		item.Priority,
		item.StartAt,
		item.DueAt,
		item.CompletedAt,
	).Scan(
		&created.ID,
		&created.UserID,
		&created.Title,
		&created.Note,
		&status,
		&created.Priority,
		&created.StartAt,
		&created.DueAt,
		&created.CompletedAt,
		&created.CreatedAt,
		&created.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	created.Status = model.ItemStatus(status)
	return created, nil
}

func (s *PostgresStore) GetItem(ctx context.Context, userID, itemID string) (*model.Item, error) {
	row := s.db.QueryRowContext(
		ctx,
		`SELECT id, user_id, title, note, status, priority, start_at, due_at, completed_at, created_at, updated_at
		 FROM todo_items
		 WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL`,
		itemID,
		userID,
	)
	return scanItem(row)
}

func (s *PostgresStore) UpdateItem(ctx context.Context, item *model.Item) (*model.Item, error) {
	row := s.db.QueryRowContext(
		ctx,
		`UPDATE todo_items
		 SET title = $3,
		     note = $4,
		     priority = $5,
		     start_at = $6,
		     due_at = $7
		 WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
		 RETURNING id, user_id, title, note, status, priority, start_at, due_at, completed_at, created_at, updated_at`,
		item.ID,
		item.UserID,
		item.Title,
		item.Note,
		item.Priority,
		item.StartAt,
		item.DueAt,
	)
	return scanItem(row)
}

func (s *PostgresStore) MarkComplete(ctx context.Context, userID, itemID string, completedAt time.Time) (*model.Item, error) {
	row := s.db.QueryRowContext(
		ctx,
		`UPDATE todo_items
		 SET status = 'done',
		     completed_at = $3
		 WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
		 RETURNING id, user_id, title, note, status, priority, start_at, due_at, completed_at, created_at, updated_at`,
		itemID,
		userID,
		completedAt,
	)
	return scanItem(row)
}

func (s *PostgresStore) Reopen(ctx context.Context, userID, itemID string) (*model.Item, error) {
	row := s.db.QueryRowContext(
		ctx,
		`UPDATE todo_items
		 SET status = 'open',
		     completed_at = NULL
		 WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
		 RETURNING id, user_id, title, note, status, priority, start_at, due_at, completed_at, created_at, updated_at`,
		itemID,
		userID,
	)
	return scanItem(row)
}

func (s *PostgresStore) SoftDelete(ctx context.Context, userID, itemID string, deletedAt time.Time) error {
	result, err := s.db.ExecContext(
		ctx,
		`UPDATE todo_items
		 SET deleted_at = $3
		 WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL`,
		itemID,
		userID,
		deletedAt,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) ListItems(ctx context.Context, userID string, filters ItemFilters) ([]*model.Item, error) {
	status := strings.TrimSpace(filters.Status)
	if status == "" {
		status = string(model.ItemStatusOpen)
	}
	limit := filters.Limit
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	offset := filters.Offset
	if offset < 0 {
		offset = 0
	}

	var (
		rows *sql.Rows
		err  error
	)

	if status == string(model.ItemStatusDone) {
		days := filters.Days
		if days <= 0 {
			days = 7
		}
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT id, user_id, title, note, status, priority, start_at, due_at, completed_at, created_at, updated_at
			 FROM todo_items
			 WHERE user_id = $1
			   AND deleted_at IS NULL
			   AND status = 'done'
			   AND completed_at >= now() - ($2::int || ' days')::interval
			 ORDER BY completed_at DESC
			 LIMIT $3 OFFSET $4`,
			userID,
			days,
			limit,
			offset,
		)
	} else {
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT id, user_id, title, note, status, priority, start_at, due_at, completed_at, created_at, updated_at
			 FROM todo_items
			 WHERE user_id = $1
			   AND deleted_at IS NULL
			   AND status = 'open'
			 ORDER BY
			   (due_at IS NULL) ASC,
			   due_at ASC NULLS LAST,
			   priority DESC,
			   created_at DESC
			 LIMIT $2 OFFSET $3`,
			userID,
			limit,
			offset,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]*model.Item, 0, limit)
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *PostgresStore) Heatmap(ctx context.Context, userID string, month time.Time) (*model.Heatmap, error) {
	timezone, err := s.GetTimezone(ctx, userID)
	if err != nil {
		return nil, err
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		location = time.UTC
		timezone = "UTC"
	}

	monthStart := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, location)
	monthEnd := monthStart.AddDate(0, 1, 0).AddDate(0, 0, -1)

	gridStart := monthStart.AddDate(0, 0, -int(monthStart.Weekday()))
	gridEnd := monthEnd.AddDate(0, 0, 6-int(monthEnd.Weekday()))

	countRows, err := s.db.QueryContext(
		ctx,
		`SELECT to_char((completed_at AT TIME ZONE $2)::date, 'YYYY-MM-DD') AS day, COUNT(*)
		 FROM todo_items
		 WHERE user_id = $1
		   AND deleted_at IS NULL
		   AND status = 'done'
		   AND completed_at IS NOT NULL
		   AND completed_at >= $3
		   AND completed_at < $4
		 GROUP BY day`,
		userID,
		timezone,
		gridStart.UTC(),
		gridEnd.AddDate(0, 0, 1).UTC(),
	)
	if err != nil {
		return nil, err
	}
	defer countRows.Close()

	dayCounts := make(map[string]int)
	for countRows.Next() {
		var day string
		var count int
		if err := countRows.Scan(&day, &count); err != nil {
			return nil, err
		}
		dayCounts[day] = count
	}
	if err := countRows.Err(); err != nil {
		return nil, err
	}

	days := make([]model.HeatmapDay, 0, 42)
	for day := gridStart; !day.After(gridEnd); day = day.AddDate(0, 0, 1) {
		dateText := day.Format("2006-01-02")
		days = append(days, model.HeatmapDay{
			Date:           dateText,
			Count:          dayCounts[dateText],
			IsCurrentMonth: day.Month() == monthStart.Month(),
		})
	}

	return &model.Heatmap{
		Month: monthStart.Format("2006-01"),
		TZ:    timezone,
		Range: model.HeatmapRange{
			From: gridStart.Format("2006-01-02"),
			To:   gridEnd.Format("2006-01-02"),
		},
		Days: days,
	}, nil
}

func (s *PostgresStore) Summary(ctx context.Context, userID string) (*model.Summary, error) {
	timezone, err := s.GetTimezone(ctx, userID)
	if err != nil {
		return nil, err
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		location = time.UTC
		timezone = "UTC"
	}

	var active int
	if err := s.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*)
		 FROM todo_items
		 WHERE user_id = $1
		   AND deleted_at IS NULL
		   AND status = 'open'`,
		userID,
	).Scan(&active); err != nil {
		return nil, err
	}

	nowLocal := time.Now().In(location)
	todayStartLocal := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, location)
	todayEndLocal := todayStartLocal.AddDate(0, 0, 1)

	var completedToday int
	if err := s.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*)
		 FROM todo_items
		 WHERE user_id = $1
		   AND deleted_at IS NULL
		   AND status = 'done'
		   AND completed_at IS NOT NULL
		   AND completed_at >= $2
		   AND completed_at < $3`,
		userID,
		todayStartLocal.UTC(),
		todayEndLocal.UTC(),
	).Scan(&completedToday); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(
		ctx,
		`SELECT DISTINCT to_char((completed_at AT TIME ZONE $2)::date, 'YYYY-MM-DD') AS day
		 FROM todo_items
		 WHERE user_id = $1
		   AND deleted_at IS NULL
		   AND status = 'done'
		   AND completed_at IS NOT NULL
		 ORDER BY day DESC
		 LIMIT 90`,
		userID,
		timezone,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	doneDays := make(map[string]struct{})
	for rows.Next() {
		var day string
		if err := rows.Scan(&day); err != nil {
			return nil, err
		}
		doneDays[day] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	currentStreak := 0
	cursor := todayStartLocal
	if _, ok := doneDays[cursor.Format("2006-01-02")]; !ok {
		cursor = cursor.AddDate(0, 0, -1)
	}
	for {
		if _, ok := doneDays[cursor.Format("2006-01-02")]; !ok {
			break
		}
		currentStreak++
		cursor = cursor.AddDate(0, 0, -1)
	}

	return &model.Summary{
		Active:         active,
		CompletedToday: completedToday,
		CurrentStreak:  currentStreak,
		Timezone:       timezone,
	}, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanItem(row rowScanner) (*model.Item, error) {
	var (
		item   model.Item
		status string
	)

	if err := row.Scan(
		&item.ID,
		&item.UserID,
		&item.Title,
		&item.Note,
		&status,
		&item.Priority,
		&item.StartAt,
		&item.DueAt,
		&item.CompletedAt,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	item.Status = model.ItemStatus(status)
	return &item, nil
}
