package wow

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"
)

// FaireLabel marks the computed schedule as an estimate.
const FaireLabel = "estimated (community schedule)"

// FaireDates is one Darkmoon Faire, computed from the date rule, not stored.
type FaireDates struct {
	Label    string `json:"label"`
	Status   string `json:"status" jsonschema:"upcoming, setting up or open"`
	Setup    string `json:"setup" jsonschema:"YYYY-MM-DD: the first Friday of the month"`
	Opens    string `json:"opens" jsonschema:"YYYY-MM-DD: the Monday after setup"`
	Closes   string `json:"closes" jsonschema:"YYYY-MM-DD: six days after opening"`
	Location string `json:"location" jsonschema:"Elwynn Forest in odd months, Mulgore in even months"`
	Note     string `json:"note,omitempty"`
}

// faireFor computes the Faire of a month: setup on the first Friday, open
// the Monday after (setup + 3 days) through the Sunday six days later.
func faireFor(year int, month time.Month) (setup, opens, closes time.Time, where string) {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	setup = first.AddDate(0, 0, (int(time.Friday)-int(first.Weekday())+7)%7)
	opens = setup.AddDate(0, 0, 3)
	closes = opens.AddDate(0, 0, 6)
	where = "Mulgore"
	if month%2 == 1 {
		where = "Elwynn Forest"
	}
	return setup, opens, closes, where
}

// FaireSchedule returns the current Faire, or the next one, for a UTC date.
func FaireSchedule(today time.Time) FaireDates {
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	setup, opens, closes, where := faireFor(today.Year(), today.Month())
	if today.After(closes) {
		next := today.AddDate(0, 1, 1-today.Day())
		setup, opens, closes, where = faireFor(next.Year(), next.Month())
	}
	status := "upcoming"
	switch {
	case !today.Before(opens):
		status = "open"
	case !today.Before(setup):
		status = "setting up"
	}
	d := FaireDates{Label: FaireLabel, Status: status, Setup: setup.Format(time.DateOnly), Opens: opens.Format(time.DateOnly),
		Closes: closes.Format(time.DateOnly), Location: where}
	if time.Date(setup.Year(), setup.Month(), 1, 0, 0, 0, 0, time.UTC).Weekday() == time.Saturday {
		d.Note = "This month starts on a Saturday, so these dates are less certain."
	}
	return d
}

// DeckValue compares building a Darkmoon deck from cards with selling it.
type DeckValue struct {
	DeckID       int64  `json:"deck_id"`
	Name         string `json:"name"`
	Trinket      string `json:"trinket,omitempty"`
	DeckMarket   *Money `json:"deck_market_price,omitempty"`
	DeckAfterCut *Money `json:"deck_after_cut,omitempty"`
	CardsCost    *Money `json:"cards_cost,omitempty" jsonschema:"cheapest listing of each of the 8 cards; null when any is missing"`
	Net          *Money `json:"net,omitempty" jsonschema:"deck after the cut minus the cards' cost"`
	MissingCards int    `json:"missing_cards,omitempty"`
	Verdict      string `json:"verdict" jsonschema:"Build, Buy the deck, No profit after the 5% AH cut, or why it is unknown"`
	Note         string `json:"note,omitempty"`
}

// TurnInValue is the cost per prize ticket of a turn-in item.
type TurnInValue struct {
	ItemID    int64  `json:"item_id"`
	Name      string `json:"name"`
	Qty       int64  `json:"qty" jsonschema:"items per turn-in"`
	Tickets   int64  `json:"tickets" jsonschema:"tickets per turn-in"`
	Cost      *Money `json:"cost,omitempty" jsonschema:"cost to buy qty, cheapest first"`
	PerTicket *Money `json:"cost_per_ticket,omitempty"`
	ShortBy   int64  `json:"short_by,omitempty"`
	Rep       string `json:"rep_requirement,omitempty"`
	Note      string `json:"note,omitempty"`
}

