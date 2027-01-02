package shop

import (
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"smart-campaign-composer/internal/eval"
	"smart-campaign-composer/internal/seed"
)

// datasetOf also remembers the ID and the addresses of every shopper.
func (s *Shop) datasetOf(shoppers []eval.Shopper, now time.Time) seed.Dataset {
	b := &builder{now: now, products: map[string]pgtype.UUID{}}
	for i, shopper := range shoppers {
		id, phone, email := newID(customerKind, i), fmt.Sprintf("+90500%07d", i), shopper.ID+"@shop.example"
		for _, key := range []string{id.String(), phone, email} {
			s.shopperOf[key] = shopper.ID
		}
		b.dataset.Customers = append(b.dataset.Customers, seed.Customer{
			ID: id, FirstName: shopper.ID, LastName: "Shopper", Email: email, Phone: phone,
			City: shopper.City, Language: shopper.Language, CreatedAt: b.daysAgo(shopper.MemberDays),
		})
		for channel, granted := range shopper.Consents {
			b.dataset.Consents = append(b.dataset.Consents, seed.Consent{
				CustomerID: id, Channel: string(channel), Granted: granted, UpdatedAt: b.daysAgo(shopper.MemberDays),
			})
		}
		b.addShopping(id, shopper)
	}
	return b.dataset
}

type builder struct {
	now      time.Time
	products map[string]pgtype.UUID
	dataset  seed.Dataset
}

// daysAgo is an hour earlier, so a whole number of days has passed even at the
// beginning of a long eval.
func (b *builder) daysAgo(days int) time.Time {
	return b.now.AddDate(0, 0, -days).Add(-time.Hour)
}

func (b *builder) addShopping(customer pgtype.UUID, shopper eval.Shopper) {
	for _, cart := range shopper.Carts {
		id := newID(cartKind, len(b.dataset.Carts))
		b.dataset.Carts = append(b.dataset.Carts, seed.Cart{ID: id, CustomerID: customer, CreatedAt: b.daysAgo(cart.Days)})
		b.dataset.CartItems = append(b.dataset.CartItems, seed.CartItem{
			CartID: id, ProductID: b.productIn(cart.Category), Quantity: 1, AddedAt: b.daysAgo(cart.Days),
		})
	}
	for _, order := range shopper.Orders {
		id := newID(orderKind, len(b.dataset.Orders))
		b.dataset.Orders = append(b.dataset.Orders, seed.Order{ID: id, CustomerID: customer, OrderedAt: b.daysAgo(order.Days)})
		for _, item := range order.Items {
			b.dataset.OrderItems = append(b.dataset.OrderItems, seed.OrderItem{
				OrderID: id, ProductID: b.productIn(item.Category), Quantity: 1, UnitPriceKurus: item.AmountTRY * kurusPerTRY,
			})
		}
	}
}

// productIn returns the only product of the category.
func (b *builder) productIn(category string) pgtype.UUID {
	id, known := b.products[category]
	if !known {
		id = newID(productKind, len(b.products))
		b.products[category] = id
		b.dataset.Products = append(b.dataset.Products, seed.Product{ID: id, Name: category, Category: category, PriceKurus: kurusPerTRY})
	}
	return id
}
