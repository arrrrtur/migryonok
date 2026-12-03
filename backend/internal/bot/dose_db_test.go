package bot

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/storage"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// Ответы на напоминание об уколе с реальной БД: приём и новое расписание в одной транзакции.
func TestApplyDose(t *testing.T) {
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

	const userID = 920001

	cleanup := func() { _, _ = pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID) }
	cleanup()
	t.Cleanup(cleanup)

	q := db.New(pool)

	usr, err := q.UpsertUser(ctx, db.UpsertUserParams{ID: userID, FirstName: "T", Locale: "ru", Tz: "Europe/Moscow"})
	if err != nil {
		t.Fatal(err)
	}

	med, err := q.CreateMedication(ctx, db.CreateMedicationParams{UserID: userID, Name: "Эренумаб", Class: "preventive", DefaultDose: "140 мг"})
	if err != nil {
		t.Fatal(err)
	}

	day := func(s string) time.Time {
		v, _ := time.Parse(time.DateOnly, s)
		return v
	}
	n, last, due := int16(28), day("2026-12-01"), day("2026-12-29")

	if _, err := q.CreateReminder(ctx, db.CreateReminderParams{
		UserID: userID, Kind: "preventive_med", LocalTime: reminders.ToPgTime(reminders.LocalTime{Hour: 10}),
		DaysMask: 127, Tz: "Europe/Moscow", MedicationID: &med.ID, NextFireAt: time.Date(2026, 12, 29, 7, 0, 0, 0, time.UTC),
		IntervalDays: &n, LastDoseOn: &last, DueOn: &due,
	}); err != nil {
		t.Fatal(err)
	}

	b := &Bot{pool: pool, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	now := time.Date(2026, 12, 29, 7, 5, 0, 0, time.UTC)
	today := day("2026-12-29")

	check := func(wantLast, wantDue string, wantNext time.Time, wantIntakes int) {
		t.Helper()

		rem, err := q.GetMedicationReminder(ctx, db.GetMedicationReminderParams{UserID: userID, MedicationID: &med.ID})
		if err != nil {
			t.Fatal(err)
		}

		var intakes int

		_ = pool.QueryRow(ctx, "SELECT count(*) FROM med_intakes WHERE user_id = $1", userID).Scan(&intakes)

		if rem.LastDoseOn.Format(time.DateOnly) != wantLast || rem.DueOn.Format(time.DateOnly) != wantDue ||
			!rem.NextFireAt.Equal(wantNext) || intakes != wantIntakes {
			t.Fatalf("last %s due %s next %s intakes %d", rem.LastDoseOn, rem.DueOn, rem.NextFireAt, intakes)
		}
	}

	// «Завтра»: приём не записан, напоминание дня укола 30 декабря.
	reply, err := b.applyDose(ctx, usr, med.ID, doseTomorrow, now, today)
	if err != nil || reply != doseTomorrowReply {
		t.Fatalf("tomorrow: %q %v", reply, err)
	}

	check("2026-12-01", "2026-12-30", time.Date(2026, 12, 30, 7, 0, 0, 0, time.UTC), 0)

	// «2 дня назад»: укол 27 декабря в 10:00 по Москве, следующий 24 января, накануне 23-го.
	reply, err = b.applyDose(ctx, usr, med.ID, doseOnPrefix+"2026-12-27", now, today)
	if err != nil || reply != "Записал укол 27 декабря. Следующий — 24 января." {
		t.Fatalf("earlier: %q %v", reply, err)
	}

	check("2026-12-27", "2027-01-24", time.Date(2027, 1, 23, 7, 0, 0, 0, time.UTC), 1)

	var takenAt time.Time

	_ = pool.QueryRow(ctx, "SELECT taken_at FROM med_intakes WHERE user_id = $1", userID).Scan(&takenAt)
	if !takenAt.Equal(time.Date(2026, 12, 27, 7, 0, 0, 0, time.UTC)) {
		t.Fatalf("taken_at %s", takenAt)
	}

	// «Сделал(а)»: укол сейчас, следующий 26 января.
	reply, err = b.applyDose(ctx, usr, med.ID, doseDone, now, today)
	if err != nil || reply != "Записал. Следующий укол — 26 января." {
		t.Fatalf("done: %q %v", reply, err)
	}

	check("2026-12-29", "2027-01-26", time.Date(2027, 1, 25, 7, 0, 0, 0, time.UTC), 2)

	// Без режима «раз в N дней» отвечать не на что.
	if _, err := pool.Exec(ctx, "UPDATE reminders SET interval_days = NULL, due_on = NULL WHERE medication_id = $1", med.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := b.applyDose(ctx, usr, med.ID, doseDone, now, today); !errors.Is(err, errSkip) {
		t.Fatalf("daily mode: %v", err)
	}
}
