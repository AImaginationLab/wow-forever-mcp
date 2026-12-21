package wow

import (
	"context"
	"fmt"
	"strings"
)

// HouseMatch is the auction house that fits a character.
type HouseMatch struct {
	Character    string  `json:"character" jsonschema:"the name-surname slug"`
	Name         string  `json:"name"`
	Faction      string  `json:"faction"`
	Ruleset      string  `json:"ruleset"`
	House        *House  `json:"house,omitempty" jsonschema:"the character's faction auction house"`
	NeutralHouse *House  `json:"neutral_house,omitempty" jsonschema:"the Blackwater (neutral) house of the same realm type"`
	Candidates   []House `json:"candidates,omitempty" jsonschema:"houses of the character's faction to choose from when none matched"`
	Note         string  `json:"note"`
	KeepIt       string  `json:"keep_it,omitempty"`
}

// FindAuctionHouse matches a character's faction and ruleset to an auction
// house, using the unofficial realm-type mapping.
func (s *Service) FindAuctionHouse(ctx context.Context, character string) (*HouseMatch, error) {
	c, err := s.Character(ctx, character)
	if err != nil {
		return nil, err
	}
	houses, err := s.AuctionHouses(ctx, DefaultRuleset)
	if err != nil {
		return nil, err
	}
	m := &HouseMatch{
		Character: c.Character, Name: c.Name + "-" + c.Surname,
		Faction: c.Faction, Ruleset: c.Ruleset, Note: HousesNote,
	}
	fac := strings.ToLower(c.Faction)
	for i, h := range houses.Houses {
		if h.Faction == fac && strings.EqualFold(c.Ruleset, h.UnofficialRealmType) {
			m.House = &houses.Houses[i]
			break
		}
	}
	if m.House == nil {
		for _, h := range houses.Houses {
			if h.Faction == fac && HouseLabel(h.ID) != "" { // skip houses reserved as empty
				m.Candidates = append(m.Candidates, h)
			}
		}
		if len(m.Candidates) == 0 {
			m.Note = fmt.Sprintf("%s Heads up: no house is mapped to the %s ruleset, and no house is known for the %s faction.", HousesNote, c.Ruleset, c.Faction)
		} else {
			m.Note = fmt.Sprintf("%s Heads up: no house is mapped to the %s ruleset, so pick one of the candidates.", HousesNote, c.Ruleset)
		}
		return m, nil
	}
	for i, h := range houses.Houses {
		if h.Faction == "blackwater" && h.UnofficialRealmType == m.House.UnofficialRealmType {
			m.NeutralHouse = &houses.Houses[i]
			break
		}
	}
	m.KeepIt = fmt.Sprintf("Set WOW_DEFAULT_HOUSE=%d to use this house every time.", m.House.ID)
	return m, nil
}
