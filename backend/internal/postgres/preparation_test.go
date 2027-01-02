package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/delivery"
)

// breakPeople makes Postgres refuse the messages of these customers.
func breakPeople(t *testing.T, pool *pgxpool.Pool, condition string) {
	t.Helper()
	execute(t, pool, `
		ALTER TABLE customers ADD COLUMN IF NOT EXISTS broken bool NOT NULL DEFAULT false;
		UPDATE customers SET broken = true WHERE `+condition+`;
		CREATE OR REPLACE FUNCTION check_customer() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF (SELECT broken FROM customers WHERE id = NEW.customer_id) THEN
				RAISE check_violation USING MESSAGE = 'refused', DETAIL = 'private';
			END IF;
			RETURN NEW;
		END $$;
		CREATE OR REPLACE TRIGGER check_customer BEFORE INSERT ON messages FOR EACH ROW EXECUTE FUNCTION check_customer()`)
	t.Cleanup(func() {
		_, err := pool.Exec(context.Background(), `DROP FUNCTION IF EXISTS check_customer CASCADE`)
		if err != nil {
			t.Error(err)
		}
	})
}

// failToPrepare expects the next part to fail.
func failToPrepare(t *testing.T, pool *pgxpool.Pool) (delivery.Prepared, *delivery.PartError) {
	t.Helper()
	prepared, err := NewMessages(pool).Prepare(t.Context())
	broken, ok := errors.AsType[*delivery.PartError](err)
	if !ok {
		t.Fatalf("got %+v and error %v, want a broken part", prepared, err)
	}
	return prepared, broken
}

func endPauses(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	execute(t, pool, `UPDATE recipient_parts SET retry_at = now()`)
}

func TestABrokenPartLetsOtherCampaignsPass(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 20)
	breakPeople(t, pool, `phone = 'k7'`)
	broken := approveOnly(t, pool)
	healthy := createCampaign(t, NewCampaigns(pool), everyone).ID
	execute(t, pool, `UPDATE campaigns SET rule = '{"conditions":[{"type":"city","cities":["Ankara"]}]}' WHERE id = '`+healthy+`'`)
	if _, err := NewCampaigns(pool).Approve(t.Context(), healthy, testUser, campaign.Approval{Version: 1}); err != nil {
		t.Fatal(err)
	}

	if _, failure := failToPrepare(t, pool); failure.CampaignID != broken || failure.Failures != 1 || failure.SetAside != 0 {
		t.Errorf("got %+v", failure)
	}
	prepareAll(t, pool)
	if got := progressOf(t, pool, healthy); got.SMS.Preparing+got.Email.Preparing != 0 {
		t.Errorf("the healthy campaign waits: %+v", got)
	}
	if got := progressOf(t, pool, broken); got.SMS.Preparing != 20 || got.Finished {
		t.Errorf("the broken campaign: got %+v, want 20 preparing", got)
	}
	assertRowCount(t, pool, "recipient_parts WHERE retry_at BETWEEN now() AND now() + interval '2 seconds'", 1)
}

func TestOnlyThePeopleWhoBreakAPartAreSetAside(t *testing.T) {
	const people = partSize
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	addCustomersFromRize(t, pool, people)
	breakPeople(t, pool, `phone IN ('k1', 'k500', 'k501')`)
	id := approveOnly(t, pool)

	for range maxDataFailures - 1 {
		if prepared, failure := failToPrepare(t, pool); prepared.Messages != 0 || failure.SetAside != 0 {
			t.Fatalf("got %+v and %+v, want another attempt first", prepared, failure)
		}
		endPauses(t, pool)
	}
	prepared, failure := failToPrepare(t, pool)
	if prepared.Messages != people-3 || failure.SetAside != 3 {
		t.Errorf("got %+v and %d set aside, want everybody but 3", prepared, failure.SetAside)
	}
	if all, different := countCustomersTwice(t, pool); all != people-3 || different != people-3 {
		t.Errorf("got %d messages for %d people", all, different)
	}
	assertRowCount(t, pool, `recipient_parts p, unnest(customer_ids) u(id) JOIN customers c USING (id) WHERE c.broken`, 3)
	assertRowCount(t, pool, `recipient_parts WHERE last_error = '23514: refused'`, 1)

	// They are reported, and nobody waits for them.
	execute(t, pool, `UPDATE messages SET status = 'sent', finished_at = now()`)
	got := progressOf(t, pool, id)
	if !got.Finished || got.SMS.Sent != people-3 || got.SMS.Failed != 3 || got.SMS.Reasons[delivery.ReasonNotPrepared] != 3 {
		t.Errorf("progress: got %+v", got)
	}
	if list, err := campaigns.List(t.Context(), 10); err != nil || list[0].Messages != people || list[0].Waiting != 0 {
		t.Errorf("list: got %+v, error %v", list, err)
	}
	backlog, err := NewMessages(pool).Backlog(t.Context())
	if err != nil || backlog[delivery.SMS].SetAside != 3 || backlog[delivery.SMS].Preparing != 0 {
		t.Errorf("backlog: got %+v, error %v", backlog, err)
	}
	if prepared := prepare(t, pool); prepared.Messages != 0 {
		t.Errorf("people who were set aside were tried again: %+v", prepared)
	}

	// After a repair they can come back.
	execute(t, pool, `UPDATE customers SET broken = false; UPDATE recipient_parts SET set_aside_at = NULL, failures = 0`)
	if prepared := prepare(t, pool); prepared.Messages != 3 {
		t.Errorf("after the repair: got %+v, want 3", prepared)
	}
}

