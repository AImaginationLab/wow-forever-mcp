package wow

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzard"
)

// House is one auction house.
type House struct {
	ID                  int64  `json:"id"`
	Name                string `json:"name"`
	Faction             string `json:"faction" jsonschema:"alliance, horde, blackwater (neutral) or unknown"`
	UnofficialRealmType string `json:"unofficial_realm_type,omitempty" jsonschema:"realm type from a community mapping that Blizzard has not confirmed"`
}

// Houses lists a ruleset's auction houses.
type Houses struct {
	RulesetID int64   `json:"ruleset_id"`
	Houses    []House `json:"houses"`
	Note      string  `json:"note"`
}

// HousesNote explains the realm-type mapping and that houses are separate markets.
const HousesNote = "Each auction house is a separate market. The realm type per house is an unofficial community mapping, not confirmed by Blizzard."

// unofficialRealm is the community grouping of houses (alliance/horde/blackwater).
var unofficialRealm = map[int64]string{
	110: "PvP", 113: "PvP", 116: "PvP",
	111: "Normal", 114: "Normal", 117: "Normal",
	112: "reserved (empty)", 115: "reserved (empty)", 118: "reserved (empty)",
	119: "Roleplay", 120: "Roleplay", 121: "Roleplay",
	123: "RP-PvP", 124: "RP-PvP", 125: "RP-PvP",
}

// houseFaction is the community grouping of houses by faction, keyed by id.
var houseFaction = map[int64]string{
	110: "Alliance", 111: "Alliance", 112: "Alliance", 119: "Alliance", 123: "Alliance",
	113: "Horde", 114: "Horde", 115: "Horde", 120: "Horde", 124: "Horde",
	116: "Blackwater", 117: "Blackwater", 118: "Blackwater", 121: "Blackwater", 125: "Blackwater",
}

// HouseLabel names a house by faction and realm type, like "Horde · PvP". It
// returns "" for unknown ids and for houses reserved as empty.
func HouseLabel(id int64) string {
	f, t := houseFaction[id], unofficialRealm[id]
	if f == "" || t == "" || isReserved(id) {
		return ""
	}
	return f + " · " + t
}

// isReserved reports whether the community mapping marks a house as reserved
// (empty).
func isReserved(id int64) bool {
	return strings.HasPrefix(unofficialRealm[id], "reserved")
}

var realmWords = strings.NewReplacer("roleplay", "rp", "normal", "pve")

// realmKey reduces a ruleset or realm type name to lowercase letters, with
// "roleplay" as "rp" and "normal" as "pve": "Roleplay PvP", "RP-PvP" and
// "RP PvP" all become "rppvp".
func realmKey(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) {
			b.WriteRune(r)
		}
	}
	return realmWords.Replace(b.String())
}

// sameRealmType reports whether a character's ruleset name and a house's
// realm type name the same kind of realm.
func sameRealmType(ruleset, realmType string) bool {
	k := realmKey(ruleset)
	return k != "" && k == realmKey(realmType)
}

const maxHouses = 100

func faction(name string) string {
	n := strings.ToLower(name)
	for _, f := range []string{"alliance", "horde", "blackwater"} {
		if strings.Contains(n, f) {
			return f
		}
	}
	return "unknown"
}

// AuctionHouses lists the auction houses of a ruleset, sorted by id.
func (s *Service) AuctionHouses(ctx context.Context, rulesetID int64) (*Houses, error) {
	if err := ValidateID("ruleset_id", rulesetID); err != nil {
		return nil, err
	}
	var raw struct {
		Auctions []ref `json:"auctions"`
	}
	err := s.getJSON(ctx, s.dynamicNS(), idPath("/data/wow/ruleset/", rulesetID)+"/auctions/index", nil, indexTTL, &raw)
	if errors.Is(err, blizzard.ErrNotFound) {
		return nil, notFoundf("no ruleset with id %d; WoW Forever rulesets are 1 (PvP), 2 (Normal), 3 (Roleplay) and 15 (Roleplay PvP)", rulesetID)
	}
	if err != nil {
		return nil, err
	}
	out := &Houses{RulesetID: rulesetID, Houses: []House{}, Note: HousesNote}
	for _, a := range raw.Auctions {
		if a.ID <= 0 || len(out.Houses) == maxHouses {
			continue
		}
		name := a.Name.Name()
		out.Houses = append(out.Houses, House{ID: a.ID, Name: name, Faction: faction(name), UnofficialRealmType: unofficialRealm[a.ID]})
	}
	slices.SortFunc(out.Houses, func(x, y House) int { return cmp.Compare(x.ID, y.ID) })
	return out, nil
}
