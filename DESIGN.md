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
- **MCP Apps:** extension `io.modelcontextprotocol/ui`, stable spec
  **2026-01-26**. Panels use `@modelcontextprotocol/ext-apps` **2.2.0**.
- **Node:** 26.15.1, pinned in `.nvmrc`, only to build the panels.

## Tools

All tools are read-only, prefixed `wow_`, and carry the annotations
`readOnlyHint: true`, `destructiveHint: false`, `idempotentHint: true`,
`openWorldHint: true` (`false` for `wow_holidays`, which makes no outside
calls). Each has an `inputSchema` with bounds, an inferred
`outputSchema`, `structuredContent`, and text content (a short summary plus
the serialized JSON).

| Tool | Input | Returns |
| --- | --- | --- |
| `wow_list_auction_houses` | `ruleset_id` (default 1) | house id, name, faction, unofficial realm type |
| `wow_find_auction_house` | `character` | faction, ruleset, house and neutral house (or candidates), a `WOW_DEFAULT_HOUSE` hint |
| `wow_search_items` | `query`, `limit` (1-25, default 10) | id, name, quality, item level, class |
| `wow_get_item` | `item_id` | item details, stats, vendor prices |
| `wow_get_recipe` | `recipe_id` | reagents, crafted item, crafted quantity |
| `wow_get_auction_prices` | `item_ids` (1-25), `house_id`, `ruleset_id` | cheapest, market, weighted median, quantity, auctions, snapshot time |
| `wow_get_character` | `character` (`name-surname`) | level, class, race, faction, guild, last login |
| `wow_get_character_professions` | `character` | skills and known recipes |
| `wow_get_character_equipment` | `character` | slot, item, item level, quality, stats |
| `wow_price_recipe` | `recipe_id`, `house_id`, `crafts` (1-200) | reagent costs, product value after the cut, profit, margin |
| `wow_character_crafts` | `character`, `house_id`, `limit`, `max_recipes` | known recipes ranked by profit per craft |
| `wow_market_depth` | `item_id`, `house_id`, `quantity` | tiers, cost to buy, suggested list price |
| `wow_find_deals` | `house_id`, `max_ratio`, `min_profit_copper`, `limit` | listings far under the market, relist profit |
| `wow_vendor_flips` | `house_id`, `min_profit_copper`, `limit` | vendor goods that resell for a profit |
| `wow_darkmoon_faire` | `house_id`, `today` | Faire dates, deck verdicts, cost per ticket |
| `wow_profession_materials` | `character`, `house_id`, `max_recipes`, `limit` | a character's reagents, prices, deals |
| `wow_holidays` | `today`, `days` (1-400, default 90), `house_id` (echoed) | events on now or starting within `days`: dates, status, days left or until start, confirmed |

Five workflows (`wow-choose-house`, `wow-crafting-advisor`,
`wow-material-shopper`, `wow-deal-hunter`, `wow-faire-prep`) ship as Agent
Skills in `skills/`, are served over the official **Skills extension**
(`io.modelcontextprotocol/skills`,
[SEP-2640](https://modelcontextprotocol.io/seps/2640-skills-extension), Final;
spec in `modelcontextprotocol/ext-skills`), and are mirrored as MCP prompts with
`house_id` completion.

Eleven tools link to one of five panels through `_meta.ui.resourceUri`
(`ui.ToolPanels`): `ui://wow-forever/market` (deals, flips, crafts,
materials), `depth`, `character` (the three character tools and the house
finder), `holidays` and `faire`. Each panel is a resource of type
`text/html;profile=mcp-app` whose `_meta.ui` has an empty `csp` and
`prefersBorder: true`.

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
- `internal/ui`: embeds the built panels (`panels/*.html`), serves them as
  resources, and maps tools to panels.
- `ui`: the panels' TypeScript source (`src/panels/<name>`, shared code in
  `src/shared`), tests, a local preview host (`dev`) and the build script.
- `internal/blizzardtest`: a fake Blizzard API (TLS) with synthetic data, for tests only.
- `skills`: the Agent Skills (`<name>/SKILL.md`) and a package embedding them.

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
- **Caching.** Memory only, byte-budgeted with LRU eviction. 404s are cached
  too (1 h static, 1 min profiles, 5 min otherwise). Static data 24 h,
  profiles 5 min (32 MiB together); auction snapshots per house and
  `Last-Modified`, revalidated with `If-Modified-Since` (64 MiB).
- **Untrusted text.** Names, guilds and item text come from players and the
  game. Control and format characters (including newlines and bidi overrides)
  are removed, lengths are capped, and text is returned only as data fields.
