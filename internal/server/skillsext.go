package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AImaginationLab/wow-forever-mcp/internal/wow"
	"github.com/AImaginationLab/wow-forever-mcp/skills"
)

// SkillsExtension is the official MCP Skills extension identifier
// (SEP-2640): skills/list and skills/get, with files served by resources/read.
const SkillsExtension = "io.modelcontextprotocol/skills"

const skillTTLMs = 3_600_000 // skills only change with a new release

type skillFile struct {
	URI    string `json:"uri"`
	Digest string `json:"digest"`
	Size   int    `json:"size"`
}

type skillEntry struct {
	URI         string            `json:"uri"`
	Frontmatter map[string]string `json:"frontmatter"`
	Resources   []skillFile       `json:"resources"`
}

type skillsListParams struct {
	mcp.ParamsBase
	Cursor string `json:"cursor,omitempty"`
}

type skillsListResult struct {
	mcp.ResultBase
	ResultType string       `json:"resultType"`
	Skills     []skillEntry `json:"skills"`
	TTLMs      int          `json:"ttlMs"`
	CacheScope string       `json:"cacheScope"`
}

type skillsGetParams struct {
	mcp.ParamsBase
	URI string `json:"uri"`
}

type skillsGetResult struct {
	mcp.ResultBase
	ResultType string     `json:"resultType"`
	Skill      skillEntry `json:"skill"`
	TTLMs      int        `json:"ttlMs"`
	CacheScope string     `json:"cacheScope"`
}

func skillURI(name string) string { return "skill://" + name + "/SKILL.md" }

// registerSkills serves the embedded skills through the Skills extension:
// each SKILL.md is a resource, and skills/list and skills/get describe them
// with a manifest (URI, SHA-256 digest, size) computed from the served bytes.
func registerSkills(s *mcp.Server, all []skills.Skill) {
	entries := make([]skillEntry, 0, len(all))
	byURI := map[string]skillEntry{}
	for _, sk := range all {
		uri := skillURI(sk.Name)
		sum := sha256.Sum256(sk.Content)
		e := skillEntry{
			URI:         uri,
			Frontmatter: sk.Frontmatter,
			Resources:   []skillFile{{URI: uri, Digest: "sha256:" + hex.EncodeToString(sum[:]), Size: len(sk.Content)}},
		}
		entries = append(entries, e)
		byURI[uri] = e
		content := string(sk.Content)
		s.AddResource(&mcp.Resource{URI: uri, Name: sk.Name, Title: title(sk.Name), Description: sk.Description,
			MIMEType: "text/markdown", Size: int64(len(sk.Content))},
			func(_ context.Context, _ *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				return &mcp.ReadResourceResult{
					Contents:  []*mcp.ResourceContents{{URI: uri, MIMEType: "text/markdown", Text: content}},
					Cacheable: mcp.Cacheable{TTLMs: skillTTLMs, CacheScope: "public"},
				}, nil
			})
	}
	must(mcp.AddReceivingCustomMethod(s, "skills/list", func(context.Context, *mcp.ServerSession, *skillsListParams) (*skillsListResult, error) {
		return &skillsListResult{ResultType: "complete", Skills: entries, TTLMs: skillTTLMs, CacheScope: "public"}, nil
	}))
	must(mcp.AddReceivingCustomMethod(s, "skills/get", func(_ context.Context, _ *mcp.ServerSession, p *skillsGetParams) (*skillsGetResult, error) {
		if p == nil || p.URI == "" {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "skills/get needs params.uri, a skill URI from skills/list"}
		}
		e, ok := byURI[p.URI]
		if !ok {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: fmt.Sprintf("unknown skill %q; call skills/list", wow.Clean(p.URI, 200))}
		}
		return &skillsGetResult{ResultType: "complete", Skill: e, TTLMs: skillTTLMs, CacheScope: "public"}, nil
	}))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
