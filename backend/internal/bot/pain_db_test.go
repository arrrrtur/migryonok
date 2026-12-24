package bot

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/storage"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// Приступ из чата с реальной БД: без дублей, с вопросом «прошло?», «помогло?» только о свежих приёмах.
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

	med, err := q.CreateMedication(ctx, db.CreateMedicationParams{UserID: userID, Name: "Суматриптан", Class: "triptan"})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()

	// Двойное нажатие лекарства — один приём.
	for range 2 {
		name, err := b.takeMed(ctx, q, usr, a.ID, med.ID, now.Add(-2*time.Hour))
		if err != nil || name != "Суматриптан" {
			t.Fatalf("take med: %q %v", name, err)
		}
	}

	// Через минуту это уже другой приём.
	if _, err := pool.Exec(ctx, "UPDATE med_intakes SET created_at = now() - interval '2 minutes' WHERE user_id = $1", userID); err != nil {
		t.Fatal(err)
	}

	if _, err := b.takeMed(ctx, q, usr, a.ID, med.ID, now.Add(-5*time.Hour)); err != nil {
		t.Fatal(err)
	}

	all, err := q.ListIntakesByAttacks(ctx, []int64{a.ID})
	if err != nil || len(all) != 2 {
		t.Fatalf("intakes %d, err %v", len(all), err)
	}

	// «Помогло?» спросим только о свежем приёме; сам бот ответ не записывает.
	pending, err := reliefPending(ctx, q, a.ID, now)
	if err != nil || len(pending) != 1 || now.Sub(pending[0].TakenAt) > reliefWindow {
		t.Fatalf("relief pending %+v, err %v", pending, err)
	}

	// «Новый» приступ: прежний больше не идёт, конец неизвестен, и вопрос «прошло?» о нём неактуален.
	err = b.inTx(ctx, func(q *db.Queries) error {
		_, err := b.ensureAttack(ctx, q, usr, 4, started.Add(10*time.Minute))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if old, _ := q.GetAttack(ctx, db.GetAttackParams{ID: a.ID, UserID: userID}); !old.EndUnknown || old.EndedAt != nil {
		t.Fatalf("old attack must be released: %+v", old)
	}

	if err := b.attackCheck(ctx, db.Reminder{UserID: userID, AttackID: &a.ID}, nil); !errors.Is(err, errSkip) {
		t.Fatalf("attack check for a released attack: %v", err)
	}
}