- **Panels.** No network: the resource CSP allows no outside domains, panels
  don't call `fetch`, and the build leaves out Vite's preload polyfill, which
  contains one. Each panel also carries a meta CSP that blocks connections,
  frames, workers, objects, `<base>` and form posts, so this holds when a host
  sends no policy. Game and player text reaches the page only as text nodes. A
  test fails on HTML parsers and setters (`innerHTML`, `DOMParser`,
  `insertAdjacentHTML`, `srcdoc` and similar), string-to-code calls (`eval`,
  `Function`, timers), `setAttribute` with a name other than `aria-*`, `role`,
  `type` or `data-*`, assignments to `href`, `src` and `cssText`, `javascript:`
  URLs, element tags that are not string literals, and network or navigation
  calls, anywhere in `ui/src`. A Go test checks the built panels for network
  calls and HTML sinks and for the meta tag. Panels call only this server's
  read-only tools, through the host (ruling 40).
- **Supply chain.** Direct Go dependencies: the MCP Go SDK and
  `github.com/google/jsonschema-go` (see rulings). `go.sum` is committed. CI
  runs `gofmt`, `go vet`, `go test -race` and `govulncheck` with
  `contents: read` and actions pinned to commit SHAs; Dependabot watches Go
  modules and actions weekly. The panels' npm packages are pinned to exact
  versions with a committed `package-lock.json`. CI installs them with
  `npm ci --ignore-scripts`, so no install scripts run, then runs
  `npm audit --audit-level=high`, the type check, the tests and the build;
  Dependabot watches `ui/` weekly with a 7-day cooldown.

## Rulings

Decisions made without the owner, each with its cost if wrong.

1. **Dual-era protocol.** Serve every version the SDK supports instead of only
   2026-07-28. *Cost:* none known; narrowing later is one option.
2. **`jsonschema-go` as a direct dependency** to put bounds (`minimum`,
   `maxItems`, `default`...) in input schemas. It is already the SDK's own
   dependency at the same version, so the binary gains no code. *Cost:* one more
   module for Dependabot to bump.
3. **Own singleflight and rate limiter** (about 150 lines) instead of
   `golang.org/x/sync` and `x/time`. Those modules are already in the binary
   through the SDK, so this saves no code; the reasons are behaviour the
   libraries do not give as-is: a shared call that survives one caller's
   cancellation, a caller whose context is done starting nothing, and a
   limiter that refuses (instead of queueing) past a 5 s wait or the hourly cap.
   *Cost:* code we maintain.
4. **Text content = short summary + serialized JSON.** The brief asks for a
   summary; the spec says structured results SHOULD also be serialized as text.
   *Cost:* some duplicated tokens for clients that read both.
5. **Capabilities are listed explicitly**: `tools`, `prompts`, `resources`
   (the skill files and panels), `completions` (house ids) and `extensions`
   (`io.modelcontextprotocol/skills`, and `io.modelcontextprotocol/ui` with
   the panel MIME type). The SDK's default would also add
   `logging`, which 2026-07-28 deprecates. *Cost:* clients cannot raise the log
   level over MCP; use `WOW_LOG_LEVEL`.
6. **Locale fixed to `en_US`.** *Cost:* other languages are not available.
7. **All redirects refused**, not only cross-host ones. *Cost:* a future
   same-host redirect would fail with a clear error.
8. **Bid-only auctions are left out of prices**; a regular auction ranks at
   `buyout / quantity` rounded down (at least 1c), but is bought whole at its
   exact buyout (see ruling 26). *Cost:* bid-only listings are invisible.
9. **Auction snapshots are reused for 5 minutes**, then revalidated with
   `If-Modified-Since`. *Cost:* up to 5 minutes' lag after a new snapshot.
10. **Equipment item levels come from the item endpoint** (the equipment
    response has none), cached 24 h; a failed lookup leaves `item_level` empty
    with a note. *Cost:* up to one request per slot on a cold cache.
11. **Not found is a tool error** (`isError`) with a hint, never retried or
    logged as a failure. Items with no listings are not errors. *Cost:* a client
    that wants `found: false` must read the message.
12. **Search uses `static-forever` only**, asks for one page of 100 hits and
    ranks them locally: exact name, then prefix, then all query words, then the
    rest (lowest id first within a rank), before `limit`. Item and recipe
    lookups fall back through `static-classic1x` and `static`. *Cost:* items
    only in the fallback namespaces are found by id, not name; a match beyond
    the first 100 hits (in id order) is missed.
