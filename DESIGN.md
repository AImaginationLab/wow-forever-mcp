# Design

`wow-forever-mcp` is a local MCP server (stdio only) that gives an AI assistant
read-only access to WoW Forever data from Blizzard's Battle.net API.

## Versions

- **MCP specification:** targets **2026-07-28**, the newest dated revision
  (stateless requests with per-request `_meta`, `server/discover`, required
  `resultType`). The SDK also serves legacy clients that open with the
  `initialize` handshake (2025-11-25 and earlier), so today's clients work too.
- **SDK:** `github.com/modelcontextprotocol/go-sdk` **v1.9.1** (latest tag). It
  registers `server/discover`, validates tool input against `inputSchema`,
  validates output against `outputSchema`, and fills `structuredContent`.
- **Go:** 1.26 or newer (`go.mod`); CI tests on `oldstable` and `stable`.

## Tools

All tools are read-only, prefixed `wow_`, and carry the annotations
`readOnlyHint: true`, `destructiveHint: false`, `idempotentHint: true`,
`openWorldHint: true`. Each has an `inputSchema` with bounds, an inferred
`outputSchema`, `structuredContent`, and text content (a short summary plus
the serialized JSON).

| Tool | Input | Returns |
| --- | --- | --- |
| `wow_list_auction_houses` | `ruleset_id` (default 1) | house id, name, faction, unofficial realm type |
| `wow_search_items` | `query`, `limit` (1-25, default 10) | id, name, quality, item level, class |
| `wow_get_item` | `item_id` | item details, stats, vendor prices |
| `wow_get_recipe` | `recipe_id` | reagents, crafted item, crafted quantity |
| `wow_get_auction_prices` | `item_ids` (1-25), `house_id`, `ruleset_id` | cheapest, market, weighted median, quantity, auctions, snapshot time |
| `wow_get_character` | `character` (`name-surname`) | level, class, race, faction, guild, last login |
| `wow_get_character_professions` | `character` | skills and known recipes |
| `wow_get_character_equipment` | `character` | slot, item, item level, quality, stats |

## Layout

- `cmd/wow-forever-mcp`: reads the environment, wires everything, runs stdio.
- `internal/config`: environment parsing, defaults and clamping.
- `internal/blizzard`: OAuth token, HTTP client, host guard, rate limiter,
  retries, byte-budgeted cache, size limits, secret scrubbing.
- `internal/secret`: a redacting secret type and an error scrubber.
- `internal/flight`: a small generic singleflight.
- `internal/orderbook`: the one place that turns listings into prices (tiers,
  cheapest, market price, weighted median, cost to buy N, the AH cut).
- `internal/wow`: typed endpoints, namespace fallback, auction streaming and
  price maths, input validation, text sanitising.
- `internal/server`: MCP tool definitions, schemas, summaries.
- `internal/blizzardtest`: a fake Blizzard API (TLS) with synthetic data, for tests only.

## Security model

- **Transport.** stdio only, no listener. stdout carries only JSON-RPC (the SDK
  writes it); all logs go to stderr through `log/slog`.
- **Secrets.** Credentials come only from `BLIZZARD_CLIENT_ID` and
  `BLIZZARD_CLIENT_SECRET`; no flags, no files. The secret and the access token
  are held in a redacting type (`String`, `GoString`, `LogValue` print
  `[REDACTED]`), kept in memory only, and scrubbed (along with any
  `Bearer`/`Basic` credential) from every error that leaves `internal/blizzard`.
  The token is sent only as `Authorization: Bearer`, never in a URL. Startup
  errors name missing variables, never values.
- **No SSRF.** Requests go only to `https://oauth.battle.net` and
  `https://{us|eu}.api.blizzard.com`, chosen from a region enum. A guard
  transport rejects any other scheme or host, redirects are refused, and tools
  never accept a URL or path. Path segments are built from validated values with
  `url.PathEscape`; search text goes through `url.Values`.
- **Timeouts.** Every request has a deadline (30 s, 120 s for auction
  snapshots), plus dial, TLS and response-header timeouts.
