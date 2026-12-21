package wow

import (
	"context"
	"net/http"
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

// rpIndex is a ruleset 1 house list that has the Roleplay PvP houses.
const rpIndex = `{"auctions":[{"id":110,"name":"Alliance Auction House"},{"id":116,"name":"Blackwater Auction House"},
	{"id":123,"name":"Alliance Auction House"},{"id":124,"name":"Horde Auction House"},{"id":125,"name":"Blackwater Auction House"}]}`

func TestFindAuctionHouseRoleplayPvP(t *testing.T) {
	s, fake := newService(t)
	fake.Handle("/data/wow/ruleset/1/auctions/index", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(rpIndex))
	})
	m, err := s.FindAuctionHouse(context.Background(), "roley-mcroleplay")
	if err != nil {
		t.Fatal(err)
	}
	if m.Ruleset != "Roleplay PvP" {
		t.Fatalf("ruleset: %q", m.Ruleset)
	}
	if m.House == nil || m.House.ID != 123 {
		t.Fatalf("house: %+v (candidates %+v)", m.House, m.Candidates)
	}
	if m.NeutralHouse == nil || m.NeutralHouse.ID != 125 {
		t.Errorf("neutral house: %+v", m.NeutralHouse)
	}
}

func TestFindAuctionHouseInvalid(t *testing.T) {
	s, _ := newService(t)
	if _, err := s.FindAuctionHouse(context.Background(), "bad slug"); err == nil {
		t.Error("invalid slug accepted")
	}
}

func TestSameRealmType(t *testing.T) {
	for _, c := range []struct {
		ruleset, realm string
		want           bool
	}{
		{"PvP", "PvP", true}, {"pvp", "PvP", true},
		{"Normal", "Normal", true}, {"PvE", "Normal", true},
		{"Roleplay", "Roleplay", true}, {"RP", "Roleplay", true},
		{"Roleplay PvP", "RP-PvP", true}, {"RP PvP", "RP-PvP", true}, {"RP-PvP", "RP-PvP", true},
		{"Roleplay PvP", "PvP", false}, {"Roleplay", "RP-PvP", false}, {"PvP", "Normal", false},
		{"Hardcore", "PvP", false}, {"", "", false}, {"", "PvP", false},
	} {
		if got := sameRealmType(c.ruleset, c.realm); got != c.want {
			t.Errorf("sameRealmType(%q, %q) = %v, want %v", c.ruleset, c.realm, got, c.want)
		}
	}
}

// Every realm type in the house mapping is reached by exactly one of the
// ruleset names the server's own texts use (rulesets 1, 2, 3 and 15).
func TestEveryRealmTypeReachable(t *testing.T) {
	rulesets := []string{"PvP", "Normal", "Roleplay", "Roleplay PvP"}
	for id, realm := range unofficialRealm {
		if isReserved(id) {
			continue
		}
		n := 0
		for _, r := range rulesets {
			if sameRealmType(r, realm) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("house %d (%s) is matched by %d ruleset names, want 1", id, realm, n)
		}
	}
}

func TestIsReserved(t *testing.T) {
	for id, want := range map[int64]bool{112: true, 115: true, 118: true, 110: false, 123: false, 999: false} {
		if got := isReserved(id); got != want {
			t.Errorf("isReserved(%d) = %v, want %v", id, got, want)
		}
	}
}

func TestHouseLabel(t *testing.T) {
	for id, want := range map[int64]string{113: "Horde · PvP", 116: "Blackwater · PvP", 115: "", 999: ""} {
		if got := HouseLabel(id); got != want {
			t.Errorf("HouseLabel(%d) = %q, want %q", id, got, want)
		}
	}
}
