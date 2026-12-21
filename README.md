# wow-forever-mcp

A local [Model Context Protocol](https://modelcontextprotocol.io) server, written
in Go, that gives an AI assistant **read-only** access to **World of Warcraft
Forever** data from Blizzard's official Battle.net API: items and recipes,
auction house prices per house, and public character profiles.

It also ships trader tools (recipe profit, market depth, deals, vendor flips,
the Darkmoon Faire) and guided workflows as Agent Skills and MCP prompts.

It runs on your machine over stdio, talks only to Blizzard, and keeps nothing
on disk.

> **Unofficial; not affiliated with Blizzard Entertainment.** World of Warcraft
> and Battle.net are trademarks of Blizzard Entertainment, Inc. This project
> uses Blizzard's public API under its terms and needs your own API client.

## Get API credentials

1. Sign in at [develop.battle.net](https://develop.battle.net/access/clients).
2. Create a client. Any name works; no redirect URL is needed.
3. Copy the **client id** and **client secret**. Keep the secret private.

## Install

With Go 1.26 or newer:

```sh
go install github.com/AImaginationLab/wow-forever-mcp/cmd/wow-forever-mcp@latest
```

Or build from source:

```sh
git clone https://github.com/AImaginationLab/wow-forever-mcp
cd wow-forever-mcp
go build -o wow-forever-mcp ./cmd/wow-forever-mcp
```

`wow-forever-mcp -version` prints the version.

## Set up a client

### Claude Code

```sh
claude mcp add wow-forever \
  -e BLIZZARD_CLIENT_ID=your-client-id \
  -e BLIZZARD_CLIENT_SECRET=your-client-secret \
  -e WOW_REGION=us \
  -- wow-forever-mcp
```

Use the full path to the binary if it is not on your `PATH` (for example
`$(go env GOPATH)/bin/wow-forever-mcp`).

### Claude Desktop

Add this to `claude_desktop_config.json` (Settings → Developer → Edit Config):

```json
{
  "mcpServers": {
    "wow-forever": {
      "command": "/full/path/to/wow-forever-mcp",
      "env": {
        "BLIZZARD_CLIENT_ID": "your-client-id",
        "BLIZZARD_CLIENT_SECRET": "your-client-secret",
        "WOW_REGION": "us"
      }
    }
  }
}
```

Client config files store the secret in plain text. Give this server its own
API client, so you can revoke it alone, and prefer your client's secret store
where it has one.

## Configuration

Environment variables only: there are no config files, and secrets are never
accepted as flags (flags are visible in `ps`).

| Variable | Required | Default | Meaning |
| --- | --- | --- | --- |
| `BLIZZARD_CLIENT_ID` | yes | | API client id |
| `BLIZZARD_CLIENT_SECRET` | yes | | API client secret |
| `WOW_REGION` | no | `us` | `us` or `eu` |
| `WOW_DEFAULT_HOUSE` | no | | auction house id used when a tool call gives none |
| `WOW_MAX_REQUESTS_PER_SECOND` | no | `5` | clamped to 1-50 |
| `WOW_MAX_REQUESTS_PER_HOUR` | no | `3000` | rolling hour, clamped to 1-30000 |
| `WOW_LOG_LEVEL` | no | `info` | `debug`, `info`, `warn` or `error` (logs go to stderr) |

If a required variable is missing the server exits with a message naming it
(never its value).

## Tools

All tools are read-only and annotated `readOnlyHint: true`,
`destructiveHint: false`, `idempotentHint: true`, `openWorldHint: true`. Each
returns `structuredContent` that matches its `outputSchema`, plus a short text
summary and the same JSON as text. Prices are copper integers with a readable
`"1g 23s 45c"` form (100 copper = 1 silver, 100 silver = 1 gold).

| Tool | What it returns | Example arguments |
| --- | --- | --- |
| `wow_list_auction_houses` | house id, name, faction, unofficial realm type | `{"ruleset_id": 1}` |
| `wow_search_items` | up to 25 items, best name match first: id, name, quality, item level, class | `{"query": "linen cloth", "limit": 5}` |
| `wow_get_item` | details, stats, effects, vendor buy price per item, vendor stack size, vendor sell price | `{"item_id": 2589}` |
| `wow_get_recipe` | reagents, crafted item, crafted quantity | `{"recipe_id": 1234}` (ids from `wow_get_character_professions`) |
| `wow_get_auction_prices` | per item: cheapest, market and quantity-weighted median unit price, quantity, auctions, snapshot time | `{"item_ids": [2589, 2996], "house_id": 116}` |
| `wow_get_character` | level, class, race, faction, guild, last login | `{"character": "name-surname"}` |
| `wow_get_character_professions` | skills (points/max) and known recipes | `{"character": "name-surname"}` |
| `wow_get_character_equipment` | slot, item, item level, quality, stats | `{"character": "name-surname"}` |

Characters are written `name-surname` (WoW Forever has no realms). The API has
no bags, bank, gold or mail, so neither does this server.

Invalid input, unknown ids and API problems come back as tool errors
(`isError: true`) with a message that says what to do next.

### Auction houses

`wow_list_auction_houses` lists a ruleset's houses (1 PvP, 2 Normal,
3 Roleplay, 15 Roleplay PvP). **Each house is a separate market**: the same
item can have very different prices and quantities on two Horde houses.

The tool also gives a realm type per house from a **community mapping that
Blizzard has not confirmed** (alliance/horde/blackwater: PvP 110/113/116,
Normal 111/114/117, reserved and empty 112/115/118, Roleplay 119/120/121,
RP-PvP 123/124/125). Treat it as a hint.

Prices come from Blizzard's hourly snapshots of commodities and regular
auctions. A regular auction's unit price is its buyout divided by its
quantity; bid-only auctions are left out. The **market price** is the unit
price at which the cheapest 5% of listed units are used up, so a few one-off
cheap listings do not distort it.

## Trader tools

Seven tools turn the hourly snapshots into decisions. They share one order
book: every listing (commodities plus regular auctions) at its unit price,
sorted and merged into price tiers.

- **Market price**: the unit price at which the cheapest 5% of listed units
  are used up, so a few one-off cheap listings cannot inflate a profit.
- **Cost to buy N**: the cheapest way to get N units. Commodities can be
  bought unit by unit, but a regular auction is bought whole at its buyout, so
  a single cheaper unit can beat a big cheap lot, and the units bought can
  exceed N (the output says so). `short_by` says how many units are missing
  when too few are listed.
- **After the cut**: every sale is counted after the auction house's 5% cut.
- **Unknown is never 0**: a missing price makes the profit `null`, with a
  reason, instead of a guess.

| Tool | What it answers | Example arguments |
| --- | --- | --- |
| `wow_price_recipe` | Reagent costs, product value after the cut, profit and margin for N crafts | `{"recipe_id": 1234, "house_id": 116, "crafts": 5}` |
| `wow_character_crafts` | A character's known recipes ranked by profit per craft, with product liquidity | `{"character": "name-surname", "house_id": 116, "limit": 10}` |
| `wow_market_depth` | Price tiers, cost to buy a quantity, and a list price 1c under the market | `{"item_id": 2589, "house_id": 116, "quantity": 200}` |
| `wow_find_deals` | Items listed at or below 70% of their market price, and the relist profit | `{"house_id": 116, "min_profit_copper": 50000}` |
| `wow_vendor_flips` | Everyday vendor goods that sell for more on the auction house | `{"house_id": 116}` |
| `wow_darkmoon_faire` | The next Faire's dates, deck verdicts (Build / Buy the deck / No profit after the 5% AH cut) and cost per ticket | `{"house_id": 116}` |
| `wow_profession_materials` | The reagents a character's recipes use, with prices, usage and deals | `{"character": "name-surname", "house_id": 116}` |

Notes:

- `wow_character_crafts` and `wow_profession_materials` look up up to 200
  recipes. The first call can take a while under the rate limits; the static
  data is then cached in memory for 24 hours. Every multi-lookup call stops at
  90 seconds, or after 5 failed lookups in a row, and returns what it has with
  a note; calling again continues from the cache.
- `wow_find_deals` reads only the snapshot already fetched for the house, with
  no per-item requests (names are looked up for the returned items only).
  **Listings can be wrong or bait; check in game before buying.**
- `wow_vendor_flips` uses a curated list of about 60 everyday goods (dyes,
  vials, threads, flux, spices...) in
  [`internal/wow/data/vendor_goods.json`](internal/wow/data/vendor_goods.json).
  The list is community maintained: corrections are welcome.
- Darkmoon Faire dates are computed (setup on the first Friday of the month,
  open the following Monday to Sunday, Elwynn Forest in odd months and
  Mulgore in even months) and labelled "estimated (community schedule)".

### Why stateless

Every answer is computed from Blizzard's live data when you ask. The server
keeps no files, database, history or user data; the only memory is a
process-lifetime cache that protects the rate limits. So there is nothing to
back up, leak or clean up, and two people running it get the same answers
from the same data. The trade-off: there is no sales history, so "market
price" describes the listings now, not what actually sold.

## Skills and prompts

Four guided workflows chain the tools and explain how to read the numbers:

| Skill / prompt | Flow |
| --- | --- |
| `wow-crafting-advisor` | `wow_character_crafts` → `wow_price_recipe` for the top picks → `wow_market_depth` on the products → a short plan |
| `wow-material-shopper` | `wow_profession_materials` → `wow_market_depth` for the deals worth buying |
| `wow-deal-hunter` | `wow_find_deals` + `wow_vendor_flips` → depth checks |
| `wow-faire-prep` | `wow_darkmoon_faire` → depth on the best deck and turn-ins |

They are available three ways:

- **Agent Skills in this repo**: [`skills/<name>/SKILL.md`](skills). For Claude
  Code, copy them into your skills folder:

  ```sh
  cp -R skills/wow-* ~/.claude/skills/
  ```

- **Over MCP, through the official Skills extension**
  (`io.modelcontextprotocol/skills`, SEP-2640): the server implements
  `skills/list` and `skills/get` and serves each `SKILL.md` as a
  `skill://<name>/SKILL.md` resource with a SHA-256 manifest. Hosts that support
  the extension can load them directly.
- **As MCP prompts** with the same names, for clients without skills support.
  The `house_id` argument offers completion from the house list (cached); item
  names are not completed, since that would cost a request per keystroke.

## Rate limits and caching

- Blizzard allows 36,000 requests an hour and 100 a second per client. This
  server stays well below: by default 5 a second (token bucket) and 3,000 in
  any rolling hour. Every HTTP attempt counts, including token requests and
  retries.
- Over the hourly cap a call fails at once with a clear message; a call waits
  at most 5 seconds for a per-second slot. Nothing queues without limit.
- 429 and 5xx answers are retried at most twice with jittered backoff,
  honouring `Retry-After`; a 401 refreshes the token once.
- Identical concurrent requests share one HTTP call, and a cancelled call
  starts no new requests.
- "Not found" answers are cached too (1 hour for static data, 1 minute for
  profiles), so unknown ids and the namespace fallback are not requested again.
- Caches live in memory only and have byte budgets: static data (items,
  recipes, search, house lists) for up to 24 hours, profiles for 5 minutes, and auction snapshots
  per house until Blizzard's `Last-Modified` changes (checked with
  `If-Modified-Since` at most every 5 minutes).

