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
		if b[i] != want[i] {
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
	want := Book{{100, 3, 2}, {200, 1, 1}, {300, 1, 1}}
	if len(m) != 3 || m[0] != want[0] || m[1] != want[1] || m[2] != want[2] {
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
