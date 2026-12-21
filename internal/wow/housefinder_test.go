package wow

import (
	"context"
	"strings"
	"testing"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzardtest"
)

func TestFindAuctionHouse(t *testing.T) {
	s, _ := newService(t)
	m, err := s.FindAuctionHouse(context.Background(), blizzardtest.Character)
	if err != nil {
		t.Fatal(err)
	}
	if m.House == nil || m.House.ID != 110 {
		t.Fatalf("house: %+v", m.House)
	}
	if m.NeutralHouse == nil || m.NeutralHouse.ID != 116 {
		t.Fatalf("neutral house: %+v", m.NeutralHouse)
	}
	if len(m.Candidates) != 0 {
		t.Errorf("candidates: %+v", m.Candidates)
	}
	if m.Note != HousesNote {
		t.Errorf("note: %q", m.Note)
	}
	if m.KeepIt != "Set WOW_DEFAULT_HOUSE=110 to use this house every time." {
		t.Errorf("keep_it: %q", m.KeepIt)
	}
	if m.Faction != "Alliance" || m.Ruleset != "PvP" || m.Character != "testy-mctestface" || m.Name != "Testy-Mctestface" {
		t.Errorf("match: %+v", m)
	}
}

func TestFindAuctionHouseNoMatch(t *testing.T) {
	s, _ := newService(t)
	m, err := s.FindAuctionHouse(context.Background(), "nomatch-tester")
	if err != nil {
		t.Fatal(err)
	}
	if m.House != nil || m.NeutralHouse != nil {
		t.Errorf("unexpected house: %+v %+v", m.House, m.NeutralHouse)
	}
	if len(m.Candidates) != 1 || m.Candidates[0].ID != 114 {
		t.Errorf("candidates: %+v", m.Candidates)
	}
	if !strings.Contains(m.Note, "no house is mapped to the Hardcore ruleset") {
		t.Errorf("note: %q", m.Note)
	}
	if m.KeepIt != "" {
		t.Errorf("keep_it: %q", m.KeepIt)
	}
}

func TestFindAuctionHouseSkipsReservedHouses(t *testing.T) {
	s, _ := newService(t)
	m, err := s.FindAuctionHouse(context.Background(), "nomatch-allied")
	if err != nil {
		t.Fatal(err)
	}
	if m.House != nil {
		t.Fatalf("unexpected house: %+v", m.House)
	}
	if len(m.Candidates) != 1 || m.Candidates[0].ID != 110 {
		t.Errorf("candidates must leave out reserved house 112: %+v", m.Candidates)
	}
	if !strings.Contains(m.Note, "pick one of the candidates") {
		t.Errorf("note: %q", m.Note)
	}
}

func TestFindAuctionHouseInvalid(t *testing.T) {
	s, _ := newService(t)
	if _, err := s.FindAuctionHouse(context.Background(), "bad slug"); err == nil {
		t.Error("invalid slug accepted")
	}
}

func TestHouseLabel(t *testing.T) {
	for id, want := range map[int64]string{113: "Horde · PvP", 116: "Blackwater · PvP", 115: "", 999: ""} {
		if got := HouseLabel(id); got != want {
			t.Errorf("HouseLabel(%d) = %q, want %q", id, got, want)
		}
	}
}