- **Input validation.** Ids are positive `int32`; the character is two
  letter-only parts (accented letters allowed), lowercased, 2-24 letters each;
  lists are capped (25 ids, 25 results); invalid input returns an `isError`
  result that says how to fix it.
- **Rate limiting.** A token bucket (default 5/s) plus a rolling hourly cap
  (default 3000/h) counts every HTTP attempt, token requests and retries
  included. Over the hourly cap a call fails at once with a clear error; a
  caller waits at most 5 s for a per-second slot, so no queue grows without
  bound. A 429's `Retry-After` is honoured (up to 30 s). At most 2 retries,
  with jitter, and only for 429 and 5xx; a 401 refreshes the token once.
  Identical concurrent requests share one HTTP call (singleflight).
- **Size caps.** Every body goes through a limited reader that fails loudly:
  2 MiB for JSON, 64 MiB for auction snapshots, 64 KiB for the token. Auction
  snapshots are decoded as a stream and reduced to per-item price ladders.
- **Caching.** Memory only, byte-budgeted with LRU eviction: static data 24 h,
  profiles 5 min (32 MiB together); auction snapshots per house and
  `Last-Modified`, revalidated with `If-Modified-Since` (64 MiB).
- **Untrusted text.** Names, guilds and item text come from players and the
  game. Control and format characters (including newlines and bidi overrides)
  are removed, lengths are capped, and text is returned only as data fields.
- **Supply chain.** Direct dependencies: the MCP Go SDK and
  `github.com/google/jsonschema-go` (see rulings). `go.sum` is committed. CI
  runs `gofmt`, `go vet`, `go test -race` and `govulncheck` with
  `contents: read` and actions pinned to commit SHAs; Dependabot watches Go
  modules and actions weekly.

## Rulings

Decisions made without the owner, each with its cost if wrong.

1. **Dual-era protocol.** Serve every version the SDK supports instead of only
   2026-07-28. *Cost:* none known; narrowing later is one option.
2. **`jsonschema-go` as a direct dependency** to put bounds (`minimum`,
   `maxItems`, `default`...) in input schemas. It is already the SDK's own
   dependency at the same version, so the binary gains no code. *Cost:* one more
   module for Dependabot to bump.
3. **Own singleflight and rate limiter** (about 150 lines) instead of
   `golang.org/x/sync` and `x/time`, keeping direct dependencies minimal.
   *Cost:* code we maintain.
4. **Text content = short summary + serialized JSON.** The brief asks for a
   summary; the spec says structured results SHOULD also be serialized as text.
   *Cost:* some duplicated tokens for clients that read both.
5. **Only the `tools` capability is advertised** (the SDK would add `logging`,
   which 2026-07-28 deprecates). *Cost:* clients cannot raise the log level over
   MCP; use `WOW_LOG_LEVEL`.
6. **Locale fixed to `en_US`.** *Cost:* other languages are not available.
7. **All redirects refused**, not only cross-host ones. *Cost:* a future
   same-host redirect would fail with a clear error.
8. **Bid-only auctions are left out of prices**; a regular auction's unit price
   is `buyout / quantity`, rounded down. *Cost:* bid-only listings are invisible.
9. **Auction snapshots are reused for 5 minutes**, then revalidated with
   `If-Modified-Since`. *Cost:* up to 5 minutes' lag after a new snapshot.
10. **Equipment item levels come from the item endpoint** (the equipment
    response has none), cached 24 h; a failed lookup leaves `item_level` empty
    with a note. *Cost:* up to one request per slot on a cold cache.
11. **Not found is a tool error** (`isError`) with a hint, never retried or
    logged as a failure. Items with no listings are not errors. *Cost:* a client
    that wants `found: false` must read the message.
12. **Search uses `static-forever` only**; item and recipe lookups fall back
    through `static-classic1x` and `static`. *Cost:* items only in the fallback
    namespaces are not found by name, but are by id.
13. **Character input is trimmed and lowercased** before the strict check, so
    `Testy-Mctestface` works. *Cost:* none known.
14. **Ruleset and house ids are not restricted to today's known values**, only
    to positive `int32`; unknown ids come back as not found. *Cost:* one wasted
    request for a typo.
