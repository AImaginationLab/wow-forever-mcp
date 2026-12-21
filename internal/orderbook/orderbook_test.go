package orderbook

import (
	"testing"
)

func book(listings ...[2]int64) Book {
	var b Builder
	for _, l := range listings {
		b.Add(l[0], l[1])
	}
	return b.Book()
}

func TestBuilderMergesAndSorts(t *testing.T) {
	b := book([2]int64{120, 5}, [2]int64{100, 10}, [2]int64{100, 2}, [2]int64{500, 1})
	want := Book{{Unit: 100, Qty: 12, Auctions: 2}, {Unit: 120, Qty: 5, Auctions: 1}, {Unit: 500, Qty: 1, Auctions: 1}}
	if len(b) != len(want) {
		t.Fatalf("book = %+v", b)
	}
	for i := range want {
		if !same(b[i], want[i]) {
			t.Errorf("tier %d = %+v, want %+v", i, b[i], want[i])
		}
	}
	if b.Quantity() != 18 || b.Auctions() != 4 {
		t.Errorf("totals: %d units, %d auctions", b.Quantity(), b.Auctions())
	}
}

func TestUnknownPricesNeverCount(t *testing.T) {
	var bl Builder
	bl.Add(0, 50)  // no price
	bl.Add(-5, 1)  // nonsense
	bl.Add(100, 0) // no quantity: counts as one unit
	b := bl.Book()
	if b.Quantity() != 1 || b.Auctions() != 1 {
		t.Errorf("book = %+v", b)
	}
	if bl.Skipped() != 2 {
		t.Errorf("skipped = %d, want 2", bl.Skipped())
	}
	var empty Book
	if _, ok := empty.Cheapest(); ok {
		t.Error("empty book has no cheapest price")
	}
	if _, ok := empty.Market(); ok {
		t.Error("empty book has no market price")
	}
	if _, ok := empty.Median(); ok {
		t.Error("empty book has no median")
	}
	c := empty.CostToBuy(3)
	if c.Known() || c.ShortBy != 3 || c.Bought != 0 {
		t.Errorf("cost on empty book = %+v", c)
	}
}

func TestMarketPrice5Percent(t *testing.T) {
	cases := []struct {
		name string
		b    Book
		want int64
	}{
		// 100 units: threshold ceil(5) = 5. 4 cheap units do not reach it.
		{"bait ignored", book([2]int64{10, 4}, [2]int64{200, 96}), 200},
		// Exactly 5 cheap units reach it.
		{"boundary reached", book([2]int64{10, 5}, [2]int64{200, 95}), 10},
		// 10 units: ceil(0.5) = 1, so the cheapest.
		{"small book", book([2]int64{30, 1}, [2]int64{40, 9}), 30},
		// 21 units: ceil(1.05) = 2.
		{"ceil", book([2]int64{30, 1}, [2]int64{40, 20}), 40},
		{"single", book([2]int64{77, 1}), 77},
	}
	for _, c := range cases {
		got, ok := c.b.Market()
		if !ok || got != c.want {
			t.Errorf("%s: market = %d (%v), want %d", c.name, got, ok, c.want)
		}
	}
}

func TestMedianWeighted(t *testing.T) {
	cases := []struct {
		b    Book
		want int64
	}{
		{book([2]int64{100, 1}), 100},
		{book([2]int64{100, 1}, [2]int64{200, 1}), 100},
		{book([2]int64{100, 1}, [2]int64{200, 3}), 200},
		{book([2]int64{100, 12}, [2]int64{120, 5}, [2]int64{500, 1}), 100},
	}
	for _, c := range cases {
		if got, _ := c.b.Median(); got != c.want {
			t.Errorf("median(%+v) = %d, want %d", c.b, got, c.want)
		}
	}
}

func TestCostToBuy(t *testing.T) {
	b := book([2]int64{100, 3}, [2]int64{150, 2}, [2]int64{1000, 1})
	c := b.CostToBuy(4)
	if !c.Known() || c.Total != 450 || c.Bought != 4 || c.MaxUnit != 150 || c.AvgUnit != 113 || c.ShortBy != 0 {
		t.Errorf("buy 4 = %+v", c)
	}
	c = b.CostToBuy(10)
	if c.Known() || c.Total != 1600 || c.Bought != 6 || c.ShortBy != 4 || c.MaxUnit != 1000 {
		t.Errorf("buy 10 = %+v", c)
	}
	if c := b.CostToBuy(0); c.Bought != 0 || c.Total != 0 || !c.Known() {
		t.Errorf("buy 0 = %+v", c)
	}
}

