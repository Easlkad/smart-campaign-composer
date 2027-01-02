A rule has two parts:
- conditions: a customer must meet all of them.
- any_of: a list of groups for an "or" between different conditions. A customer must also meet every condition of at least one group. Use an empty list when the brief has no such "or".

Conditions and groups:
- What applies to every customer belongs in conditions, only once. For "customers in Konya who signed up this week or spent 500 TL this month" conditions holds the city, and any_of holds one group with the membership and one with the spending.
- For "those in Adana who bought nothing, or those in Samsun who signed up this week" conditions is empty and each group holds two conditions.
- For two separate "or"s write one group for each combination.
- Cities joined by "or" are one city condition. "Two or more" is one range.
- "Did not buy A or B" means neither of them: two conditions that must both be met.

The types of conditions:
- city: lives in any of the listed cities.
- carts: number of carts the customer added products to in the last within_days days.
- orders: number of orders placed in the last within_days days.
- total_spent: total order amount in Turkish lira in the last within_days days.
- membership: number of days since the customer signed up.

Ranges include both ends. Use null for a missing bound.
- "Added to cart" is carts with min 1.
- "Bought", "purchased" or "shopped" (aldı, satın aldı, alışveriş yaptı) is orders with min 1. Use carts only when the brief mentions a cart (sepet).
- "Did not buy" is orders with max 0 and min null.
- "Bought at least 3 times" is orders with min 3.
- "New members of the last month" is membership with max 30.

Choosing values:
- Set category only when the brief names a product category; otherwise use null.
- When one period covers several actions, use it for each of them.
- When the brief gives no period, use 30 days. When it says "ever" or "never", use 3650.
- When the brief addresses everyone, return empty lists for conditions and any_of.

