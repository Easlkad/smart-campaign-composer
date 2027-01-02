package postgres

import (
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/segment"
)

func customerID(t *testing.T, pool *pgxpool.Pool, condition string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(t.Context(), `SELECT id FROM customers WHERE `+condition).Scan(&id); err != nil {
		t.Fatalf("find customer: %v", err)
	}
	return id
}

func deleteCustomer(t *testing.T, pool *pgxpool.Pool, condition string) string {
	t.Helper()
	id := customerID(t, pool, condition)
	if deleted, err := NewCustomers(pool).Delete(t.Context(), id); err != nil || !deleted {
		t.Fatalf("got %v, error %v, want a deleted customer", deleted, err)
	}
	return id
}

func TestDeletingACustomerRemovesOnlyPersonalData(t *testing.T) {
	pool := newSegmentTestPool(t)
	id := deleteCustomer(t, pool, `first_name = 'Bora'`)

	assertRowCount(t, pool, `customers WHERE id = '`+id+`' AND first_name || last_name || city = '' AND language IS NULL
		AND email = 'deleted:' || id AND phone = 'deleted:' || id AND deleted_at IS NOT NULL`, 1)
	assertRowCount(t, pool, `channel_consents WHERE granted AND customer_id = '`+id+`'`, 0)
	assertRowCount(t, pool, `orders WHERE customer_id = '`+id+`'`, 1)
	assertRowCount(t, pool, `customers WHERE deleted_at IS NULL AND first_name <> ''`, 3)
	// The same person may come back as a new customer.
	execute(t, pool, `INSERT INTO customers (first_name, last_name, email, phone, city) VALUES ('Bora', 'B', 'bora@example.com', '2', 'İzmir')`)
}

func TestDeletingACustomerAgainChangesNothing(t *testing.T) {
	pool := newSegmentTestPool(t)
	customers := NewCustomers(pool)
	id := customerID(t, pool, `first_name = 'Ada'`)

	var group sync.WaitGroup
	results := make([]bool, 8)
	for i := range results {
		group.Go(func() {
			var err error
			if results[i], err = customers.Delete(t.Context(), id); err != nil {
				t.Errorf("delete: %v", err)
			}
		})
	}
	group.Wait()
	if changes := len(slices.DeleteFunc(results, func(deleted bool) bool { return !deleted })); changes != 1 {
		t.Errorf("%d of the simultaneous calls deleted the customer, want 1", changes)
	}

	execute(t, pool, `UPDATE customers SET deleted_at = '2026-01-01' WHERE deleted_at IS NOT NULL;
		UPDATE channel_consents SET updated_at = '2026-01-01' WHERE NOT granted`)
	if deleted, err := customers.Delete(t.Context(), id); err != nil || deleted {
		t.Errorf("got %v, error %v, want nothing to do", deleted, err)
	}
	assertRowCount(t, pool, `customers WHERE deleted_at = '2026-01-01'`, 1)
	assertRowCount(t, pool, `channel_consents WHERE updated_at > '2026-01-02' AND NOT granted`, 0)
}

func TestUnknownCustomersAreReported(t *testing.T) {
	customers := NewCustomers(newSegmentTestPool(t))
	for _, id := range []string{"01a2d2c6-9c70-79c2-bdb2-c8db9dbd111e", "Ada", ""} {
		if _, err := customers.Delete(t.Context(), id); !errors.Is(err, ErrCustomerNotFound) {
			t.Errorf("%q: got error %v", id, err)
		}
	}
}

func TestADeletedCustomerCannotKeepPersonalData(t *testing.T) {
	pool := newSegmentTestPool(t)
	for _, change := range []string{
		`SET deleted_at = now() WHERE first_name = 'Ada'`,
		`SET first_name = 'Bora' WHERE deleted_at IS NOT NULL`,
	} {
		if change[4] == 'f' {
			deleteCustomer(t, pool, `first_name = 'Bora'`)
		}
		if _, err := pool.Exec(t.Context(), `UPDATE customers `+change); err == nil {
			t.Errorf("accepted: %s", change)
		}
	}
}

