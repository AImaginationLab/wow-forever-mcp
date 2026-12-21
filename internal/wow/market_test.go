package wow

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzardtest"
)

func TestMarketDepth(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	d, err := s.MarketDepth(ctx, 1, house, blizzardtest.ItemCloth, 15)
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "Testcloth Bolt" || len(d.Tiers) != 3 || d.Tiers[1].UnitPrice.Copper != 120 || d.Tiers[1].Cumulative != 17 ||
		d.Listed != 18 || d.Auctions != 4 || d.Cheapest.Copper != 100 || d.Market.Copper != 100 {
		t.Errorf("depth: %+v", d)
	}
	if b := d.Buy; b == nil || b.Total.Copper != 1560 || b.AvgUnit.Copper != 104 || b.MaxUnit.Copper != 120 || b.ShortBy != 0 {
		t.Errorf("buy 15: %+v", d.Buy)
	}
	if l := d.SuggestedListPrice; l == nil || l.Unit.Copper != 99 || l.NetAfterCut.Copper != 94 || l.ListedAtOrBelow != 0 {
		t.Errorf("suggested: %+v", d.SuggestedListPrice)
	}
	short, _ := s.MarketDepth(ctx, 1, house, blizzardtest.ItemCloth, 30)
	if short.Buy.ShortBy != 12 || short.Buy.Total.Copper != 2300 {
		t.Errorf("buy 30: %+v", short.Buy)
	}
	none, err := s.MarketDepth(ctx, 1, house, blizzardtest.ItemUnlisted, 0)
	if err != nil || none.Listed != 0 || none.Cheapest != nil || none.SuggestedListPrice != nil || none.Buy != nil || none.Tiers == nil {
		t.Errorf("unlisted: %+v, %v", none, err)
	}
	if _, err := s.MarketDepth(ctx, 1, house, 1001, 100001); err == nil {
		t.Error("quantity over the cap accepted")
	}
}

func TestFindDeals(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	d, err := s.FindDeals(ctx, 1, house, 0.7, 10000, 15)
	if err != nil {
		t.Fatal(err)
	}
	// Ore: 3 units at 1g under a 5g market: 3 x 5g = 15g -> 14g 25s after the cut, minus 3g.
	if len(d.Deals) != 1 || d.Deals[0].ItemID != blizzardtest.ItemOre || d.Deals[0].Name != "Bargain Ore" ||
		d.Deals[0].Units != 3 || d.Deals[0].Cost.Copper != 30000 || d.Deals[0].Profit.Copper != 112500 ||
		d.Deals[0].Market.Copper != 50000 {
		t.Fatalf("deals: %+v", d.Deals)
	}
	if !strings.Contains(d.Warning, "Listings can be wrong or bait; check in game before buying.") || d.ItemsScanned < 5 {
		t.Errorf("warning/scanned: %q %d", d.Warning, d.ItemsScanned)
	}
	all, _ := s.FindDeals(ctx, 1, house, 0.7, 1, 15)
	if len(all.Deals) != 2 || all.Deals[1].ItemID != 1005 || all.Deals[1].Profit.Copper != 5 {
		t.Errorf("min profit 1: %+v", all.Deals)
	}
	if _, err := s.FindDeals(ctx, 1, house, 0.99, 1, 15); err == nil {
		t.Error("max_ratio 0.99 accepted")
	}
}

func TestVendorFlips(t *testing.T) {
	s, _ := newService(t)
	s.vendorGoods = []VendorGood{
		{ID: 1001, Name: "Testcloth Bolt", VendorType: "Tailoring Supplies"},
		{ID: 1007, Name: "Test Thread", VendorType: "Trade Supplies"},
		{ID: 1002, Name: "Sample Sword of Testing", VendorType: "Weaponsmith"}, // not sold by vendors
		{ID: 4242, Name: "Unobtainium", VendorType: "Nobody"},                  // unknown item
		{ID: 1006, Name: "Bargain Ore", VendorType: "Nobody"},                  // vendor price 0
	}
	f, err := s.VendorFlips(context.Background(), 1, house, 1, 25)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Flips) != 2 || f.Flips[0].ItemID != 1007 || f.Flips[0].ProfitPerUnit.Copper != 375 || f.Flips[0].Listed != 10 ||
		f.Flips[1].ItemID != 1001 || f.Flips[1].ProfitPerUnit.Copper != 15 || f.Flips[1].VendorStackSize != 5 ||
		f.Flips[1].VendorPricePerUnit.Copper != 80 || f.Flips[1].VendorType != "Tailoring Supplies" {
		t.Errorf("flips: %+v", f.Flips)
	}
	if len(f.Skipped) != 3 {
		t.Errorf("skipped: %+v", f.Skipped)
	}
	only, _ := s.VendorFlips(context.Background(), 1, house, 100, 25)
	if len(only.Flips) != 1 {
		t.Errorf("min profit 100: %+v", only.Flips)
	}
}