13. **Character input is lowercased** before the strict check, so
    `Testy-Mctestface` works. *Cost:* none known.
14. **Ruleset and house ids are not restricted to today's known values**, only
    to positive `int32`; unknown ids come back as not found. *Cost:* one wasted
    request for a typo.

### Phase 2 rulings (trader tools and skills)

15. **One order book** (`internal/orderbook`) prices everything; phase 1's
    prices were rebuilt on it rather than duplicated. A price <= 0 is unknown
    and skipped. *Cost:* none known.
16. **Stateless.** Every answer comes from live data at call time; only
    process-lifetime memory caches exist. *Cost:* no sales history, so the
    market price reflects listings, not sales.
17. **Skills over MCP via the official extension.** The Go SDK has no skills
    API, so `skills/list` and `skills/get` are custom methods and files are
    resources; the manifest digests are computed from the served bytes. The
    same files ship in `skills/` and as prompts, since host support for the
    extension is still young. *Cost:* if the extension's wire format changes,
    these two methods need updating.
18. **Prompts reuse the skill names** (`wow-crafting-advisor`...) instead of
    the brief's optional `plan_crafting_session`/`faire_prep`, so one flow has
    one name everywhere. *Cost:* none known.
19. **House-based tools also accept `ruleset_id`** (default 1), for
    consistency with `wow_get_auction_prices`. *Cost:* one more optional field.
20. **Recipes are considered lowest id first** when capped by `max_recipes`,
    and lookups run on 4 workers so the per-second limiter never queues more
    than a few requests. *Cost:* with over 200 known recipes, the highest ids
    are skipped (the output says how many).
21. **A reagent that is only partly listed** gets `status: short` with the
    partial total, and makes profit null. *Cost:* a recipe that is one unit
    short shows no profit.
22. **Deals:** threshold `floor(max_ratio x market)`; profit relists every deal
    unit at the market price after the cut. *Cost:* optimistic when the deal
    units exceed what sells; the output warns about bait.
23. **Vendor flips** rank by exact profit per unit (computed per vendor stack,
    so goods sold 200 for a few copper are not rounded away); a purchase price
    of 0 means unknown. The embedded list keeps ids, names and vendor types
    only. *Cost:* the list needs community upkeep.
24. **Darkmoon decks** cost their 8 cards at each card's cheapest listing;
    verdicts are Build (net > 0), Buy the deck (deck <= cards), No profit after
    the 5% AH cut, or a reason when unknown. *Cost:* thin card markets can make
    "Build" optimistic; the depth tool shows the real cost.
25. **The Faire schedule is computed** from the community rule and labelled an
    estimate; months starting on a Saturday get an extra caution note.
    *Cost:* a schedule change by Blizzard makes dates wrong until updated.

### Fix-wave rulings (after the live test and security review)

26. **Cost to buy N is the cheapest plan, with regular auctions indivisible.**
    Commodity units are divisible; a regular auction is bought whole at its
    exact buyout. The plan is an exact 0/1 knapsack over the lots (divisible
    units filled cheapest first) when lots x (N + 1) <= 4,000,000; beyond that it
    searches the cheapest lots that fit that budget (at least 16) and keeps the
    better of that and buying in strict price order, so it is never worse than
    the price-order walk (checked by a randomized test). Above 250,000 units it
    walks in price order. `bought` can exceed N; every output fed by it
    (recipe reagents, `wow_character_crafts` rows, market depth, Faire cards and
    turn-ins) then carries a note. Deal costs use the exact cost of every
    listing at or below the deal price. *Cost:* very large books with many lots
    may get a slightly dearer plan than the true optimum.
27. **One fan-out helper** for every multi-lookup tool: 4 workers. It stops
    dispatching when the caller cancels or at a 90 s deadline (aborting lookups
    in flight, which count as neither done nor failed), or after 5 non-404
    errors in a row (lookups in flight then still finish and are kept). It
    returns partial results with a note; ids never looked up are reported as
    such, never treated as found. A panic in a lookup becomes an error.
    *Cost:* a slow first call may return partial results; calling again
    continues from the cache.
28. **Panic recovery middleware** around every MCP handler returns a JSON-RPC
    internal error and logs only the method and the panic's type. *Cost:* the
    log has less detail for debugging.
29. **Two character patterns.** The input schema carries a portable shape
    check, `^[^-\s]{2,24}-[^-\s]{2,24}$` (no `\p{L}`, which not every JSON
    Schema validator understands); the handler applies the strict
    letters-only `^\p{L}{2,24}-\p{L}{2,24}$` with an actionable message.
    *Cost:* shape errors (no hyphen, spaces) get the SDK's terser pattern
    message; the field description explains the format.
