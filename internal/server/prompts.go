package server

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AImaginationLab/wow-forever-mcp/internal/wow"
	"github.com/AImaginationLab/wow-forever-mcp/skills"
)

// Prompts mirror the shipped Agent Skills, for clients without skills support.

var promptArgs = map[string][]*mcp.PromptArgument{
	"wow-choose-house":     {optionalCharacterArg},
	"wow-crafting-advisor": {characterArg, houseArg},
	"wow-material-shopper": {characterArg, houseArg},
	"wow-deal-hunter":      {houseArg},
	"wow-faire-prep":       {houseArg},
}

var (
	characterArg = &mcp.PromptArgument{Name: "character", Title: "Character", Description: "character as name-surname", Required: true}
	houseArg     = &mcp.PromptArgument{Name: "house_id", Title: "Auction house", Description: "auction house id (run wow-choose-house to find it; optional when WOW_DEFAULT_HOUSE is set)"}

	optionalCharacterArg = &mcp.PromptArgument{Name: "character", Title: "Character", Description: "character as name-surname (optional)"}
)

func (h *handlers) registerPrompts(s *mcp.Server, all []skills.Skill) {
	for _, sk := range all {
		args, ok := promptArgs[sk.Name]
		if !ok {
			panic("no prompt arguments for skill " + sk.Name)
		}
		s.AddPrompt(&mcp.Prompt{Name: sk.Name, Title: title(sk.Name), Description: sk.Description, Arguments: args}, h.promptHandler(sk, args))
	}
}

func title(name string) string {
	words := strings.Split(strings.TrimPrefix(name, "wow-"), "-")
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return "WoW " + strings.Join(words, " ")
}

// promptHandler validates the arguments and returns the skill's instructions
// with them filled in.
func (h *handlers) promptHandler(sk skills.Skill, args []*mcp.PromptArgument) mcp.PromptHandler {
	return func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		given := req.Params.Arguments
		var inputs []string
		for _, a := range args {
			v := strings.TrimSpace(given[a.Name])
			switch a.Name {
			case "character":
				if v == "" && !a.Required {
					continue
				}
				slug, err := wow.NormalizeCharacter(v)
				if err != nil {
					return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
				}
				inputs = append(inputs, "character: "+slug)
			case "house_id":
				house, err := h.promptHouse(v)
				if err != nil {
					return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
				}
				inputs = append(inputs, "house_id: "+house)
			}
		}
		text := "Follow these instructions"
		if len(inputs) > 0 {
			text += " with " + strings.Join(inputs, ", ")
		}
		text += ".\n\n" + sk.Body
		return &mcp.GetPromptResult{
			Description: sk.Description,
			Messages:    []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: text}}},
		}, nil
	}
}

func (h *handlers) promptHouse(v string) (string, error) {
	if v == "" {
		if h.defaultHouse != 0 {
			return strconv.FormatInt(h.defaultHouse, 10), nil
		}
		return "unknown (run wow-choose-house first, or call wow_find_auction_house with the player's character)", nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || wow.ValidateID("house_id", n) != nil {
		return "", fmt.Errorf("house_id must be a positive auction house id; run wow-choose-house or call wow_find_auction_house with the player's character")
	}
	return strconv.FormatInt(n, 10), nil
}

// complete offers house ids for prompt arguments named house_id, from the
// (cached) house list of ruleset 1. Nothing else is completed: item names
// would cost an API request per keystroke.
func (h *handlers) complete(ctx context.Context, req *mcp.CompleteRequest) (*mcp.CompleteResult, error) {
	empty := &mcp.CompleteResult{Completion: mcp.CompletionResultDetails{Values: []string{}}}
	p := req.Params
	if p == nil || p.Ref == nil || p.Ref.Type != "ref/prompt" || p.Argument.Name != "house_id" {
		return empty, nil
	}
	houses, err := h.svc.AuctionHouses(ctx, wow.DefaultRuleset)
	if err != nil {
		h.log.Info("house completion unavailable", "error", err)
		return empty, nil
	}
	var values []string
	for _, x := range houses.Houses {
		id := strconv.FormatInt(x.ID, 10)
		if strings.HasPrefix(id, strings.TrimSpace(p.Argument.Value)) {
			values = append(values, id)
		}
	}
	slices.Sort(values)
	total := len(values)
	values = values[:min(total, 100)]
	return &mcp.CompleteResult{Completion: mcp.CompletionResultDetails{Values: append([]string{}, values...), Total: total, HasMore: total > len(values)}}, nil
}
