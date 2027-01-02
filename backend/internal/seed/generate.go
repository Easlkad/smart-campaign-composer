package seed

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	day              = 24 * time.Hour
	historyDays      = 180
	membershipDays   = 3 * 365
	maxItemsPerOrder = 3
)

// behaviour describes how a customer shops. Together the behaviours make
// sure that typical campaign segments are never empty.
type behaviour int

const (
	inactive      behaviour = iota // never used a cart
	cartAbandoner                  // recent cart, no order
	regularBuyer                   // orders spread over the whole history
	lapsedBuyer                    // ordered before, silent for the last two months
)

var behaviours = []weighted[behaviour]{
	{inactive, 20}, {cartAbandoner, 25}, {regularBuyer, 35}, {lapsedBuyer, 20},
}

type consentState int

const (
	neverAsked consentState = iota
	granted
	withdrawn
)

var consentStates = []weighted[consentState]{
	{granted, 70}, {withdrawn, 15}, {neverAsked, 15},
}

var channels = []string{"sms", "email"}

type generator struct {
	random  *rand.Rand
	now     time.Time
	dataset Dataset
}

// Generate returns the same dataset for the same arguments. All dates are
// relative to now, so "last 30 days" segments work whenever the seed runs.
func Generate(randomSeed uint64, now time.Time, customerCount int) Dataset {
	g := &generator{random: rand.New(rand.NewPCG(randomSeed, randomSeed)), now: now}

	g.addProducts()
	for number := 1; number <= customerCount; number++ {
		customer := g.addCustomer(number)
		g.addConsents(customer)
		g.addShoppingHistory(customer)
	}
	return g.dataset
}

func (g *generator) addProducts() {
	for _, product := range catalog {
		product.ID = g.newID(g.now)
		g.dataset.Products = append(g.dataset.Products, product)
	}
}

func (g *generator) addCustomer(number int) Customer {
	createdAt := g.daysAgo(0, membershipDays)
	firstName := pick(g.random, firstNames)
	lastName := pick(g.random, lastNames)

	customer := Customer{
		ID:        g.newID(createdAt),
		FirstName: firstName,
		LastName:  lastName,
		Email:     fakeEmail(firstName, lastName, number),
		Phone:     PhoneOf(number),
		City:      pickWeighted(g.random, cities),
		Language:  LanguageOf(number),
		CreatedAt: createdAt,
	}
	g.dataset.Customers = append(g.dataset.Customers, customer)
	return customer
}

func (g *generator) addConsents(customer Customer) {
	for _, channel := range channels {
		state := pickWeighted(g.random, consentStates)
		if state == neverAsked {
			continue
		}
		g.dataset.Consents = append(g.dataset.Consents, Consent{
			CustomerID: customer.ID,
			Channel:    channel,
			Granted:    state == granted,
			UpdatedAt:  g.momentSince(customer.CreatedAt),
		})
	}
}

func (g *generator) addShoppingHistory(customer Customer) {
	switch pickWeighted(g.random, behaviours) {
	case inactive:
	case cartAbandoner:
		if cartAt := g.daysAgo(0, 30); cartAt.After(customer.CreatedAt) {
			g.addCart(customer, cartAt, g.pickProducts())
		}
	case regularBuyer:
		for range 1 + g.random.IntN(5) {
			g.addPurchase(customer, g.daysAgo(0, historyDays))
		}
	case lapsedBuyer:
		for range 1 + g.random.IntN(2) {
			g.addPurchase(customer, g.daysAgo(60, historyDays))
		}
	}
}

// addPurchase records a cart and the order placed from it an hour later.
// It does nothing when the customer had not signed up yet.
func (g *generator) addPurchase(customer Customer, orderedAt time.Time) {
	cartAt := orderedAt.Add(-time.Hour)
	if cartAt.Before(customer.CreatedAt) {
		return
	}
	products := g.pickProducts()
	g.addCart(customer, cartAt, products)

	order := Order{ID: g.newID(orderedAt), CustomerID: customer.ID, OrderedAt: orderedAt}
	g.dataset.Orders = append(g.dataset.Orders, order)
	for _, product := range products {
		g.dataset.OrderItems = append(g.dataset.OrderItems, OrderItem{
			OrderID:        order.ID,
			ProductID:      product.ID,
			Quantity:       1,
			UnitPriceKurus: product.PriceKurus,
		})
	}
}