// Faire is the answer of wow_darkmoon_faire.
type Faire struct {
	HouseID    int64         `json:"house_id"`
	HouseLabel string        `json:"house_label,omitempty" jsonschema:"faction and realm type of the house"`
	Schedule   FaireDates    `json:"schedule"`
	Decks      []DeckValue   `json:"decks"`
	TurnIns    []TurnInValue `json:"turn_ins" jsonschema:"cheapest per ticket first; unknown last"`
	Notes      []string      `json:"notes,omitempty"`
}

// deckVerdict is the honest call for a deck; nil means unknown.
func deckVerdict(deckCheapest, net, cardsCost *int64, missing int) string {
	switch {
	case missing > 0:
		return fmt.Sprintf("Can't build from the auction house: %d card(s) not listed", missing)
	case net == nil:
		return "Deck not on the auction house"
	case *net > 0:
		return "Build"
	case deckCheapest != nil && cardsCost != nil && *deckCheapest <= *cardsCost:
		return "Buy the deck"
	}
	return "No profit after the 5% AH cut"
}

// DarkmoonFaire prices the decks and turn-ins on one house and gives the
// current or next Faire dates for today (UTC).
func (s *Service) DarkmoonFaire(ctx context.Context, rulesetID, houseID int64, today time.Time) (*Faire, error) {
	m, err := s.market(ctx, rulesetID, houseID)
	if err != nil {
		return nil, err
	}
	out := &Faire{HouseID: houseID, HouseLabel: HouseLabel(houseID), Schedule: FaireSchedule(today), Decks: []DeckValue{}, TurnIns: []TurnInValue{}, Notes: m.notes}
	for _, d := range s.faire.Decks {
		v := DeckValue{DeckID: d.ID, Name: d.Name, Trinket: d.Trinket}
		var cards int64
		for _, c := range d.Cards {
			buy := m.book(c.ID).CostToBuy(1)
			switch {
			case buy.Bought == 0:
				v.MissingCards++
			default:
				cards += buy.Total
				if buy.Bought > 1 && v.Note == "" {
					v.Note = c.Name + ": " + overshootNote(buy.Bought, 1)
				}
			}
		}
		var cardsCost, net, deckCheapest *int64
		if v.MissingCards == 0 {
			cardsCost = &cards
			v.CardsCost = ptr(NewMoney(cards))
		}
		book := m.book(d.ID)
		if c, ok := book.Cheapest(); ok {
			deckCheapest = &c
		}
		if market, ok := book.Market(); ok {
			v.DeckMarket, v.DeckAfterCut = ptr(NewMoney(market)), ptr(NewMoney(afterCut(market)))
			if cardsCost != nil {
				net = ptr(afterCut(market) - cards)
				v.Net = ptr(NewMoney(*net))
			}
		}
		v.Verdict = deckVerdict(deckCheapest, net, cardsCost, v.MissingCards)
		out.Decks = append(out.Decks, v)
	}
	for _, ti := range s.faire.TurnIns {
		v := TurnInValue{ItemID: ti.ID, Name: ti.Name, Qty: ti.Qty, Tickets: ti.Tickets, Rep: ti.Rep}
		c := m.book(ti.ID).CostToBuy(ti.Qty)
		if c.Known() && c.Bought > 0 {
			v.Cost = ptr(NewMoney(c.Total))
			v.PerTicket = ptr(NewMoney((c.Total + ti.Tickets/2) / ti.Tickets))
			if c.Bought > ti.Qty {
				v.Note = overshootNote(c.Bought, ti.Qty)
			}
		} else {
			v.ShortBy = c.ShortBy
		}
		out.TurnIns = append(out.TurnIns, v)
	}
	sortTurnIns(out.TurnIns)
	return out, nil
}

// sortTurnIns puts the cheapest cost per ticket first and unknown costs last.
func sortTurnIns(ts []TurnInValue) {
	slices.SortStableFunc(ts, func(a, b TurnInValue) int {
		switch {
		case a.PerTicket == nil && b.PerTicket == nil:
			return 0
		case a.PerTicket == nil:
			return 1
		case b.PerTicket == nil:
			return -1
		}
		return cmp.Compare(a.PerTicket.Copper, b.PerTicket.Copper)
	})
}