30. **Skill frontmatter is a strict YAML subset**: flat `key: value` lines
    (a space after the colon), and values that are either quoted once without
    escapes or plain scalars YAML reads as the same string (no leading
    indicator, no `: `, no ` #` or tab-`#` comment, not a boolean, null or
    number). Anything else fails the tests. *Cost:* richer YAML needs a parser
    change.
31. **Secrets are stored behind a pointer**, so reflection-based printing of an
    unexported field shows an address, never the value. *Cost:* none known.
32. **Panics never leak their value.** The shared-call (singleflight) recovery
    returns a generic "internal error" and logs only the panic's type, like the
    handler middleware (ruling 28); `main` makes the stderr logger the slog
    default so packages without a logger log there. *Cost:* less detail when
    debugging a panic.

### MCP Apps rulings (panels and the house finder)

33. **Panels use the official ext-apps library and plain TypeScript, no
    React.** *Cost:* a Node toolchain and npm dependencies in a Go repo;
    tables and tabs are hand-built.
34. **One self-contained HTML file per panel** (five), with the shared code
    and the library inlined by `vite-plugin-singlefile`. *Cost:* the library
    is repeated in each file, so the binary is bigger.
35. **Built panels are committed**, so `go install` needs no Node. CI
    rebuilds them and fails on any difference, and the build fails when a
    panel is over 512 KiB. *Cost:* generated files in diffs.
36. **Tools carry `_meta.ui.resourceUri` for every client**, not only those
    that declare the UI extension: tools are registered before `initialize`,
    the server is stateless, and hosts without MCP Apps ignore unknown
    `_meta` and get the same text. *Cost:* a few bytes of metadata for
    clients without panels.
37. **Panels render only the `structuredContent` the server already
    returns; text answers are unchanged.** *Cost:* hosts that show panels
    still send the JSON text to the model.
38. **Fields added for panels** (`house_label` and `snapshot_time` on trader
    results, `listed_quantity` and `quality` on deals, `quality` on market
    depth, `product_item_id` on crafts) come from data already fetched;
    nothing is removed or renamed and no Blizzard request is added. *Cost:*
    slightly larger results.
39. **No network or images in panels.** *Cost:* no item icons.
40. **Panels call tools only on clicks**, plus one automatic
    `wow_get_character` call when the Character panel opens from a
    non-profile result and needs its header; nothing runs on a timer. Failed
    calls are not cached and retry on the next click. *Cost:* data is not
    refreshed on its own.
41. **The Character panel opened with the profile shows no tab** until one is
    chosen, rather than making a second automatic call. *Cost:* one more click.
42. **Calendar dates (YYYY-MM-DD) are shown as UTC calendar dates**, so they
    don't shift with the viewer's time zone. *Cost:* none known.
43. **The Holidays panel offers the Faire plan only on the current or next
    Faire**, because `wow_darkmoon_faire` plans only that one. *Cost:* no plan
    for later Faires.
44. **Holidays come from a hand-kept list** (`internal/wow/data/holidays.json`)
    with unconfirmed dates marked; Faires keep their computed estimate label
    and are not marked confirmed. *Cost:* the list needs updating each year.
45. **The house finder uses the unofficial realm-type mapping**, says so, and
    also offers the neutral Blackwater house of the same realm type; with no
    match it lists candidates instead of guessing. Ruleset and realm-type
    names are compared as letters only, with "Roleplay" as "RP" and "Normal"
    as "PvE", so "Roleplay PvP" matches "RP-PvP". It takes no `ruleset_id`,
    since every house is under ruleset 1. *Cost:* wrong where the community
    mapping is wrong.
46. **The house choice lives in the chat or in `WOW_DEFAULT_HOUSE`** (ruling
    16). The instructions name the default house when one is set, and
    otherwise point to `wow-choose-house`. *Cost:* each new chat chooses again
    unless the variable is set.
47. **Dependabot npm updates are rebuilt and committed by hand**; a workflow
    that commits the rebuilt panels would need write access in CI. *Cost:* one
    manual step per update.
48. **Panels were checked by hand**: the Market panel in Claude Desktop, and
    all five panels in the local preview host (`ui/dev`). Terminal clients
    such as Claude Code show text. *Cost:* the other four panels have not been
    seen in Claude Desktop, and other MCP Apps hosts are untested.