func (g *generator) addCart(customer Customer, createdAt time.Time, products []Product) {
	cart := Cart{ID: g.newID(createdAt), CustomerID: customer.ID, CreatedAt: createdAt}
	g.dataset.Carts = append(g.dataset.Carts, cart)
	for _, product := range products {
		g.dataset.CartItems = append(g.dataset.CartItems, CartItem{
			CartID:    cart.ID,
			ProductID: product.ID,
			Quantity:  1,
			AddedAt:   createdAt,
		})
	}
}

// pickProducts returns between one and maxItemsPerOrder different products.
func (g *generator) pickProducts() []Product {
	order := g.random.Perm(len(g.dataset.Products))
	products := make([]Product, 1+g.random.IntN(maxItemsPerOrder))
	for i := range products {
		products[i] = g.dataset.Products[order[i]]
	}
	return products
}

// daysAgo returns a random moment between the two ages.
func (g *generator) daysAgo(youngest, oldest int) time.Time {
	age := time.Duration(youngest) * day
	age += time.Duration(g.random.Int64N(int64(oldest-youngest) * int64(day)))
	return g.now.Add(-age)
}

func (g *generator) momentSince(start time.Time) time.Time {
	return start.Add(time.Duration(g.random.Int64N(int64(g.now.Sub(start)) + 1)))
}

// newID builds a UUIDv7 from the generator's own randomness. IDs made by the
// database would differ on every run.
func (g *generator) newID(at time.Time) pgtype.UUID {
	var id [16]byte
	binary.BigEndian.PutUint64(id[:8], uint64(at.UnixMilli())<<16|g.random.Uint64()&0xffff)
	binary.BigEndian.PutUint64(id[8:], g.random.Uint64())
	id[6] = id[6]&0x0f | 0x70 // version 7
	id[8] = id[8]&0x3f | 0x80 // RFC 9562 variant
	return pgtype.UUID{Bytes: id, Valid: true}
}

func pick[T any](random *rand.Rand, values []T) T {
	return values[random.IntN(len(values))]
}

func pickWeighted[T any](random *rand.Rand, options []weighted[T]) T {
	total := 0
	for _, option := range options {
		total += option.weight
	}

	remaining := random.IntN(total)
	for _, option := range options {
		if remaining < option.weight {
			return option.value
		}
		remaining -= option.weight
	}
	panic("unreachable: remaining is always below the total weight")
}

var emailCharacters = strings.NewReplacer(
	"ç", "c", "ğ", "g", "ı", "i", "ö", "o", "ş", "s", "ü", "u",
	"Ç", "c", "Ğ", "g", "İ", "i", "Ö", "o", "Ş", "s", "Ü", "u",
	" ", "",
)

// fakeEmail uses example.com, which is reserved and never delivers mail.
func fakeEmail(firstName, lastName string, number int) string {
	localPart := emailCharacters.Replace(firstName + "." + lastName)
	return fmt.Sprintf("%s.%d@example.com", strings.ToLower(localPart), number)
}

// LanguageOf does not use the random numbers, so the customers of an older
// seed can get the same language later. Some languages are rare, so that it is
// worth choosing which ones to write in.
func LanguageOf(number int) string {
	switch rest := number % 100; {
	case rest == 0 || rest == 12:
		return "de"
	case rest < 12:
		return "en"
	case rest == 13:
		return "fr"
	case rest == 14:
		return "es"
	case rest == 15:
		return "it"
	default:
		return "tr"
	}
}

// PhoneOf uses the area code 000, which is not assigned to anyone.
func PhoneOf(number int) string {
	return fmt.Sprintf("+90000%07d", number)
}
