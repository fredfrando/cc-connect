# SHADOW_INSTALL — run the omp-native fork without touching the npm package

The systemd unit `cc-connect.service` normally starts the npm-installed binary
(`~/.nvm/versions/node/v24.18.0/lib/node_modules/cc-connect/bin/cc-connect`).
A shadow install overrides `ExecStart` via a systemd **drop-in**
(`~/.config/systemd/user/cc-connect.service.d/override.conf`) so the daemon runs
the fork build from `~/.cc-connect/bin/cc-connect` instead. The npm package and
your config/sessions (`~/.cc-connect/`) stay untouched, and `npm i -g
cc-connect` or `/upgrade` can never silently overwrite the fork binary.

## Prerequisites

- Fork checkout on branch `omp-native` (this folder lives at its root).
- Go: system go 1.22.5 is fine — go.mod requires 1.25.0 and the toolchain
  auto-downloads from proxy.golang.org on first build.
- The daemon's config lives at `~/.cc-connect/config.toml`; log at
  `~/.cc-connect/logs/cc-connect.log`.

## Usage

Run from anywhere; each script locates the repo and uses `$HOME`:

| Step | Script | What it does |
|---|---|---|
| 1 | `install-scripts/01-build.sh` | Builds the fork (`-tags no_web`, version `v1.5.0-beta.2-omp-native-<sha>`) to `~/.cc-connect/bin/cc-connect`. Safe to re-run after every commit. |
| 2 | `install-scripts/02-install.sh` | Writes the drop-in override, `daemon-reload`, `restart` cc-connect. Idempotent. |
| 3 | `install-scripts/03-verify.sh` | Diagnosis — see below. Exits non-zero on any failed check. |
| 4 | `install-scripts/04-revert.sh` | Removes the override, `daemon-reload`, `restart` — back to the npm binary. |

Iteration loop after each fork commit:

```bash
install-scripts/01-build.sh && install-scripts/02-install.sh && install-scripts/03-verify.sh
```

## Diagnosis (`03-verify.sh`)

Checks, in order:

1. **Unit active** — `systemctl --user is-active cc-connect`.
2. **Running binary** — reads `MainPID` and compares `/proc/<pid>/cmdline`
   against the shadow path. This is the key check: it proves the daemon is
   actually running the fork, not the npm binary.
3. **Embedded version** — `go version -m` on the binary; expect
   `main.version=v1.5.0-beta.2-omp-native`.
4. **Startup log** — `cc-connect is running`, `telegram: connected`, and the
   `registered bot commands` count line.
5. **Management API** — GET `/api/v1/projects/<name>/sessions` with the token
   from `~/.cc-connect/.mgmt-token` (project name read from config; skipped
   with an `info` line if token/name is unavailable).

Healthy output ends with `result: N passed, 0 failed` and exit code 0.
`FAIL` on step 2 usually means the drop-in was removed or the unit was
recreated — re-run `02-install.sh`, or use `04-revert.sh` if that was intended.

## Caveats

- `-tags no_web` disables the embedded web admin UI (`web/dist` is gitignored;
  pnpm is not installed here). To enable it: `cd web && pnpm install && pnpm
  build`, then build without the tag.
- Do not use `make build-noweb` — its Makefile `VERSION` is stale (v1.3.3) and
  would mislabel the binary.
- The fork binary is replaced on every `01-build.sh`; the running daemon only
  picks it up after `02-install.sh` (restart).
- Revert point is always the drop-in file: remove it and the npm binary runs.
