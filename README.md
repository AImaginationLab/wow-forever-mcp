# wow-forever-mcp

wow-forever-mcp is an MCP server for World of Warcraft Forever. It lets an AI assistant read item and recipe details, auction house prices, and public character profiles from Blizzard's official WoW Forever API.

It runs on your own computer, uses your own free Blizzard API client, and only reads data. It can't change anything in the game or on your account.

**Disclaimer:** This is an unofficial fan project. It isn't affiliated with or endorsed by Blizzard Entertainment. World of Warcraft and Battle.net are trademarks or registered trademarks of Blizzard Entertainment, Inc. Prices and other data come from Blizzard's API and can be out of date or wrong, so check in game before you buy or sell.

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

Your character:

- "What is name-surname wearing, and which slot is weakest?"
- "Which recipes does name-surname know, and how close are they to max skill?"

Items and recipes:

- "What does Lodestone Necklace of Intellect do?"
- "What does a vendor charge for Red Dye?"
- "What do I need to make Earthen Silk Slippers?"

Crafting and the auction house:

- "What can name-surname craft for a profit right now?"
- "Which materials for my recipes are cheap today?"
- "What's Red Dye going for on house 116, and what would 200 cost?"
- "Any vendor items I can flip?"

Events:

- "When is the next Darkmoon Faire, and should I build or buy a deck?"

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

Not sure which auction house is yours? Ask Claude to find it for your character, or set `WOW_DEFAULT_HOUSE`. The server doesn't remember the choice between chats; the variable does.

## Tools

| Tool | What it does |
| --- | --- |
| `wow_list_auction_houses` | Lists the auction houses (id, name, faction) |
| `wow_find_auction_house` | Finds a character's auction house from their faction and ruleset |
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
| `wow_holidays` | Holidays and Darkmoon Faires that are on now or coming up |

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

## Panels

Apps that support MCP Apps, like Claude Desktop and VS Code, also show some answers as panels:

- Deals, vendor flips, crafts and materials in a sortable table. Click a row to see its price ladder.
- An item's price ladder and the cost to buy a given amount.
- A character card with gear, professions and auction house tabs.
- Holidays on now or coming up, and the Darkmoon Faire's decks and prize tickets.

Other apps get the same answers as text. The panels are built into the server and load nothing from the internet themselves; fonts and styles a host supplies are the host's.

## Running the skills

Five ready-made workflows chain the tools together:

| Skill | Takes | What you get |
| --- | --- | --- |
| `wow-choose-house` | character | which auction house is yours, used for the rest of the chat |
| `wow-crafting-advisor` | character, house | the most profitable things to craft, what the materials cost, and where to list them |
| `wow-material-shopper` | character, house | the materials your recipes use that are cheap right now |
| `wow-deal-hunter` | house | underpriced listings and vendor flips worth doing |
| `wow-faire-prep` | house | which Darkmoon decks to build or buy, and the cheapest tickets |

The house is optional if you've set `WOW_DEFAULT_HOUSE`.

**In Claude Code, as MCP prompts.** These work as soon as the server is added. Type `/` to see them:

```
/mcp__wow-forever__wow-choose-house name-surname
/mcp__wow-forever__wow-crafting-advisor name-surname 116
/mcp__wow-forever__wow-material-shopper name-surname 116
/mcp__wow-forever__wow-deal-hunter 116
/mcp__wow-forever__wow-faire-prep 116
```

**In Claude Code, as skills.** Copy them in once:

```sh
cp -R skills/wow-* ~/.claude/skills/
```

Then run one by name, or just ask and Claude picks the right one:

```
/wow-crafting-advisor for name-surname on house 116
> what should name-surname craft tonight?
> anything cheap I should flip on house 116?
```

**In other MCP clients,** the workflows show up wherever the client lists a server's prompts. Clients that support the MCP Skills extension can also load the skills straight from the server.

## Rate limits

Blizzard allows 36,000 requests an hour per client. This server stays far below that: 5 a second and 3,000 an hour by default. Results are cached in memory (game data for a day, characters for 5 minutes, auction snapshots until Blizzard publishes a new one), and failed requests are retried at most twice. Big lookups stop after 90 seconds and return what they have.

## Security

- Runs over stdio only, with no network port.
- Your secret and access token stay in memory and are never logged or returned.
- It only ever connects to `oauth.battle.net` and `{us,eu}.api.blizzard.com`. Tools can't be pointed at another URL.
- Input is validated, lists are capped, and response sizes are limited.
- Go dependencies are just the official MCP Go SDK and its JSON Schema library. The panels are built from the official MCP Apps library, pinned to exact versions. CI runs `go vet`, the race detector, `govulncheck` and `npm audit`, and checks that the built panels match their source.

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

The panels come prebuilt in `internal/ui/panels`, so building the server needs no Node. To change them:

```sh
cd ui && nvm use && npm ci --ignore-scripts && npm test && npm run build
```

## License

[MIT](LICENSE)
