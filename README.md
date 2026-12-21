# wow-forever-mcp

An MCP server for World of Warcraft Forever. It lets Claude (or any MCP client) look up items, recipes, auction house prices and characters through Blizzard's official API, and answer trader questions like "what should I craft tonight?"

It runs locally over stdio, only reads data, and doesn't save anything to disk.

*Unofficial. Not affiliated with Blizzard Entertainment. World of Warcraft and Battle.net are trademarks of Blizzard Entertainment, Inc.*

## Quick start

1. Create an API client at [develop.battle.net](https://develop.battle.net/access/clients) (any name, no redirect URL) and copy its client id and secret.
2. Install (Go 1.26+):

   ```sh
   go install github.com/AImaginationLab/wow-forever-mcp/cmd/wow-forever-mcp@latest
   ```

3. Add it to Claude Code:

   ```sh
   claude mcp add wow-forever \
     -e BLIZZARD_CLIENT_ID=your-client-id \
     -e BLIZZARD_CLIENT_SECRET=your-client-secret \
     -- wow-forever-mcp
   ```

   If `wow-forever-mcp` isn't on your `PATH`, use the full path, e.g. `$(go env GOPATH)/bin/wow-forever-mcp`.

For Claude Desktop, add this to `claude_desktop_config.json` (Settings → Developer → Edit Config):

```json
{
  "mcpServers": {
    "wow-forever": {
      "command": "/full/path/to/wow-forever-mcp",
      "env": {
        "BLIZZARD_CLIENT_ID": "your-client-id",
        "BLIZZARD_CLIENT_SECRET": "your-client-secret"
      }
    }
  }
}
```

These config files keep the secret in plain text, so give this server its own API client that you can revoke on its own.

To build from source instead: `git clone` this repo and run `go build ./cmd/wow-forever-mcp`.

## Things to ask

- "What's Red Dye going for on house 116, and what would 200 cost?"
- "What can name-surname craft for a profit right now?"
- "Which materials for my recipes are cheap today?"
- "Any vendor items I can flip on the auction house?"
- "Is it cheaper to build a Darkmoon deck or buy one?"

## Settings

Everything is set with environment variables. Secrets are never accepted as command-line flags, because flags show up in `ps`.

| Variable | Default | |
| --- | --- | --- |
| `BLIZZARD_CLIENT_ID` | required | your API client id |
| `BLIZZARD_CLIENT_SECRET` | required | your API client secret |
| `WOW_REGION` | `us` | `us` or `eu` |
| `WOW_DEFAULT_HOUSE` | none | auction house to use when a question doesn't name one |
| `WOW_MAX_REQUESTS_PER_SECOND` | `5` | 1 to 50 |
| `WOW_MAX_REQUESTS_PER_HOUR` | `3000` | 1 to 30,000 |
| `WOW_LOG_LEVEL` | `info` | logs go to stderr |

## Tools

| Tool | What it does |
| --- | --- |
| `wow_list_auction_houses` | Lists the auction houses (id, name, faction) |
| `wow_search_items` | Finds items by name, best match first |
| `wow_get_item` | Item details, stats and vendor prices |
| `wow_get_recipe` | A recipe's materials and what it makes |
| `wow_get_auction_prices` | Cheapest, market and median price and quantity listed, for up to 25 items |
| `wow_get_character` | Level, class, race, faction, guild |
| `wow_get_character_professions` | Skill levels and known recipes |
| `wow_get_character_equipment` | Equipped gear with item levels and stats |
| `wow_price_recipe` | Cost, value after the auction cut, and profit for a recipe |
| `wow_character_crafts` | A character's recipes ranked by profit right now |
| `wow_profession_materials` | The materials a character's recipes use, with prices and deals |
| `wow_market_depth` | The price ladder for an item, the cost to buy N, and a price to list at |
| `wow_find_deals` | Items listed well below their market price |
| `wow_vendor_flips` | Everyday vendor goods that sell for more on the auction house |
| `wow_darkmoon_faire` | Next Faire dates, build-or-buy for each deck, and cost per ticket |

Characters are written as `name-surname`, since WoW Forever has no realms. Blizzard's API doesn't expose bags, bank, gold or mail, so neither does this server.

### How prices work

Prices come from Blizzard's hourly auction house snapshots and are shown as copper plus a readable form like `1g 23s 45c`.

- **Each house is its own market.** Two Horde houses can have very different prices.
- **Market price** is the price you'd reach after buying the cheapest 5% of what's listed, so one or two oddly cheap listings don't skew it.
- **Cost to buy** finds the cheapest way to get N units. Commodities can be bought one at a time, but other auctions must be bought whole, so you may end up with a few extra (the result says so).
- **Profit** always takes off the auction house's 5% cut.
- **Missing prices stay missing.** If something isn't listed, profit is left empty with a reason rather than guessed.

The realm type shown for each house comes from a community mapping Blizzard hasn't confirmed, so treat it as a hint. Faire dates are calculated from the usual schedule and marked as estimates. The vendor list in [`internal/wow/data/vendor_goods.json`](internal/wow/data/vendor_goods.json) is hand-kept; fixes welcome.

Deals can be wrong or bait, so check in game before you buy.

### Why it keeps nothing

Every answer is worked out from Blizzard's data at the moment you ask. Nothing is written to disk and there's no history, so there's nothing to back up or leak. The catch: without history, "market price" describes what's listed now, not what has actually sold.

## Skills and prompts

Four ready-made workflows chain the tools together:

- `wow-crafting-advisor`: what to craft and where to sell it
- `wow-material-shopper`: which materials to stock up on
- `wow-deal-hunter`: underpriced listings and vendor flips
- `wow-faire-prep`: getting ready for the Darkmoon Faire

They come as MCP prompts, as Agent Skills you can copy into Claude Code (`cp -R skills/wow-* ~/.claude/skills/`), and through the MCP Skills extension for clients that support it.

## Rate limits

Blizzard allows 36,000 requests an hour per client. This server stays far below that: 5 a second and 3,000 an hour by default. Results are cached in memory (game data for a day, characters for 5 minutes, auction snapshots until Blizzard publishes a new one), and failed requests are retried at most twice. Big lookups stop after 90 seconds and return what they have.

## Security

- Runs over stdio only, with no network port.
- Your secret and access token stay in memory and are never logged or returned.
- It only ever connects to `oauth.battle.net` and `{us,eu}.api.blizzard.com`. Tools can't be pointed at another URL.
- Input is validated, lists are capped, and response sizes are limited.
- Dependencies are just the official MCP Go SDK and its JSON Schema library. CI runs `go vet`, the race detector and `govulncheck`.

More detail is in [DESIGN.md](DESIGN.md). To report a vulnerability, see [SECURITY.md](SECURITY.md).

### Prompt injection

Character names, guild names and item texts are written by players or come
from the game. The server treats them as **untrusted data**: it removes
control and invisible formatting characters and caps their length. They are
returned as data fields and, after the same cleaning, inside the short text
summaries; the server never turns them into instructions. Your assistant
should treat them as player-written text.

## Privacy

No telemetry and no files. The server only talks to Blizzard's API, and only when you use a tool (or when your client asks for house suggestions on a prompt).

## Development

```sh
go test -race ./...
go vet ./...
```

Tests use a fake Blizzard API with made-up data, so they need no credentials or network. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE)