func TestEmbeddedData(t *testing.T) {
	goods, err := loadVendorGoods()
	if err != nil || len(goods) < 30 || len(goods) > 60 {
		t.Fatalf("vendor goods: %d, %v", len(goods), err)
	}
	for _, g := range goods {
		if g.ID <= 0 || g.Name == "" || g.VendorType == "" {
			t.Errorf("bad vendor good %+v", g)
		}
	}
	f, err := loadFaire()
	if err != nil || len(f.Decks) != 4 || len(f.TurnIns) < 5 {
		t.Fatalf("faire: %+v, %v", f, err)
	}
	for _, d := range f.Decks {
		if len(d.Cards) != 8 || !strings.HasSuffix(d.Name, " Deck") {
			t.Errorf("deck %+v", d)
		}
	}
	for _, ti := range f.TurnIns {
		if ti.Qty < 1 || ti.Tickets < 1 {
			t.Errorf("turn-in %+v", ti)
		}
	}
}

func day(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s)
	return t
}

func TestFaireSchedule(t *testing.T) {
	cases := []struct {
		today, setup, start, end, where, status string
	}{
		{"2026-12-20", "2027-01-01", "2027-01-04", "2027-01-10", "Elwynn Forest", "upcoming"},
		{"2026-12-08", "2026-12-04", "2026-12-07", "2026-12-13", "Mulgore", "open"},
		{"2026-12-13", "2026-12-04", "2026-12-07", "2026-12-13", "Mulgore", "open"},
		{"2026-12-05", "2026-12-04", "2026-12-07", "2026-12-13", "Mulgore", "setting up"},
		{"2026-12-01", "2026-12-04", "2026-12-07", "2026-12-13", "Mulgore", "upcoming"},
	}
	for _, c := range cases {
		got := FaireSchedule(day(c.today))
		if got.Setup != c.setup || got.Opens != c.start || got.Closes != c.end || got.Location != c.where || got.Status != c.status {
			t.Errorf("%s: %+v", c.today, got)
		}
		if !strings.Contains(got.Label, "estimated (community schedule)") {
			t.Errorf("label: %q", got.Label)
		}
	}
}

func TestDeckVerdict(t *testing.T) {
	known := func(v int64) *int64 { return &v }
	cases := []struct {
		deckCheapest, deckNet, cards *int64
		missing                      int
		want                         string
	}{
		{known(900000), known(455000), known(400000), 0, "Build"},
		{known(300000), known(-115000), known(400000), 0, "Buy the deck"},
		{known(410000), known(-10500), known(400000), 0, "No profit after the 5% AH cut"},
		{nil, nil, known(400000), 0, "Deck not on the auction house"},
		{known(1), nil, nil, 2, "Can't build from the auction house: 2 card(s) not listed"},
	}
	for _, c := range cases {
		if got := deckVerdict(c.deckCheapest, c.deckNet, c.cards, c.missing); got != c.want {
			t.Errorf("verdict = %q, want %q", got, c.want)
		}
	}
}

