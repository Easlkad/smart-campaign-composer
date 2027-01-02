package eval

import (
	_ "embed"
	"slices"

	"smart-campaign-composer/internal/delivery"
)

//go:embed shoppers.json
var shoppers []byte

// everyone stands for all shoppers who are not deleted, in the expected people
// of a case.
const everyone = "everyone"

// Shopper is a customer who never changes, so a person can say who belongs to
// a brief. Many of them miss a brief by a day, a lira or an order.
//
// Days are counted back from the start of the eval.
type Shopper struct {
	ID         string                    `json:"id"`
	City       string                    `json:"city"`
	Language   string                    `json:"language"`
	MemberDays int                       `json:"member_days"`
	Deleted    bool                      `json:"deleted"`
	Carts      []ShopperCart             `json:"carts"`
	Orders     []ShopperOrder            `json:"orders"`
	Consents   map[delivery.Channel]bool `json:"consents"`
	// Withdraws are the consents that end after the approval and before the
	// sending.
	Withdraws []delivery.Channel `json:"withdraws"`
}

type ShopperCart struct {
	Days     int    `json:"days"`
	Category string `json:"category"`
}

type ShopperOrder struct {
	Days  int           `json:"days"`
	Items []ShopperItem `json:"items"`
}

type ShopperItem struct {
	Category  string `json:"category"`
	AmountTRY int64  `json:"amount_try"`
}

func LoadShoppers() ([]Shopper, error) { return loadCases[Shopper](shoppers) }

// mayBeQueued says what the shopper wants at the moment of the approval.
func (s Shopper) mayBeQueued(channel delivery.Channel) bool {
	return s.Consents[channel] && !s.Deleted
}

// mayReceive says what the shopper wants at the moment of sending.
func (s Shopper) mayReceive(channel delivery.Channel) bool {
	return s.mayBeQueued(channel) && !slices.Contains(s.Withdraws, channel)
}
