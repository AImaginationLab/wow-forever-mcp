package wow

import (
	"context"
	"errors"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzard"
)

// Recipe is a recipe's inputs and output.
type Recipe struct {
	ID                  int64     `json:"id"`
	Name                string    `json:"name"`
	CraftedItem         *Ref      `json:"crafted_item,omitempty" jsonschema:"the item made; absent for recipes that make nothing (e.g. enchants)"`
	AllianceCraftedItem *Ref      `json:"alliance_crafted_item,omitempty"`
	HordeCraftedItem    *Ref      `json:"horde_crafted_item,omitempty"`
	CraftedQuantity     Quantity  `json:"crafted_quantity" jsonschema:"items made per craft"`
	Reagents            []Reagent `json:"reagents"`
	Namespace           string    `json:"namespace" jsonschema:"the static namespace that had the recipe"`
}

// Quantity is a range of items made per craft.
type Quantity struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

// Reagent is one recipe input.
type Reagent struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Quantity int64  `json:"quantity"`
}

// Product returns the item the recipe makes, preferring the neutral one.
func (r *Recipe) Product() *Ref {
	for _, p := range []*Ref{r.CraftedItem, r.AllianceCraftedItem, r.HordeCraftedItem} {
		if p != nil {
			return p
		}
	}
	return nil
}

type rawRecipe struct {
	ID                  int64     `json:"id"`
	Name                Localized `json:"name"`
	CraftedItem         *ref      `json:"crafted_item"`
	AllianceCraftedItem *ref      `json:"alliance_crafted_item"`
	HordeCraftedItem    *ref      `json:"horde_crafted_item"`
	CraftedQuantity     *struct {
		Value   *float64 `json:"value"`
		Minimum *float64 `json:"minimum"`
		Maximum *float64 `json:"maximum"`
	} `json:"crafted_quantity"`
	Reagents []struct {
		Reagent  ref   `json:"reagent"`
		Quantity int64 `json:"quantity"`
	} `json:"reagents"`
}

func outRef(r *ref) *Ref {
	if r == nil || r.ID <= 0 {
		return nil
	}
	return &Ref{ID: r.ID, Name: r.Name.Name()}
}

// Recipe returns a recipe, trying the static namespaces in fallback order.
func (s *Service) Recipe(ctx context.Context, id int64) (*Recipe, error) {
	if err := ValidateID("recipe_id", id); err != nil {
		return nil, err
	}
	var r rawRecipe
	ns, err := s.getStatic(ctx, idPath("/data/wow/recipe/", id), &r)
	if errors.Is(err, blizzard.ErrNotFound) {
		return nil, notFoundf("no recipe with id %d; recipe ids come from wow_get_character_professions (known_recipes)", id)
	}
	if err != nil {
		return nil, err
	}
	out := &Recipe{
		ID: id, Name: r.Name.Name(), Namespace: ns,
		CraftedItem: outRef(r.CraftedItem), AllianceCraftedItem: outRef(r.AllianceCraftedItem),
		HordeCraftedItem: outRef(r.HordeCraftedItem), CraftedQuantity: Quantity{Min: 1, Max: 1},
		Reagents: []Reagent{},
	}
	if q := r.CraftedQuantity; q != nil {
		switch {
		case q.Value != nil && *q.Value > 0:
			out.CraftedQuantity = Quantity{Min: *q.Value, Max: *q.Value}
		case q.Minimum != nil && *q.Minimum > 0:
			out.CraftedQuantity = Quantity{Min: *q.Minimum, Max: max(*q.Minimum, deref(q.Maximum))}
		}
	}
	for _, rg := range r.Reagents {
		if len(out.Reagents) == maxListLen {
			break
		}
		if rg.Reagent.ID > 0 && rg.Quantity > 0 {
			out.Reagents = append(out.Reagents, Reagent{ID: rg.Reagent.ID, Name: rg.Reagent.Name.Name(), Quantity: rg.Quantity})
		}
	}
	return out, nil
}

func deref(f *float64) float64 {
	if f == nil {
		return 0
	}
	return *f
}
