# JI-Filager for Prusa Connect Local

An extension that shows the filament stock on its own page, the loaded spool on each printer card, and in the print dialog whether that spool holds enough filament. On the page you assign a spool to the printer, add and remove spools, correct a spool's weight, and add and remove filament profiles.

## Two backends

**Filager** (`backend: filager`, or `auto` with a token). The stock lives in Filager (repo `filament-inventory`), read over `/api/connect/v1/*` with HTTP Basic, user `connect`. Set `filager_url` and `filager_token` for your Filager instance. An answer is kept for ten seconds. When Filager does not answer, the views say so and show no old weight. Filager keeps its own checks: no change of the spool while the printer is busy or offline, no removal of the loaded spool, a full place is refused, a profile in use cannot be removed. A removed spool goes to Filager's archive. FilaBridge books filament usage.

**Built in** (`backend: builtin`, or `auto` without a token). Everything lives in `stock.json` in the module's data directory, so the extension runs on any Prusa Connect Local without Filager, Spoolman or Docker. Places are free text. It does not know the printer's state and does not book usage: correct the weight after a print. A removed spool is deleted.

Every write needs `operate_resource` on this extension in Connect, not a permission on the printer.

## Settings

| key | default | meaning |
|---|---|---|
| `backend` | `auto` | `auto`, `filager` or `builtin` |
| `filager_url` | none | Required when using the Filager backend |
| `filager_token` | none | Filager token. With `auto` its presence chooses Filager |
| `printer` | empty | name of the Connect printer the stock follows. Empty means every printer. Set it once a second printer is added |

The module asks for its data directory; approve it on install and update (`-approve`, or the approval in the extensions screen).

In Filager mode the weight of a running print is subtracted only when it ends. The print dialog says so while the printer is busy.

## Build

Go 1.26.11, Node 22, pnpm 11. The Prusa Connect SDK is not published, so `.core` is a checkout of the server's tag:

```sh
git clone --depth 1 --branch v0.1.0-beta.3 https://github.com/prusa3d/prusa-connect .core
./build.sh
```

After a change to `openapi.json`, run in `.core`: `go run ./cmd/generate-client-sdk -module -document ../openapi.json -namespace com.github.aux.jrx-code.ji-filager-connect -name ji-filager-client -out ../client`, then `pnpm run generate:types` in `client`.

`svelte-check` reports type errors inside `.core/packages/svelte` (two copies of svelte). `src/` must have none.

## Install

Copy `release/ji-filager-<version>.tar.gz` to the server's `/tmp` volume and call `POST /api/v1/modules` with `module` `github.com/jrx-code/ji-filager-connect`, `version`, `from` (the path on the server), `approve: true` and, on the first install, `settings`. The archive must not hold a `./` entry.

The Marketplace release is built and submitted by GitHub Actions when a GitHub release is published. A pre-release goes to the beta channel.

## Marketplace artwork

[Download the cover](marketplace/cover.jpg) (1280 × 800 JPEG). Local release builds
copy it to `release/cover.jpg`. The release workflow also saves a
`marketplace-cover` Actions artifact and attaches the image to published GitHub
releases. The Prusa publisher does not submit listing images. Set the image
separately in the author console and verify the card after review. Keep it
outside the signed extension archive.