// Even a consent that comes back by mistake does not bring the customer back.
func TestDeletedCustomersAreInNoQuery(t *testing.T) {
	pool := newSegmentTestPool(t)
	segments, campaigns := NewSegments(pool), NewCampaigns(pool)
	everybody := segment.Rule{}
	id := deleteCustomer(t, pool, `first_name = 'Derya'`)
	execute(t, pool, `UPDATE channel_consents SET granted = true WHERE customer_id = '`+id+`'`)

	rules := map[string]segment.Rule{
		"everybody": everybody,
		"groups": {AnyOf: []segment.Group{
			{Conditions: []segment.Condition{segment.Orders{Count: segment.AtLeast(1), WithinDays: 30}}},
			{Conditions: []segment.Condition{segment.Carts{Count: segment.AtLeast(1), WithinDays: 90}}},
		}},
	}
	for name, rule := range rules {
		audience, err := segments.CountAudience(t.Context(), rule)
		if err != nil || audience.Total != 3 || audience.Email != 2 {
			t.Errorf("audience of %s: got %+v, error %v, want 3 people and 2 emails", name, audience, err)
		}
	}
	overlaps, err := segments.CountOverlaps(t.Context(), []segment.Group{{}})
	if err != nil || len(overlaps) != 1 || !reflect.DeepEqual(overlaps[0], segment.Overlap{Meets: []bool{true}, Customers: 3}) {
		t.Errorf("overlaps: got %+v, error %v", overlaps, err)
	}
	vocabulary, err := segments.Vocabulary(t.Context())
	if err != nil || !slices.Equal(vocabulary.Cities, []string{"İstanbul"}) {
		t.Errorf("cities: got %v, error %v", vocabulary.Cities, err)
	}
	samples, err := segments.SampleRecipients(t.Context(), everybody, content.Readers{Language: "tr", MainLanguage: "tr", Languages: []string{"tr", "en"}}, 10)
	if err != nil || len(samples) != 2 || slices.ContainsFunc(samples, func(sample content.Recipient) bool { return sample.FirstName == "" }) {
		t.Errorf("samples: got %+v, error %v", samples, err)
	}
	draft := createCampaign(t, campaigns, testDraft())
	counts, err := campaigns.CountVariants(t.Context(), draft)
	if err != nil || counts.A.People+counts.B.People != 2 {
		t.Errorf("variants: got %+v, error %v, want 2 people", counts, err)
	}
	if _, err := campaigns.Approve(t.Context(), draft.ID, testUser, campaign.Approval{Version: 1}); err != nil {
		t.Fatal(err)
	}
	assertRowCount(t, pool, `recipient_parts WHERE '`+id+`' = ANY (customer_ids)`, 0)
}

func TestACustomerIsDeletedAfterTheApproval(t *testing.T) {
	const people = 20
	for _, tt := range []struct {
		name     string
		prepared bool
	}{{"before the message is written", false}, {"while the message waits", true}} {
		t.Run(tt.name, func(t *testing.T) {
			pool := newSegmentTestPool(t)
			campaigns, messages := NewCampaigns(pool), NewMessages(pool)
			addCustomersFromRize(t, pool, people)
			id := approveOnly(t, pool)
			if tt.prepared {
				prepareAll(t, pool)
			}
			approved, err := campaigns.Get(t.Context(), id)
			if err != nil {
				t.Fatal(err)
			}
			before, err := campaigns.CountVariants(t.Context(), approved)
			if err != nil {
				t.Fatal(err)
			}

			deleteCustomer(t, pool, `phone = 'k7'`)
			prepareAll(t, pool)
			for range people {
				for _, message := range claim(t, messages, delivery.SMS) {
					if message.Recipient.FirstName == "" || message.To == "k7" {
						t.Errorf("the deleted customer would get %+v", message)
					}
					finish(t, messages, message, delivery.Result{Status: delivery.Sent})
				}
			}

			got := progressOf(t, pool, id)
			if !got.Finished || got.SMS.Sent != people-1 || got.SMS.Skipped != 1 || got.SMS.Reasons[delivery.ReasonCustomerDeleted] != 1 {
				t.Errorf("got %+v, want one skipped", got)
			}
			after, err := campaigns.CountVariants(t.Context(), approved)
			if err != nil || after != before {
				t.Errorf("the statistics changed from %+v to %+v, error %v", before, after, err)
			}
		})
	}
}

func TestSentMessagesStaySentAfterTheDeletion(t *testing.T) {
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	approveFor(t, pool)
	for _, message := range claim(t, messages, delivery.SMS) {
		finish(t, messages, message, delivery.Result{Status: delivery.Sent})
	}
	id := deleteCustomer(t, pool, `first_name = 'Ada'`)
	assertRowCount(t, pool, `messages WHERE channel = 'sms' AND status = 'sent' AND customer_id = '`+id+`'`, 1)
}

func TestTheRowOfACustomerWithMessagesStaysProtected(t *testing.T) {
	pool := newSegmentTestPool(t)
	approveFor(t, pool)
	id := deleteCustomer(t, pool, `first_name = 'Ada'`)
	execute(t, pool, `DELETE FROM channel_consents; DELETE FROM cart_items; DELETE FROM carts`)
	if _, err := pool.Exec(t.Context(), `DELETE FROM customers WHERE id = $1`, id); err == nil {
		t.Error("the messages lost their customer")
	}
}

func TestADeletionOutlivesARollback(t *testing.T) {
	pool := newSegmentTestPool(t)
	id := deleteCustomer(t, pool, `first_name = 'Ada'`)
	migrator := newTestMigrator(t)
	if _, err := migrator.DownTo(t.Context(), 18); err != nil {
		t.Fatal(err)
	}
	assertRowCount(t, pool, `channel_consents WHERE granted AND customer_id = '`+id+`'`, 0)
	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertRowCount(t, pool, `customers WHERE deleted_at IS NOT NULL AND id = '`+id+`'`, 1)
}
