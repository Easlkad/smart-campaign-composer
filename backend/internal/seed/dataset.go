// Package seed generates fake customers with realistic shopping behaviour.
package seed

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// Dataset mirrors the database tables that the seed command fills.
type Dataset struct {
	Customers  []Customer
	Consents   []Consent
	Products   []Product
	Carts      []Cart
	CartItems  []CartItem
	Orders     []Order
	OrderItems []OrderItem
}

type Customer struct {
	ID        pgtype.UUID
	FirstName string
	LastName  string
	Email     string
	Phone     string
	City      string
	Language  string
	CreatedAt time.Time
}

type Consent struct {
	CustomerID pgtype.UUID
	Channel    string
	Granted    bool
	UpdatedAt  time.Time
}

type Product struct {
	ID         pgtype.UUID
	Name       string
	Category   string
	PriceKurus int64
}

type Cart struct {
	ID         pgtype.UUID
	CustomerID pgtype.UUID
	CreatedAt  time.Time
}

type CartItem struct {
	CartID    pgtype.UUID
	ProductID pgtype.UUID
	Quantity  int32
	AddedAt   time.Time
}

type Order struct {
	ID         pgtype.UUID
	CustomerID pgtype.UUID
	OrderedAt  time.Time
}

type OrderItem struct {
	OrderID        pgtype.UUID
	ProductID      pgtype.UUID
	Quantity       int32
	UnitPriceKurus int64
}
