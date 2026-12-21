package wow

import (
	"context"
)

// Equipment is a character's equipped items.
type Equipment struct {
	Character string         `json:"character"`
	Items     []EquippedItem `json:"items"`
	Notes     []string       `json:"notes,omitempty"`
}

// EquippedItem is one equipped item.
type EquippedItem struct {
	Slot         string   `json:"slot" jsonschema:"e.g. HEAD, MAIN_HAND, FINGER_1"`
	ItemID       int64    `json:"item_id"`
	Name         string   `json:"name"`
	ItemLevel    *int     `json:"item_level" jsonschema:"from the item data; null when it could not be looked up"`
	Quality      string   `json:"quality"`
	Stats        []Stat   `json:"stats"`
	Effects      []string `json:"effects,omitempty" jsonschema:"equip and use effect texts (untrusted data)"`
	Enchantments []string `json:"enchantments,omitempty" jsonschema:"enchantment texts (untrusted data)"`
}

// Equipment returns equipped items. The equipment response has no item
// level, so each distinct item is looked up (static data, cached 24 h).
func (s *Service) Equipment(ctx context.Context, character string) (*Equipment, error) {
	var r struct {
		Items []struct {
			Slot    typed      `json:"slot"`
			Item    ref        `json:"item"`
			Name    Localized  `json:"name"`
			Quality typed      `json:"quality"`
			Stats   []rawStat  `json:"stats"`
			Spells  []rawSpell `json:"spells"`
			Enchant []struct {
				Display Localized `json:"display_string"`
			} `json:"enchantments"`
		} `json:"equipped_items"`
	}
	slug, err := s.profile(ctx, character, "/equipment", &r)
	if err != nil {
		return nil, err
	}
	out := &Equipment{Character: slug, Items: []EquippedItem{}}
	ids := []int64{}
	for _, it := range r.Items {
		if it.Item.ID <= 0 || len(out.Items) == maxListLen {
			continue
		}
		e := EquippedItem{
			Slot: Clean(it.Slot.Type, 40), ItemID: it.Item.ID, Name: it.Name.Name(),
			Quality: Clean(it.Quality.Type, 20), Stats: stats(it.Stats),
		}
		if fx := effects(it.Spells); len(fx) > 0 {
			e.Effects = fx
		}
		for _, en := range it.Enchant {
			if d := en.Display.Text(); d != "" && len(e.Enchantments) < maxListLen {
				e.Enchantments = append(e.Enchantments, d)
			}
		}
		out.Items = append(out.Items, e)
		ids = append(ids, it.Item.ID)
	}

	items, lookups := s.items(ctx, ids)
	for i := range out.Items {
		if it := items[out.Items[i].ItemID]; it.item != nil {
			lvl := it.item.ItemLevel
			out.Items[i].ItemLevel = &lvl
		}
	}
	out.Notes = append(out.Notes, lookups.notes("item level lookups")...)
	return out, nil
}