func TestSalvageGivesUpWhenEverybodyFails(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, partSize)
	breakPeople(t, pool, `true`)
	id := approveOnly(t, pool)
	execute(t, pool, `UPDATE recipient_parts SET failures = 2`)

	startedAt := time.Now()
	if _, failure := failToPrepare(t, pool); failure.SetAside != partSize {
		t.Errorf("got %d set aside, want all", failure.SetAside)
	}
	if took := time.Since(startedAt); took > failureTimeout {
		t.Errorf("giving up took %s", took)
	}
	if got := progressOf(t, pool, id).SMS; got.Failed != partSize {
		t.Errorf("got %+v, want everybody to be counted once", got)
	}
}

// A slow or broken database says nothing about the people.
func TestOtherFailuresMayLastLonger(t *testing.T) {
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	addCustomersFromRize(t, pool, 20)
	approveOnly(t, pool)
	execute(t, pool, `
		CREATE OR REPLACE FUNCTION check_customer() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(5); RETURN NEW; END $$;
		CREATE TRIGGER check_customer BEFORE INSERT ON messages FOR EACH ROW EXECUTE FUNCTION check_customer()`)
	t.Cleanup(func() { pool.Exec(context.Background(), `DROP FUNCTION check_customer CASCADE`) })

	try := func() *delivery.PartError {
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		_, err := messages.Prepare(ctx)
		failure, ok := errors.AsType[*delivery.PartError](err)
		if !ok {
			t.Fatalf("got error %v, want a broken part", err)
		}
		return failure
	}
	execute(t, pool, `UPDATE recipient_parts SET failures = 10`)
	if failure := try(); failure.Failures != 11 || failure.SetAside != 0 {
		t.Errorf("got %+v, want another attempt", failure)
	}
	execute(t, pool, `UPDATE recipient_parts SET retry_at = now(), failures = 64`)
	if failure := try(); failure.SetAside != 20 {
		t.Errorf("got %+v, want the end after an hour", failure)
	}
	assertRowCount(t, pool, "messages", 0)
}

func TestAShutdownIsNoFailure(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 20)
	approveOnly(t, pool)
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := NewMessages(pool).Prepare(stopped); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v", err)
	}
	assertRowCount(t, pool, "recipient_parts WHERE failures = 0", 1)
}

func TestAStopDoesNotWaitForPeopleWhoWereSetAside(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 20)
	breakPeople(t, pool, `phone = 'k7'`)
	id := approveOnly(t, pool)
	stop(t, pool, id)
	execute(t, pool, `UPDATE recipient_parts SET failures = 2`)
	if prepared, failure := failToPrepare(t, pool); prepared.Cancelled != 19 || failure.SetAside != 1 {
		t.Errorf("got %+v and %+v", prepared, failure)
	}
	cancelAll(t, NewMessages(pool))
	assertRowCount(t, pool, "campaigns WHERE stop_completed_at IS NOT NULL", 1)
	if got := progressOf(t, pool, id); !got.Finished || got.SMS.Skipped != 19 || got.SMS.Failed != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestErrorsAreStoredWithoutValues(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 5)
	approveOnly(t, pool)
	execute(t, pool, `UPDATE recipient_parts SET customer_ids = customer_ids || customer_ids[1]`)
	_, failure := failToPrepare(t, pool)
	var stored string
	if err := pool.QueryRow(t.Context(), `SELECT last_error FROM recipient_parts`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored, "23505: duplicate key") || strings.Contains(stored, "(") {
		t.Errorf("stored %q for %v", stored, failure.Cause)
	}
	// A rollback refuses to go on with such a part, and the next test begins with one.
	execute(t, pool, `DELETE FROM recipient_parts`)
}
