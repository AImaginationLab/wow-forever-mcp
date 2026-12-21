package orderbook

import "math"

// planBudget bounds the exact search: lots x (units + 1) table cells.
const planBudget = 4_000_000

// minPlanLots is the fewest lots the bounded search considers.
const minPlanLots = 16

// pricedLot is a lot with the unit price of its tier.
type pricedLot struct {
	Lot
	Unit int64
}

// CostToBuy finds the cheapest way to get at least n units. Commodity units
// are divisible; a regular auction (lot) is bought whole at its exact buyout,
// so the plan may buy more than n. When too little is listed it buys
// everything and reports ShortBy.
//
// The search is exact (a 0/1 knapsack over lots, with divisible units filled
// cheapest first) when lots x (n+1) <= planBudget. Otherwise it searches over
// the cheapest lots that fit the budget and keeps the better of that plan and
// buying in strict price order, so it is never worse than the price-order walk.
func (b Book) CostToBuy(n int64) Cost {
	if n <= 0 {
		return Cost{Wanted: n}
	}
	if total := b.Quantity(); total < n {
		c := b.buyAll()
		c.Wanted, c.ShortBy = n, n-total
		return c
	}
	greedy := b.greedy(n)
	lots := b.lots()
	if len(lots) == 0 || n+1 > planBudget/minPlanLots {
		return greedy // divisible only: price order is optimal; or too large to search
	}
	if k := planBudget / (n + 1); int64(len(lots)) > k {
		lots = lots[:max(k, minPlanLots)]
	}
	if plan, ok := b.exact(n, lots); ok && plan.Total < greedy.Total {
		return plan
	}
	return greedy
}

// greedy buys in strict price order: at each price, divisible units first,
// then whole lots, smallest first.
func (b Book) greedy(n int64) Cost {
	c := Cost{Wanted: n}
	for _, t := range b {
		if c.Bought >= n {
			break
		}
		if take := min(t.Qty-t.lotQty(), n-c.Bought); take > 0 {
			c.Bought += take
			c.Total += take * t.Unit
			c.MaxUnit = t.Unit
		}
		for _, l := range t.lots {
			if c.Bought >= n {
				break
			}
			c.Bought += l.Qty
			c.Total += l.Price
			c.MaxUnit = t.Unit
		}
	}
	return c.finish()
}

// buyAll is the cost of every listing.
func (b Book) buyAll() Cost {
	c := Cost{}
	for _, t := range b {
		c.Bought += t.Qty
		c.Total += b.tierCost(t)
		c.MaxUnit = t.Unit
	}
	c.Wanted = c.Bought
	return c.finish()
}

func (b Book) tierCost(t Tier) int64 {
	total := (t.Qty - t.lotQty()) * t.Unit
	for _, l := range t.lots {
		total += l.Price
	}
	return total
}

// CostAtOrBelow is the exact cost of every listing at or below unit.
func (b Book) CostAtOrBelow(unit int64) int64 {
	var total int64
	for _, t := range b {
		if t.Unit > unit {
			break
		}
		total += b.tierCost(t)
	}
	return total
}

// lots lists every lot, cheapest unit price first, smallest first per price.
func (b Book) lots() []pricedLot {
	var out []pricedLot
	for _, t := range b {
		for _, l := range t.lots {
			out = append(out, pricedLot{Lot: l, Unit: t.Unit})
		}
	}
	return out
}

// exact solves the plan over the given lots plus every divisible unit.
// best[c] is the cheapest set of lots covering exactly c units (c < n) or at
// least n units (c == n); divisible units cheapest first fill the rest.
func (b Book) exact(n int64, lots []pricedLot) (Cost, bool) {
	N := int(n)
	cost := make([]int64, N+1)
	units := make([]int64, N+1)
	maxU := make([]int64, N+1)
	for i := range cost {
		cost[i] = math.MaxInt64
	}
	cost[0] = 0
	for _, l := range lots {
		for c := N - 1; c >= 0; c-- { // descending: each lot used at most once
			if cost[c] == math.MaxInt64 {
				continue
			}
			nc := N
			if l.Qty < int64(N-c) {
				nc = c + int(l.Qty)
			}
			if v := cost[c] + l.Price; v < cost[nc] {
				cost[nc], units[nc], maxU[nc] = v, units[c]+l.Qty, max(maxU[c], l.Unit)
			}
		}
	}
	divCost, divMax := b.divisible(n)
	best, found := Cost{Wanted: n}, false
	for c := 0; c <= N; c++ {
		k := N - c
		if cost[c] == math.MaxInt64 || k >= len(divCost) {
			continue
		}
		v := cost[c] + divCost[k]
		if !found || v < best.Total || (v == best.Total && units[c]+int64(k) < best.Bought) {
			best = Cost{Wanted: n, Bought: units[c] + int64(k), Total: v, MaxUnit: max(maxU[c], divMax[k])}
			found = true
		}
	}
	return best.finish(), found
}

// divisible returns the cost and highest unit price of the cheapest k
// divisible units, for k up to min(n, all divisible units).
func (b Book) divisible(n int64) (cost, maxUnit []int64) {
	cost, maxUnit = []int64{0}, []int64{0}
	for _, t := range b {
		for range t.Qty - t.lotQty() {
			if int64(len(cost)) > n {
				return cost, maxUnit
			}
			cost = append(cost, cost[len(cost)-1]+t.Unit)
			maxUnit = append(maxUnit, t.Unit)
		}
	}
	return cost, maxUnit
}

func (c Cost) finish() Cost {
	if c.Bought > 0 {
		c.AvgUnit = (c.Total + c.Bought/2) / c.Bought
	}
	c.ShortBy = max(c.Wanted-c.Bought, 0)
	return c
}
