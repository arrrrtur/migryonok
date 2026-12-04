package bot

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/storage"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// Приступ из чата с реальной БД: без дублей, с вопросом «прошло?», «помогло» у свежих приёмов.
func TestPainInChat(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()

	pool, err := storage.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if err := storage.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	const userID = 920002

	cleanup := func() { _, _ = pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID) }
	cleanup()
	t.Cleanup(cleanup)

	q := db.New(pool)

	usr, err := q.UpsertUser(ctx, db.UpsertUserParams{ID: userID, FirstName: "T", Locale: "ru", Tz: "Europe/Moscow"})
	if err != nil {
		t.Fatal(err)
	}

	b := &Bot{pool: pool, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	started := time.Now().UTC().Truncate(time.Second).Add(-30 * time.Minute)

	// Двойное нажатие силы — один приступ и один вопрос «прошло?».
	var ids []int64

	for range 2 {
		err := b.inTx(ctx, func(q *db.Queries) error {
			a, err := b.ensureAttack(ctx, q, usr, 7, started)
			ids = append(ids, a.ID)

			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	if ids[0] != ids[1] {
		t.Fatalf("duplicate attack: %v", ids)
	}

	a, err := q.GetAttack(ctx, db.GetAttackParams{ID: ids[0], UserID: userID})
	if err != nil || a.Intensity != 7 || a.EndedAt != nil || !a.StartedAt.Equal(started) {
		t.Fatalf("attack %+v, err %v", a, err)
	}

	var checks int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM reminders WHERE user_id = $1 AND kind = 'attack_check' AND attack_id = $2",
		userID, a.ID).Scan(&checks); err != nil || checks != 1 {
		t.Fatalf("attack_check reminders: %d, err %v", checks, err)
	}

	// Приступ за день: вечерний чек-ин пропускается.
	if _, found, err := b.dayAttack(ctx, userID, a.LocalDate); err != nil || !found {
		t.Fatalf("day attack: %v %v", found, err)
	}

	// Свежий приём без ответа получает «помогло», старый — нет.
	med, err := q.CreateMedication(ctx, db.CreateMedicationParams{UserID: userID, Name: "Суматриптан", Class: "triptan"})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()

	fresh, err := b.takeMed(ctx, q, usr, a.ID, med.ID, now.Add(-2*time.Hour))
	if err != nil || fresh != "Суматриптан" {
		t.Fatalf("take med: %q %v", fresh, err)
	}

	if _, err := b.takeMed(ctx, q, usr, a.ID, med.ID, now.Add(-5*time.Hour)); err != nil {
		t.Fatal(err)
	}

	b.markRelief(ctx, q, userID, a.ID, now)

	intakes, err := q.ListIntakesByAttacks(ctx, []int64{a.ID})
	if err != nil || len(intakes) != 2 {
		t.Fatalf("intakes %d, err %v", len(intakes), err)
	}

	for _, i := range intakes {
		old := now.Sub(i.TakenAt) > reliefWindow
		if old != (i.Relief == nil) || !old && *i.Relief != "full" {
			t.Errorf("intake at %v: relief %v", i.TakenAt, i.Relief)
		}
	}
}
