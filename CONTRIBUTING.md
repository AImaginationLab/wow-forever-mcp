# Contributing

Thanks for helping. A few rules keep this server small and safe:

- **Tests first.** Every change comes with tests. Use synthetic fixtures only
  (see `internal/blizzardtest`): never real characters, guilds or account data.
- **No live API calls in tests.** Tests run against the in-process fake.
- **Dependencies.** The MCP Go SDK, `jsonschema-go` and the standard library
  only, plus the npm packages in `ui/package.json` for the panels. Propose any
  new dependency in an issue first, with a reason.
- **Stateless.** No files, databases or history. In-memory caches only.
- **Checks.** Before opening a pull request, run:

  ```sh
  gofmt -l .            # must print nothing
  go vet ./...
  go test -race ./...
  go run golang.org/x/vuln/cmd/govulncheck@latest ./...
  ```

- **Small files, small packages.** Keep files under about 300 lines.

The vendor goods list in `internal/wow/data/vendor_goods.json` (ids, names and
vendor types of everyday goods NPC vendors sell) is community maintained:
corrections with a source are welcome. Skills live in `skills/<name>/SKILL.md`;
the server embeds them, so a change there changes what MCP clients receive.

The panels' source is in `ui/` and builds into `internal/ui/panels`, which is
committed and embedded the same way. From the repo root:

```sh
nvm use                    # Node from .nvmrc
cd ui
npm ci --ignore-scripts
npm run typecheck
npm test
npm run build
npm run harness            # a local preview host
```

A Dependabot npm update usually changes the built panels, so the panels CI
check passes after `npm run build` and a commit of `internal/ui/panels`.

Report security issues privately; see [SECURITY.md](SECURITY.md).
