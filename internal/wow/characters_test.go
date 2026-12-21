package wow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzard"
	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzardtest"
)

func TestCharacter(t *testing.T) {
	s, fake := newService(t)
	c, err := s.Character(context.Background(), blizzardtest.Character)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Testy" || c.Surname != "Mctestface" || c.Level != 60 || c.Class != "Mage" ||
		c.Race != "Gnome" || c.Faction != "Alliance" || c.Ruleset != "PvP" || c.Character != "testy-mctestface" {
		t.Errorf("character: %+v", c)
	}
	if c.Guild != "The Unit Testers" {
		t.Errorf("guild not cleaned: %q", c.Guild)
	}
	if c.LastLogin != "2025-12-20T10:00:00Z" {
		t.Errorf("last login: %q", c.LastLogin)
	}
	if _, err := s.Character(context.Background(), blizzardtest.Character); err != nil {
		t.Fatal(err)
	}
	if n := fake.Hits("profile-forever-us", "/profile/wow/character/testy-mctestface"); n != 1 {
		t.Errorf("profile fetched %d times, want 1 (cached)", n)
	}
}

func TestCharacterNotFound(t *testing.T) {
	s, _ := newService(t)
	_, err := s.Character(context.Background(), "nobody-atall")
	if !errors.Is(err, blizzard.ErrNotFound) || !strings.Contains(err.Error(), "nobody-atall") {
		t.Errorf("err = %v", err)
	}
	if _, err := s.Character(context.Background(), "bad slug"); err == nil {
		t.Error("invalid slug accepted")
	}
}

func TestProfessions(t *testing.T) {
	s, _ := newService(t)
	p, err := s.Professions(context.Background(), blizzardtest.Character)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Professions) != 2 {
		t.Fatalf("professions: %+v", p.Professions)
	}
	tail := p.Professions[0]
	if tail.Name != "Tailoring" || tail.Kind != "primary" || tail.SkillPoints != 300 || tail.MaxSkillPoints != 300 ||
		len(tail.Recipes) != 2 || tail.Recipes[0].ID != 501 || tail.Recipes[0].Name != "Testcloth Tunic" {
		t.Errorf("tailoring: %+v", tail)
	}
	cook := p.Professions[1]
	if cook.Name != "Cooking" || cook.Kind != "secondary" || cook.SkillPoints != 75 || cook.MaxSkillPoints != 150 ||
		cook.Recipes == nil || len(cook.Recipes) != 0 {
		t.Errorf("cooking: %+v", cook)
	}
}

func TestEquipment(t *testing.T) {
	s, _ := newService(t)
	e, err := s.Equipment(context.Background(), blizzardtest.Character)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Items) != 3 {
		t.Fatalf("items: %+v", e.Items)
	}
	head, hand, tabard := e.Items[0], e.Items[1], e.Items[2]
	if head.Slot != "HEAD" || head.ItemID != 1003 || head.Name != "Placeholder Helm" || head.Quality != "RARE" ||
		head.ItemLevel == nil || *head.ItemLevel != 40 || len(head.Stats) != 1 || head.Stats[0].Type != "INTELLECT" {
		t.Errorf("head: %+v", head)
	}
	if len(head.Enchantments) != 1 || head.Enchantments[0] != "Enchanted: +8 Intellect" {
		t.Errorf("enchantments: %v", head.Enchantments)
	}
	if hand.ItemLevel == nil || *hand.ItemLevel != 60 || len(hand.Effects) != 1 {
		t.Errorf("main hand: %+v", hand)
	}
	if tabard.ItemLevel != nil || tabard.Stats == nil {
		t.Errorf("tabard: unknown item should have no item level and empty stats: %+v", tabard)
	}
	if len(e.Notes) != 1 || !strings.Contains(e.Notes[0], "item level") {
		t.Errorf("notes: %v", e.Notes)
	}
}
