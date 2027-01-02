package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
)

const beforeSearch, withFoldedBriefs = 23, 24

// newPoolBeforeSearch has 2,500 campaigns whose briefs were never folded.
func newPoolBeforeSearch(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := newTestPool(t)
	if _, err := newTestMigrator(t).DownTo(t.Context(), beforeSearch); err != nil {
		t.Fatal(err)
	}
	execute(t, pool, `
		INSERT INTO campaigns (brief, rule, unsupported, language)
		SELECT 'IŞIK ' || n, '{"conditions":[]}', '[]', 'tr' FROM generate_series(1, 2500) n`)
	return pool
}

// migrateSearch runs the migration in the background, and returns where its
// result arrives.
func migrateSearch(t *testing.T) <-chan error {
	t.Helper()
	migrator, result := newTestMigrator(t), make(chan error, 1)
	go func() {
		_, err := migrator.UpTo(t.Context(), withFoldedBriefs)
		result <- err
	}()
	return result
}

// lockCampaign behaves like an approval that takes long. The result unlocks it.
func lockCampaign(t *testing.T, pool *pgxpool.Pool, brief string) (unlock func()) {
	t.Helper()
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	unlock = func() { tx.Rollback(context.Background()) }
	t.Cleanup(unlock)
	if _, err := tx.Exec(t.Context(), `SELECT FROM campaigns WHERE brief = $1 FOR UPDATE`, brief); err != nil {
		t.Fatal(err)
	}
	return unlock
}

func countWhere(t *testing.T, pool *pgxpool.Pool, condition string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM campaigns WHERE "+condition).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// pauseMigration stops the migration in the middle of its second thousand, until
// the result is called. It does not use a lock, which would run into the timeout.
func pauseMigration(t *testing.T, pool *pgxpool.Pool) (resume func()) {
	t.Helper()
	execute(t, pool, `
		CREATE TABLE paused ();
		CREATE FUNCTION pause() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			WHILE EXISTS (SELECT FROM pg_class WHERE relname = 'paused') LOOP PERFORM pg_sleep(0.01); END LOOP;
			RETURN NEW;
		END $$;
		CREATE TRIGGER pause BEFORE UPDATE ON campaigns FOR EACH ROW WHEN (OLD.brief = 'IŞIK 1500') EXECUTE FUNCTION pause()`)
	cleanUp(t, pool, "DROP TABLE IF EXISTS paused; DROP FUNCTION pause CASCADE")
	return func() { execute(t, pool, "DROP TABLE paused") }
}

// cleanUp comes after the test, whose context is over by then.
func cleanUp(t *testing.T, pool *pgxpool.Pool, statements string) {
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), statements); err != nil {
			t.Error(err)
		}
	})
}

