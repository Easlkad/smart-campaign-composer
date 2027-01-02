package postgres

import (
	"fmt"
	"strings"
	"time"

	"smart-campaign-composer/internal/segment"
)

const kurusPerTRY = 100

// segmentFilter turns a rule into a SQL expression about the customer row "c".
// Every value from the rule becomes a query argument; only text written in
// this file ever reaches the SQL itself.
type segmentFilter struct {
	asOf time.Time
	args []any
}

// buildSegmentFilter returns the expression and the arguments it refers to.
// Deleted customers are in no segment.
//
// Periods such as "the last 30 days" are counted back from asOf. Activity
// after asOf counts as well, so asking again later about an approved campaign
// notices a new order, while nobody drops out only because time has passed.
func buildSegmentFilter(rule segment.Rule, asOf time.Time) (string, []any, error) {
	filter := &segmentFilter{asOf: asOf}
	expression, err := filter.rule(rule)
	return expression, filter.args, err
}

func (f *segmentFilter) rule(rule segment.Rule) (string, error) {
	expression, err := f.all(rule.Conditions)
	if err != nil {
		return "", err
	}
	expression = notDeleted + "\nAND " + expression
	if len(rule.AnyOf) == 0 {
		return expression, nil
	}
	groups, err := f.each(rule.AnyOf)
	if err != nil {
		return "", err
	}
	return expression + "\nAND (" + strings.Join(groups, "\nOR ") + ")", nil
}

// buildGroupFilters returns one expression for each group.
func buildGroupFilters(groups []segment.Group, asOf time.Time) ([]string, []any, error) {
	filter := &segmentFilter{asOf: asOf}
	expressions, err := filter.each(groups)
	return expressions, filter.args, err
}

func (f *segmentFilter) each(groups []segment.Group) ([]string, error) {
	var expressions []string
	for _, group := range groups {
		conditions, err := f.all(group.Conditions)
		if err != nil {
			return nil, err
		}
		expressions = append(expressions, "("+conditions+")")
	}
	return expressions, nil
}

func (f *segmentFilter) all(conditions []segment.Condition) (string, error) {
	expressions := []string{"true"}
	for _, condition := range conditions {
		expression, err := f.condition(condition)
		if err != nil {
			return "", err
		}
		expressions = append(expressions, expression)
	}
	return strings.Join(expressions, "\nAND "), nil
}

func (f *segmentFilter) condition(condition segment.Condition) (string, error) {
	switch c := condition.(type) {
	case segment.City:
		return "c.city = ANY(" + f.arg(c.Cities) + ")", nil
	case segment.Carts:
		return f.carts(c), nil
	case segment.Orders:
		return f.orders(c), nil
	case segment.TotalSpent:
		return f.totalSpent(c), nil
	case segment.Membership:
		return f.inRange("extract(day FROM "+f.arg(f.asOf)+"::timestamptz - c.created_at)", c.Days), nil
	default:
		return "", fmt.Errorf("no SQL for condition type %q", condition.Type())
	}
}

func (f *segmentFilter) carts(c segment.Carts) string {
	return f.rowsInRange(`FROM carts
	WHERE carts.customer_id = c.id AND EXISTS (
		SELECT 1 FROM cart_items i
		WHERE i.cart_id = carts.id AND i.added_at >= `+f.daysAgo(c.WithinDays)+f.inCategory(c.Category)+`)`, c.Count)
}

func (f *segmentFilter) orders(c segment.Orders) string {
	return f.rowsInRange(`FROM orders
	WHERE orders.customer_id = c.id AND orders.ordered_at >= `+f.daysAgo(c.WithinDays)+` AND EXISTS (
		SELECT 1 FROM order_items i
		WHERE i.order_id = orders.id`+f.inCategory(c.Category)+`)`, c.Count)
}

func (f *segmentFilter) totalSpent(c segment.TotalSpent) string {
	total := `(SELECT coalesce(sum(i.quantity * i.unit_price_kurus), 0)
	FROM orders JOIN order_items i ON i.order_id = orders.id
	WHERE orders.customer_id = c.id AND orders.ordered_at >= ` + f.daysAgo(c.WithinDays) + `)`
	return f.inRange(total, inKurus(c.AmountTRY))
}

func (f *segmentFilter) daysAgo(days int) string {
	return f.arg(f.asOf) + "::timestamptz - make_interval(days => " + f.arg(days) + ")"
}

func (f *segmentFilter) inCategory(category string) string {
	if category == "" {
		return ""
	}
	return " AND i.product_id IN (SELECT id FROM products WHERE category = " + f.arg(category) + ")"
}

// rowsInRange compares the number of rows. "At least one" and "none", which
// are in nearly every brief, can stop at the first row. With 500,000 customers
// that is four to eight times as fast as counting.
func (f *segmentFilter) rowsInRange(from string, count segment.Range) string {
	switch {
	case count.Max != nil && *count.Max == 0:
		return "NOT EXISTS (SELECT 1 " + from + ")"
	case count.Max == nil && count.Min != nil && *count.Min == 1:
		return "EXISTS (SELECT 1 " + from + ")"
	default:
		return f.inRange("(SELECT count(*) "+from+")", count)
	}
}

func (f *segmentFilter) inRange(expression string, r segment.Range) string {
	switch {
	case r.Min != nil && r.Max != nil:
		return expression + " BETWEEN " + f.arg(*r.Min) + "::bigint AND " + f.arg(*r.Max) + "::bigint"
	case r.Min != nil:
		return expression + " >= " + f.arg(*r.Min) + "::bigint"
	default:
		return expression + " <= " + f.arg(*r.Max) + "::bigint"
	}
}

// arg stores a value and returns its placeholder, such as $3.
func (f *segmentFilter) arg(value any) string {
	f.args = append(f.args, value)
	return fmt.Sprintf("$%d", len(f.args))
}

func inKurus(amountTRY segment.Range) segment.Range {
	return segment.Range{Min: toKurus(amountTRY.Min), Max: toKurus(amountTRY.Max)}
}

func toKurus(amountTRY *int64) *int64 {
	if amountTRY == nil {
		return nil
	}
	kurus := *amountTRY * kurusPerTRY
	return &kurus
}