## Security model

- **stdio only.** No network listener. stdout carries only MCP JSON-RPC
  messages; logs go to stderr.
- **Secrets.** The client secret and access token live in memory only, are
  never logged or returned, and are scrubbed from error messages. The token is
  sent only in the `Authorization` header.
- **No SSRF.** The server contacts only `https://oauth.battle.net` and
  `https://{us|eu}.api.blizzard.com`. Tools never accept a URL or path, any
  other host is blocked, redirects are refused, and paths are built from
  validated values with URL escaping. Every request has a timeout.
- **Input validation.** Ids must be positive 32-bit integers, characters must
  be `name-surname` with letters only, and every list is capped. Bad input
  returns a tool error explaining the fix.
- **Size caps.** Responses are capped (2 MiB for JSON, 64 MiB for auction
  snapshots, which are decoded as a stream).
- **Supply chain.** Dependencies: the official MCP Go SDK and its JSON Schema
  library. CI runs `gofmt`, `go vet`, `go test -race` and `govulncheck` with
  read-only permissions and actions pinned to commit SHAs.

See [DESIGN.md](DESIGN.md) for details and [SECURITY.md](SECURITY.md) to
report a vulnerability.

### Prompt injection

Character names, guild names and item texts are written by players or come
from the game. The server treats them as **untrusted data**: it removes
control and invisible formatting characters and caps their length. They are
returned as data fields and, after the same cleaning, inside the short text
summaries; the server never turns them into instructions. Your assistant
should treat them as player-written text.

## Privacy

No telemetry, no analytics, no files. The server talks only to Blizzard's API,
and only when a tool is called or when your client asks for `house_id`
completions on a prompt (that fetches the house list, then caches it for an
hour). Character lookups use Blizzard's public profile data.

## Development

```sh
go test -race ./...
go vet ./...
gofmt -l .
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

Tests run against an in-process fake of the Blizzard API with synthetic data,
so they need no credentials and make no network calls. See
[CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE) © 2026 AImaginationLab