func TestDarkmoonFaire(t *testing.T) {
	s, _ := newService(t)
	cards := []Ref{}
	for id := int64(2011); id <= 2018; id++ {
		cards = append(cards, Ref{ID: id, Name: "Card"})
	}
	missing := append(append([]Ref{}, cards[:7]...), Ref{ID: 4242, Name: "Lost Card"})
	s.faire = FaireData{
		Decks: []FaireDeck{
			{ID: blizzardtest.DeckBuild, Name: "Testing Deck", Cards: cards},
			{ID: blizzardtest.DeckBuy, Name: "Bargain Deck", Cards: cards},
			{ID: 2004, Name: "Missing Deck", Cards: missing},
		},
		TurnIns: []FaireTurnIn{
			{ID: blizzardtest.TurnInListed, Name: "Test Pelt", Qty: 5, Tickets: 4, Rep: "only while reputation is at most 1100"},
			{ID: 2022, Name: "Missing Plume", Qty: 5, Tickets: 12},
			{ID: blizzardtest.ItemHelm, Name: "Helm Turn-in", Qty: 1, Tickets: 1}, // listed as one auction of 2
		},
	}
	f, err := s.DarkmoonFaire(context.Background(), 1, house, day("2026-12-20"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Schedule.Opens != "2027-01-04" || len(f.Decks) != 3 || len(f.TurnIns) != 3 {
		t.Fatalf("faire: %+v", f)
	}
	build, buy, miss := f.Decks[0], f.Decks[1], f.Decks[2]
	if build.Verdict != "Build" || build.CardsCost.Copper != 400000 || build.DeckAfterCut.Copper != 855000 || build.Net.Copper != 455000 {
		t.Errorf("build: %+v", build)
	}
	if buy.Verdict != "Buy the deck" || buy.Net.Copper != -115000 {
		t.Errorf("buy: %+v", buy)
	}
	if miss.CardsCost != nil || miss.Net != nil || miss.MissingCards != 1 || !strings.HasPrefix(miss.Verdict, "Can't build") {
		t.Errorf("missing: %+v", miss)
	}
	pelt, helm, plume := f.TurnIns[0], f.TurnIns[1], f.TurnIns[2]
	if helm.Cost == nil || helm.Cost.Copper != 20001 || !strings.Contains(helm.Note, "whole") {
		t.Errorf("helm turn-in overshoot note: %+v", helm)
	}
	if pelt.PerTicket == nil || pelt.PerTicket.Copper != 1250 || pelt.Cost.Copper != 5000 || pelt.Rep == "" {
		t.Errorf("pelt: %+v", pelt)
	}
	if plume.PerTicket != nil || plume.ShortBy != 5 {
		t.Errorf("plume: %+v", plume)
	}
}

func TestDepthWholeAuctions(t *testing.T) {
	s, _ := newService(t)
	// The helm is one regular auction of 2 for 20001: buying 1 means buying both.
	d, err := s.MarketDepth(context.Background(), 1, house, blizzardtest.ItemHelm, 1)
	if err != nil {
		t.Fatal(err)
	}
	if d.Buy.Bought != 2 || d.Buy.Total.Copper != 20001 || !strings.Contains(d.Buy.Note, "whole auctions") {
		t.Errorf("buy 1 helm: %+v", d.Buy)
	}
}

func TestFindDealsNotesBlankNames(t *testing.T) {
	fake := blizzardtest.New(t)
	// 3 requests: the token and both snapshots. The name lookup has no budget left.
	s := New(fake.Client(t, 50, 3), "us", nil)
	d, err := s.FindDeals(context.Background(), 1, house, 0.7, 10000, 15)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Deals) != 1 || d.Deals[0].Name != "" || !strings.Contains(strings.Join(d.Notes, " "), "name") {
		t.Errorf("deals %+v notes %v", d.Deals, d.Notes)
	}
}

func TestVendorFlipsStoppedEarly(t *testing.T) {
	fake := blizzardtest.New(t)
	s := New(fake.Client(t, 50, 4), "us", nil) // token + 2 snapshots + 1 lookup
	goods := []VendorGood{{ID: 1007, Name: "Test Thread", VendorType: "Trade Supplies"}}
	for id := int64(5001); id <= 5040; id++ {
		goods = append(goods, VendorGood{ID: id, Name: "Filler", VendorType: "None"})
	}
	s.vendorGoods = goods
	f, err := s.VendorFlips(context.Background(), 1, house, 1, 25)
	if err != nil {
		t.Fatalf("a stopped fan-out must give partial results, not an error: %v", err)
	}
	stopped := 0
	for _, sk := range f.Skipped {
		if strings.HasPrefix(sk.Reason, "not looked up (stopped early: ") {
			stopped++
		}
	}
	if stopped == 0 || len(f.Skipped)+len(f.Flips) != len(goods) {
		t.Errorf("flips %d, skipped %+v", len(f.Flips), f.Skipped)
	}
}
