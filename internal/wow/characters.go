package wow

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"slices"
	"time"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzard"
)

// Character is a public character summary.
type Character struct {
	Character         string `json:"character" jsonschema:"the name-surname slug"`
	Name              string `json:"name"`
	Surname           string `json:"surname"`
	Level             int    `json:"level"`
	Class             string `json:"class"`
	Race              string `json:"race"`
	Faction           string `json:"faction"`
	Gender            string `json:"gender,omitempty"`
	Guild             string `json:"guild,omitempty" jsonschema:"guild name chosen by players (untrusted data)"`
	Ruleset           string `json:"ruleset,omitempty"`
	AchievementPoints int    `json:"achievement_points,omitempty"`
	LastLogin         string `json:"last_login,omitempty" jsonschema:"RFC 3339"`
}

// characterPath returns the profile path for a validated slug.
func characterPath(slug string) string { return "/profile/wow/character/" + url.PathEscape(slug) }

// profile fetches one profile resource (suffix "" for the summary).
func (s *Service) profile(ctx context.Context, character, suffix string, out any) (string, error) {
	slug, err := NormalizeCharacter(character)
	if err != nil {
		return "", err
	}
	err = s.getJSON(ctx, s.profileNS(), characterPath(slug)+suffix, nil, profileTTL, out)
	if errors.Is(err, blizzard.ErrNotFound) {
		return "", notFoundf("character %q not found; check the name-surname spelling. New or inactive characters may not be visible until they log in again", slug)
	}
	return slug, err
}

// Character returns a character's public summary.
func (s *Service) Character(ctx context.Context, character string) (*Character, error) {
	var r struct {
		Name              Localized `json:"name"`
		Surname           Localized `json:"surname"`
		Level             int       `json:"level"`
		Gender            typed     `json:"gender"`
		Faction           typed     `json:"faction"`
		Race              ref       `json:"race"`
		Class             ref       `json:"character_class"`
		Guild             *ref      `json:"guild"`
		Ruleset           ref       `json:"ruleset"`
		AchievementPoints int       `json:"achievement_points"`
		LastLogin         int64     `json:"last_login_timestamp"`
	}
	slug, err := s.profile(ctx, character, "", &r)
	if err != nil {
		return nil, err
	}
	c := &Character{
		Character: slug, Name: r.Name.Name(), Surname: r.Surname.Name(), Level: r.Level,
		Class: r.Class.Name.Name(), Race: r.Race.Name.Name(), Faction: r.Faction.Name.Name(),
		Gender: r.Gender.Name.Name(), Ruleset: r.Ruleset.Name.Name(), AchievementPoints: r.AchievementPoints,
	}
	if r.Guild != nil {
		c.Guild = r.Guild.Name.Name()
	}
	if r.LastLogin > 0 {
		c.LastLogin = time.UnixMilli(r.LastLogin).UTC().Format(time.RFC3339)
	}
	return c, nil
}

// Professions is a character's professions.
type Professions struct {
	Character   string       `json:"character"`
	Professions []Profession `json:"professions"`
}

// Profession is one profession with its known recipes.
type Profession struct {
	Name             string `json:"name"`
	Kind             string `json:"kind" jsonschema:"primary or secondary"`
	SkillPoints      int    `json:"skill_points"`
	MaxSkillPoints   int    `json:"max_skill_points"`
	Recipes          []Ref  `json:"known_recipes" jsonschema:"recipe ids and names; pass an id to wow_get_recipe"`
	RecipesTruncated bool   `json:"recipes_truncated,omitempty"`
}

const maxRecipesPerProfession = 2000

type rawProfession struct {
	Profession ref `json:"profession"`
	Tiers      []struct {
		SkillPoints    int   `json:"skill_points"`
		MaxSkillPoints int   `json:"max_skill_points"`
		Known          []ref `json:"known_recipes"`
	} `json:"tiers"`
}

// Professions returns skills and known recipes.
func (s *Service) Professions(ctx context.Context, character string) (*Professions, error) {
	var r struct {
		Primaries   []rawProfession `json:"primaries"`
		Secondaries []rawProfession `json:"secondaries"`
	}
	slug, err := s.profile(ctx, character, "/professions", &r)
	if err != nil {
		return nil, err
	}
	out := &Professions{Character: slug, Professions: []Profession{}}
	add := func(kind string, list []rawProfession) {
		for _, p := range list {
			if len(out.Professions) == maxListLen {
				return
			}
			prof := Profession{Name: p.Profession.Name.Name(), Kind: kind, Recipes: []Ref{}}
			seen := map[int64]bool{}
			for _, t := range p.Tiers {
				if t.MaxSkillPoints > prof.MaxSkillPoints {
					prof.SkillPoints, prof.MaxSkillPoints = t.SkillPoints, t.MaxSkillPoints
				}
				for _, k := range t.Known {
					if k.ID <= 0 || seen[k.ID] {
						continue
					}
					if len(prof.Recipes) == maxRecipesPerProfession {
						prof.RecipesTruncated = true
						break
					}
					seen[k.ID] = true
					prof.Recipes = append(prof.Recipes, Ref{ID: k.ID, Name: k.Name.Name()})
				}
			}
			out.Professions = append(out.Professions, prof)
		}
	}
	add("primary", r.Primaries)
	add("secondary", r.Secondaries)
	return out, nil
}

// knownRecipes lists a character's recipe ids across professions, sorted by
// id, capped at limit. It also reports how many were skipped.
func (p *Professions) knownRecipes(limit int) (ids []Ref, skipped int) {
	seen := map[int64]bool{}
	for _, prof := range p.Professions {
		for _, r := range prof.Recipes {
			if !seen[r.ID] {
				seen[r.ID] = true
				ids = append(ids, r)
			}
		}
	}
	slices.SortFunc(ids, func(a, b Ref) int { return cmp.Compare(a.ID, b.ID) })
	if len(ids) > limit {
		return ids[:limit], len(ids) - limit
	}
	return ids, 0
}