func waitForUnfolded(t *testing.T, pool *pgxpool.Pool, want int) {
	t.Helper()
	for range 200 {
		var exists bool
		if err := pool.QueryRow(t.Context(), `SELECT EXISTS (SELECT FROM pg_attribute WHERE attrelid = 'campaigns'::regclass AND attname = 'brief_folded')`).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if exists && countWhere(t, pool, "brief_folded IS NULL") == want {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("the migration never leaves %d campaigns", want)
}

func expectFolded(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if wrong := countWhere(t, pool, "brief_folded IS DISTINCT FROM fold_letters(brief)"); wrong != 0 {
		t.Errorf("%d folded briefs are wrong or missing", wrong)
	}
}

func TestTheSearchMigrationDoesNotWaitLongForTheTable(t *testing.T) {
	pool := newPoolBeforeSearch(t)
	reader, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Rollback(t.Context())
	if _, err := reader.Exec(t.Context(), "SELECT FROM campaigns LIMIT 1"); err != nil {
		t.Fatal(err)
	}

	began := time.Now()
	err = <-migrateSearch(t)
	failure, ok := errors.AsType[*pgconn.PgError](err)
	if !ok || failure.Code != "55P03" || time.Since(began) > 5*time.Second {
		t.Fatalf("got error %v after %s, want a lock timeout", err, time.Since(began))
	}

	reader.Rollback(t.Context())
	if err := <-migrateSearch(t); err != nil {
		t.Fatalf("run again: %v", err)
	}
	expectFolded(t, pool)
}

func TestTheSearchMigrationGoesOnAfterAnInterruption(t *testing.T) {
	pool := newPoolBeforeSearch(t)
	resume := pauseMigration(t, pool)
	result := migrateSearch(t)
	waitForUnfolded(t, pool, 1500)
	execute(t, pool, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity
		WHERE datname = current_database() AND pid <> pg_backend_pid() AND query LIKE '%some campaigns have been locked%'`)
	if err := <-result; err == nil {
		t.Fatal("the migration was not interrupted")
	}

	// What was done is kept, and not done again.
	waitForUnfolded(t, pool, 1500)
	execute(t, pool, "CREATE TABLE places AS SELECT id, ctid::text AS place FROM campaigns WHERE brief_folded IS NOT NULL")
	cleanUp(t, pool, "DROP TABLE places")
	resume()
	if err := <-migrateSearch(t); err != nil {
		t.Fatalf("run again: %v", err)
	}
	expectFolded(t, pool)
	if moved := countWhere(t, pool, "ctid::text <> (SELECT place FROM places WHERE places.id = campaigns.id)"); moved != 0 {
		t.Errorf("%d campaigns were written again", moved)
	}
}

func TestCampaignsAreSavedDuringTheSearchMigration(t *testing.T) {
	pool := newPoolBeforeSearch(t)
	resume := pauseMigration(t, pool)
	result := migrateSearch(t)
	waitForUnfolded(t, pool, 1500)

	// The first thousand is folded, the second is being written, the rest waits.
	execute(t, pool, `
		UPDATE campaigns SET brief = 'DEĞİŞTİ' WHERE brief IN ('IŞIK 1', 'IŞIK 2001');
		UPDATE campaigns SET version = version + 1 WHERE brief IN ('IŞIK 2', 'IŞIK 2002');
		INSERT INTO campaigns (brief, rule, unsupported, language) VALUES ('YENİ', '{"conditions":[]}', '[]', 'tr')`)
	unlock := lockCampaign(t, pool, "IŞIK 2400")
	resume()

	// Everybody can go on while the migration runs.
	for i := range 200 {
		execute(t, pool, fmt.Sprintf(`
			INSERT INTO campaigns (brief, rule, unsupported, language) VALUES ('YENİ %d', '{"conditions":[]}', '[]', 'tr');
			UPDATE campaigns SET brief = 'DEĞİŞTİ %d' WHERE brief = 'IŞIK %d'`, i, i, 2399-i*7))
	}
	waitForUnfolded(t, pool, 1)
	select {
	case err := <-result:
		t.Fatalf("the migration ended before the locked campaign was free: %v", err)
	default:
	}
	unlock()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	expectFolded(t, pool)
	for condition, want := range map[string]int{"true": 2701, "brief_folded LIKE 'yeni%'": 201, "brief_folded LIKE 'değişti%'": 202, "brief_folded = 'işik 2400'": 1} {
		if got := countWhere(t, pool, condition); got != want {
			t.Errorf("%s: got %d campaigns, want %d", condition, got, want)
		}
	}
}

func TestTheFoldedBriefFollowsTheBrief(t *testing.T) {
	pool := newTestPool(t)
	id := addCampaigns(t, pool, "İLK")[0]
	for _, step := range []struct{ change, want string }{
		{"version = version", "ilk"},
		{"brief = 'IKINCI'", "ikinci"},
		{"brief_folded = 'x'", "ikinci"},
		{"brief_folded = NULL", "ikinci"},
		{"brief = 'ÜÇ', brief_folded = 'x'", "üç"},
		{"version = version + 1", "üç"},
	} {
		execute(t, pool, "UPDATE campaigns SET "+step.change+" WHERE id = '"+id+"'")
		if countWhere(t, pool, "brief_folded = '"+step.want+"'") != 1 {
			t.Errorf("after %s the folded brief is not %q", step.change, step.want)
		}
	}
	execute(t, pool, `INSERT INTO campaigns (brief, brief_folded, rule, unsupported, language) VALUES ('DÖRT', 'x', '{"conditions":[]}', '[]', 'tr')`)
	if got := idsOf(search(t, pool, campaign.Search{Text: "dört"}, 25)); len(got) != 1 {
		t.Errorf("a campaign that brought its own folded brief: found %d", len(got))
	}
}

func TestTheSearchMigrationCanBeUndone(t *testing.T) {
	pool := newPoolBeforeSearch(t)
	leftovers := func() []string {
		rows, err := pool.Query(t.Context(), `
			SELECT proname::text FROM pg_proc WHERE proname IN ('fold_brief', 'fold_letters')
			UNION ALL SELECT tgname::text FROM pg_trigger WHERE tgname = 'campaigns_fold_brief'
			UNION ALL SELECT indexrelid::regclass::text FROM pg_index WHERE indexrelid::regclass::text IN ('campaigns_brief_idx', 'campaigns_creator_idx')
			UNION ALL SELECT attname::text FROM pg_attribute WHERE attrelid = 'campaigns'::regclass AND attname = 'brief_folded'`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var names []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				t.Fatal(err)
			}
			names = append(names, name)
		}
		return names
	}
	var before, after string
	const fingerprint = `SELECT md5(string_agg(id::text || brief || version, ',' ORDER BY id)) FROM campaigns`
	if err := pool.QueryRow(t.Context(), fingerprint).Scan(&before); err != nil {
		t.Fatal(err)
	}

	migrator := newTestMigrator(t)
	for range 2 {
		if _, err := migrator.Up(t.Context()); err != nil {
			t.Fatal(err)
		}
		expectFolded(t, pool)
		if got := leftovers(); len(got) != 6 {
			t.Errorf("after the migration there is only %v", got)
		}
		if _, err := migrator.DownTo(t.Context(), beforeSearch); err != nil {
			t.Fatal(err)
		}
		if got := leftovers(); len(got) != 0 {
			t.Errorf("the rollback left %v", got)
		}
		// The version before this one goes on saving campaigns.
		execute(t, pool, "UPDATE campaigns SET brief = brief WHERE brief = 'IŞIK 5'")
	}
	if err := pool.QueryRow(t.Context(), fingerprint).Scan(&after); err != nil || after != before {
		t.Errorf("the campaigns are not what they were, error %v", err)
	}

	// A rollback that was interrupted after its first steps.
	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	execute(t, pool, "DROP TRIGGER campaigns_fold_brief ON campaigns; DROP FUNCTION fold_brief")
	if _, err := migrator.DownTo(t.Context(), beforeSearch); err != nil {
		t.Errorf("undo the rest: %v", err)
	}
	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	expectFolded(t, pool)
}
