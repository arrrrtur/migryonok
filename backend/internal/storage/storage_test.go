package storage

import (
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

// beforeHonestData — последняя миграция версии 0.6.0.
const beforeHonestData = 20261224105959

// beforeReadings — последняя миграция версии 0.7.0.
const beforeReadings = 20261224110200

// oldDB — отдельная база со схемой до указанной миграции: миграции данных проверяются на старых
// строках, не трогая общую тестовую базу.
func oldDB(t *testing.T, version int64) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()

	admin, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}

	name := pgx.Identifier{"migryonok_migration_test_" + strconv.Itoa(os.Getpid())}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}

	cfg := admin.Config()
	cfg.ConnConfig.Database = "migryonok_migration_test_" + strconv.Itoa(os.Getpid())

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		pool.Close()

		if _, err := admin.Exec(ctx, "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}

		admin.Close()
	})

	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()

	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := p.UpTo(ctx, version); err != nil {
		t.Fatal(err)
	}

	return pool
}

func TestHonestDataMigration(t *testing.T) {
	pool := oldDB(t, beforeHonestData)
	ctx := context.Background()

	// Старые записи: id, начало, конец, чип. Зона — Москва, у последней — неизвестная базе.
	_, err := pool.Exec(ctx, `
		INSERT INTO users (id, first_name, locale, tz) VALUES (1, 'T', 'ru', 'Europe/Moscow'), (2, 'U', 'ru', 'Europe/Moscow');
		INSERT INTO attacks (id, user_id, started_at, ended_at, tz, local_date, intensity, duration_bucket)
		SELECT id, user_id, s, e, tz, (s AT TIME ZONE 'Europe/Moscow')::date, 5, bucket FROM (VALUES
			(1, 1, '2026-11-01 09:00+03'::timestamptz, '2026-11-04 09:00+03'::timestamptz, 'Europe/Moscow', '4to72h'),
			(2, 1, '2026-11-05 09:00+03', '2026-11-06 09:00+03', 'Europe/Moscow', 'all_day'),
			(3, 1, '2026-11-07 10:00+03', '2026-11-07 13:00+03', 'Europe/Moscow', 'ongoing'),
			(4, 1, '2026-11-10 09:00+03', '2026-11-12 20:00+03', 'Europe/Moscow', 'ongoing'),
			(5, 1, '2026-11-14 23:00+03', '2026-11-15 00:00+03', 'Europe/Moscow', 'lt1h'),
			(6, 1, '2026-11-16 09:00+03', NULL, 'Europe/Moscow', 'ongoing'),
			(9, 1, '2026-11-20 09:00+03', '2026-11-20 10:00+03', 'Mars/Olympus', 'lt1h')
		) v (id, user_id, s, e, tz, bucket);
		INSERT INTO attacks (id, user_id, started_at, tz, local_date, intensity, duration_bucket) VALUES
			(7, 2, now() - interval '20 hours', 'UTC', ((now() - interval '20 hours') AT TIME ZONE 'UTC')::date, 5, 'ongoing'),
			(8, 2, now() - interval '2 hours', 'UTC', ((now() - interval '2 hours') AT TIME ZONE 'UTC')::date, 5, 'ongoing');
		INSERT INTO medications (id, user_id, name, class, monthly_limit_days) VALUES
			(1, 1, 'Цитрамон', 'analgesic', 15), (2, 2, 'цитрамон ', 'analgesic', 8), (3, 1, 'Парацетамол', 'analgesic', 15);
		INSERT INTO med_intakes (user_id, medication_id, attack_id, taken_at, tz, local_date)
			VALUES (1, 1, 1, '2026-11-02 12:00+03', 'Europe/Moscow', '2026-11-02');
		INSERT INTO reminders (user_id, kind, tz, days_mask, next_fire_at) VALUES (1, 'visit_prep', 'UTC', 127, now());
	`)
	if err != nil {
		t.Fatal(err)
	}

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		id      int
		name    string
		unknown bool
		bucket  string
		last    string // пусто — идёт
	}{
		{1, "4–72 ч без конца, лекарство на второй день", true, "4to72h", "2026-11-02"},
		{2, "весь день", false, "all_day", "2026-11-05"},
		{3, "закрыт кнопкой", false, "1to4h", "2026-11-07"},
		{4, "трое суток", false, "4to72h", "2026-11-12"},
		{5, "конец в полночь", false, "lt1h", "2026-11-14"},
		{6, "забыт открытым", true, "", "2026-11-16"},
		{8, "идёт", false, "ongoing", ""},
		{9, "неизвестная зона", false, "lt1h", "2026-11-20"},
	}
	for _, tt := range tests {
		var (
			unknown      bool
			bucket, last string
		)

		err := pool.QueryRow(ctx, `SELECT end_unknown, coalesce(duration_bucket, ''), coalesce(last_date::text, '')
			FROM attacks WHERE id = $1`, tt.id).Scan(&unknown, &bucket, &last)
		if err != nil {
			t.Fatal(err)
		}

		if unknown != tt.unknown || bucket != tt.bucket || last != tt.last {
			t.Errorf("%s: unknown=%v bucket=%q last=%q, want %v %q %q", tt.name, unknown, bucket, last, tt.unknown, tt.bucket, tt.last)
		}
	}

	var meds string
	if err := pool.QueryRow(ctx, `SELECT string_agg(class || ' ' || monthly_limit_days, ', ' ORDER BY id) FROM medications`).Scan(&meds); err != nil {
		t.Fatal(err)
	}

	if want := "combination 10, combination 8, analgesic 15"; meds != want {
		t.Errorf("medications: %s, want %s", meds, want)
	}

	var ongoing int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM attacks WHERE ended_at IS NULL AND NOT end_unknown").Scan(&ongoing); err != nil || ongoing != 1 {
		t.Errorf("ongoing attacks: %d, err %v", ongoing, err)
	}

	// Откат схемы и повторное применение проходят на тех же данных.
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()

	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := p.DownTo(ctx, beforeHonestData); err != nil {
		t.Fatal(err)
	}

	if _, err := p.Up(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestReadingsMigration(t *testing.T) {
	pool := oldDB(t, beforeReadings)
	ctx := context.Background()

	_, err := pool.Exec(ctx, `
		INSERT INTO users (id, first_name, locale, tz) VALUES (1, 'T', 'ru', 'Europe/Moscow');
		INSERT INTO attacks (id, user_id, started_at, ended_at, tz, local_date, intensity, duration_bucket, intensity_log, end_unknown) VALUES
			(1, 1, '2026-11-01 09:00+03', '2026-11-01 13:00+03', 'Europe/Moscow', '2026-11-01', 2, '1to4h',
				'[{"at": "2026-11-01T07:00:00Z", "intensity": 7}, {"at": "2026-11-01T08:00:00Z", "intensity": 2}]', false),
			(2, 1, '2026-11-02 09:00+03', '2026-11-02 10:00+03', 'Europe/Moscow', '2026-11-02', 5, 'lt1h', '[]', false),
			-- Сила исправлена через неделю после конца: это правка, а не замер во время приступа.
			(3, 1, '2026-11-03 09:00+03', '2026-11-03 10:00+03', 'Europe/Moscow', '2026-11-03', 4, 'lt1h',
				'[{"at": "2026-11-10T07:00:00Z", "intensity": 4}]', false),
			(4, 1, '2026-12-01 23:00+03', NULL, 'Mars/Olympus', '2026-12-01', 3, 'ongoing',
				'[{"at": "2026-12-01T22:30:00Z", "intensity": 3}]', false),
			(5, 1, '2026-11-30 23:00+03', NULL, 'Europe/Moscow', '2026-11-30', 3, 'ongoing', '[]', false);
	`)
	if err != nil {
		t.Fatal(err)
	}

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	var got string

	err = pool.QueryRow(ctx, `SELECT string_agg(concat_ws(' ', a.id, a.intensity, a.end_unknown, a.seen_at IS NOT NULL,
		(SELECT string_agg(r.local_date || '=' || r.intensity, ',' ORDER BY r.at) FROM attack_readings r WHERE r.attack_id = a.id)), '; ' ORDER BY a.id)
		FROM attacks a`).Scan(&got)
	if err != nil {
		t.Fatal(err)
	}

	want := "1 7 f f 2026-11-01=7,2026-11-01=2; 2 5 f f 2026-11-02=5; 3 4 f f 2026-11-10=4; 4 3 f t 2026-12-01=3; 5 3 t f 2026-11-30=3"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	// Второй идущий приступ база не примет.
	if _, err := pool.Exec(ctx, `INSERT INTO attacks (user_id, started_at, tz, local_date, intensity) VALUES (1, now(), 'UTC', current_date, 5)`); err == nil {
		t.Error("second ongoing attack must be rejected")
	}

	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()

	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := p.DownTo(ctx, beforeReadings); err != nil {
		t.Fatal(err)
	}

	if _, err := p.Up(ctx); err != nil {
		t.Fatal(err)
	}
}