func TestAtOrBelow(t *testing.T) {
	b := book([2]int64{100, 3}, [2]int64{150, 2}, [2]int64{1000, 1})
	if q, a := b.AtOrBelow(150); q != 5 || a != 2 {
		t.Errorf("at or below 150: %d units, %d auctions", q, a)
	}
	if q, _ := b.AtOrBelow(99); q != 0 {
		t.Errorf("at or below 99: %d", q)
	}
}

func TestMerge(t *testing.T) {
	a := book([2]int64{100, 1}, [2]int64{300, 1})
	b := book([2]int64{100, 2}, [2]int64{200, 1})
	m := Merge(a, b, nil)
	want := Book{{Unit: 100, Qty: 3, Auctions: 2}, {Unit: 200, Qty: 1, Auctions: 1}, {Unit: 300, Qty: 1, Auctions: 1}}
	if len(m) != 3 || !same(m[0], want[0]) || !same(m[1], want[1]) || !same(m[2], want[2]) {
		t.Errorf("merge = %+v", m)
	}
	if len(a) != 2 || a[0].Qty != 1 {
		t.Error("merge must not modify its inputs")
	}
}

func TestAfterCut(t *testing.T) {
	cases := map[int64]int64{0: 0, 1: 1, 10: 10, 20: 19, 100: 95, 12345: 11728, 99: 94}
	for in, want := range cases {
		if got := AfterCut(in); got != want {
			t.Errorf("AfterCut(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestTop(t *testing.T) {
	b := book([2]int64{1, 1}, [2]int64{2, 1}, [2]int64{3, 1})
	if got := b.Top(2); len(got) != 2 || got[1].Unit != 2 {
		t.Errorf("Top(2) = %+v", got)
	}
	if got := b.Top(10); len(got) != 3 {
		t.Errorf("Top(10) = %+v", got)
	}
}

func same(a, b Tier) bool { return a.Unit == b.Unit && a.Qty == b.Qty && a.Auctions == b.Auctions }

func TestRegularAuctionsAreIndivisible(t *testing.T) {
	var lot Builder
	lot.AddLot(500, 5) // one auction: 5 units for 500 (100 each)
	lot.Add(120, 3)    // commodities, divisible
	b := lot.Book()
	// 2 units: 2 x 120 = 240 beats the whole lot of 5 for 500.
	if c := b.CostToBuy(2); c.Bought != 2 || c.Total != 240 || c.MaxUnit != 120 || c.ShortBy != 0 {
		t.Errorf("need 2: %+v", c)
	}
	if c := b.CostToBuy(7); c.Bought != 7 || c.Total != 740 || c.MaxUnit != 120 {
		t.Errorf("need 7: %+v", c)
	}

	var mixed Builder
	mixed.Add(100, 2)
	mixed.AddLot(500, 5)
	m := mixed.Book()
	if c := m.CostToBuy(2); c.Bought != 2 || c.Total != 200 {
		t.Errorf("need 2: %+v", c)
	}
	// 3 units: the lot of 5 alone (500) beats 2 units + the lot (700).
	if c := m.CostToBuy(3); c.Bought != 5 || c.Total != 500 {
		t.Errorf("need 3: %+v", c)
	}

	var exact Builder
	exact.AddLot(20001, 2) // unit 10000 rounded down, but the buyout is paid exactly
	if c := exact.Book().CostToBuy(1); c.Total != 20001 || c.Bought != 2 {
		t.Errorf("exact buyout: %+v", c)
	}
	if c := Merge(exact.Book(), nil).CostToBuy(1); c.Total != 20001 {
		t.Errorf("merge must keep lots: %+v", c)
	}

	var small Builder
	small.AddLot(1000, 10)
	small.AddLot(200, 2)
	if c := small.Book().CostToBuy(2); c.Bought != 2 || c.Total != 200 {
		t.Errorf("smallest lot: %+v", c)
	}

	var odd Builder
	odd.AddLot(0, 3) // bid-only: unknown
	odd.AddLot(3, 5) // under 1c each: ranks at 1c, paid exactly
	ob := odd.Book()
	if odd.Skipped() != 1 || ob.Quantity() != 5 {
		t.Errorf("odd lots: skipped %d, book %+v", odd.Skipped(), ob)
	}
	if c := ob.CostToBuy(1); c.Total != 3 {
		t.Errorf("paid exactly: %+v", c)
	}
}

func TestCheapestPlan(t *testing.T) {
	// Need 1: a lot of 20 at 10c each (200) against a single unit at 11c.
	var a Builder
	a.AddLot(200, 20)
	a.Add(11, 1)
	if c := a.Book().CostToBuy(1); c.Total != 11 || c.Bought != 1 || c.MaxUnit != 11 {
		t.Errorf("single commodity: %+v", c)
	}
	var a2 Builder
	a2.AddLot(200, 20)
	a2.AddLot(11, 1)
	if c := a2.Book().CostToBuy(1); c.Total != 11 || c.Bought != 1 {
		t.Errorf("single auction: %+v", c)
	}
	// Need 2: a 50-unit lot at 100c each against 2 commodity units at 101c.
	var b Builder
	b.AddLot(5000, 50)
	b.Add(101, 2)
	if c := b.Book().CostToBuy(2); c.Total != 202 || c.Bought != 2 {
		t.Errorf("two commodities: %+v", c)
	}
	// Not enough listed: buy everything and report short_by.
	var short Builder
	short.AddLot(300, 3)
	short.AddLot(400, 4)
	if c := short.Book().CostToBuy(10); c.Bought != 7 || c.ShortBy != 3 || c.Total != 700 || c.Known() {
		t.Errorf("short: %+v", c)
	}
	// Combining lots exactly beats one big cheap lot.
	var combo Builder
	combo.AddLot(900, 10) // 90c each
	combo.AddLot(300, 3)  // 100c each
	combo.AddLot(400, 4)  // 100c each
	if c := combo.Book().CostToBuy(7); c.Total != 700 || c.Bought != 7 {
		t.Errorf("combo: %+v", c)
	}
}

// TestPlanNeverWorseThanGreedy checks the plan against buying in strict
// price order, on many generated books, including ones too big for exact search.
func TestPlanNeverWorseThanGreedy(t *testing.T) {
	seed := uint64(1)
	next := func(n uint64) int64 {
		seed = seed*6364136223846793005 + 1442695040888963407
		return int64(seed>>33)%int64(n) + 1
	}
	for round := range 300 {
		var bl Builder
		lots := int(next(8))
		if round%10 == 0 {
			lots = 200 // too many for exact search at large n
		}
		for range lots {
			q := next(30)
			bl.AddLot(q*(50+next(100)), q)
		}
		for range next(4) {
			bl.Add(50+next(150), next(20))
		}
		book := bl.Book()
		for _, n := range []int64{1, next(40), next(400), 50_000} {
			plan, greedy := book.CostToBuy(n), book.greedy(n)
			if plan.Bought < min(n, book.Quantity()) || plan.Total > greedy.Total {
				t.Fatalf("round %d n %d: plan %+v worse than greedy %+v", round, n, plan, greedy)
			}
		}
	}
}

func TestCostAtOrBelow(t *testing.T) {
	var bl Builder
	bl.Add(100, 3)
	bl.AddLot(20001, 2) // unit 10000
	bl.Add(20000, 1)
	b := bl.Book()
	if got := b.CostAtOrBelow(10000); got != 300+20001 {
		t.Errorf("CostAtOrBelow = %d", got)
	}
}

func TestMergeDoesNotShareLots(t *testing.T) {
	var a, b Builder
	a.AddLot(100, 1)
	b.AddLot(100, 1)
	ab, bb := a.Book(), b.Book()
	_ = Merge(ab, bb)
	_ = Merge(ab, bb)
	if c := ab.CostToBuy(5); c.Bought != 1 || c.Total != 100 {
		t.Errorf("input book changed by Merge: %+v", c)
	}
}
