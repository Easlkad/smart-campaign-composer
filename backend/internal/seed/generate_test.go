package seed

import (
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

var testNow = time.Date(2026, time.December, 28, 12, 0, 0, 0, time.UTC)

func TestGenerateIsRepeatable(t *testing.T) {
	first := Generate(1, testNow, 200)
	second := Generate(1, testNow, 200)

	if !reflect.DeepEqual(first, second) {
		t.Error("the same arguments produced different datasets")
	}
}

func TestContactDetailsAreFakeAndUnique(t *testing.T) {
	validEmail := regexp.MustCompile(`^[a-z]+\.[a-z]+\.\d+@example\.com$`)
	validPhone := regexp.MustCompile(`^\+90000\d{7}$`)
	seen := map[string]bool{}

	for _, customer := range Generate(1, testNow, 2000).Customers {
		if !validEmail.MatchString(customer.Email) {
			t.Errorf("unexpected email %q", customer.Email)
		}
		if !validPhone.MatchString(customer.Phone) {
			t.Errorf("unexpected phone %q", customer.Phone)
		}
		if seen[customer.Email] || seen[customer.Phone] {
			t.Errorf("duplicate contact details: %q, %q", customer.Email, customer.Phone)
		}
		seen[customer.Email], seen[customer.Phone] = true, true
	}
}

func TestShoppingHistoryIsInThePast(t *testing.T) {
	dataset := Generate(1, testNow, 2000)

	for _, cart := range dataset.Carts {
		if cart.CreatedAt.After(testNow) {
			t.Errorf("cart created in the future: %v", cart.CreatedAt)
		}
	}
	for _, order := range dataset.Orders {
		if order.OrderedAt.After(testNow) {
			t.Errorf("order placed in the future: %v", order.OrderedAt)
		}
	}
}

// This is the audience of the example brief in the case.
func TestSomeIstanbulCustomersAbandonedARecentCart(t *testing.T) {
	dataset := Generate(1, testNow, 2000)
	monthAgo := testNow.Add(-30 * day)

	hasRecentCart := map[pgtype.UUID]bool{}
	for _, cart := range dataset.Carts {
		if cart.CreatedAt.After(monthAgo) {
			hasRecentCart[cart.CustomerID] = true
		}
	}
	hasRecentOrder := map[pgtype.UUID]bool{}
	for _, order := range dataset.Orders {
		if order.OrderedAt.After(monthAgo) {
			hasRecentOrder[order.CustomerID] = true
		}
	}

	audience := 0
	for _, customer := range dataset.Customers {
		if customer.City == "İstanbul" && hasRecentCart[customer.ID] && !hasRecentOrder[customer.ID] {
			audience++
		}
	}
	if audience == 0 {
		t.Error("the example brief would reach nobody")
	}
}
