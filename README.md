# Finance Buddy (`fin`)

A personal finance manager that lives in the terminal. CLI-first with a TUI
fallback: run a command with all its required flags and it writes directly; leave
some out and a [Charm Huh](https://github.com/charmbracelet/huh) form pops up,
pre-filled with whatever you passed. Built for speed, predictability, and staying
in the terminal.

> Money is integer cents everywhere — floats never touch it. Amounts parse and
> format at the boundary only (`R$ 1.234,56`), pt-BR by default.

## Features

- **Transactions** — income & expense (no transfers; it's a tracker, not a bank).
- **Payment methods** — cash / debit / pix / credit. Records *how* you paid.
- **Installments** — credit-card *parcelamento*, created right from the expense
  flow (`--parcels N`). Parcels always sum to the exact total.
- **Recurring** — salary, subscriptions, etc. Idempotent materialization on
  `fin sync`; day-31 rules clamp gracefully to short months.
- **Budgets & diagnostics** — per-category monthly budgets, cashflow, category
  breakdown, budget vs actual.
- **Invoices** — preview open credit-card invoices using each card's
  closing/due days (`fin invoice`).
- **Categories & tags** — categories drive budgeting; tags exist in the schema.

Local-first: pure-Go SQLite ([`modernc.org/sqlite`](https://modernc.org/sqlite)),
no CGo, no network on the hot path.

## Install

### Quick install (Linux, amd64)

```sh
curl -fsSL https://raw.githubusercontent.com/SamuelDenani/fin-buddy/main/install.sh | sh
```

Grabs the latest release's `fin-linux-amd64` and installs it as `fin` in
`/usr/local/bin` (uses `sudo` if needed). Overrides: `FIN_INSTALL_DIR` (target
dir), `FIN_VERSION` (pin a tag), `GITHUB_TOKEN` (avoid API rate limits).

### Download a release

Grab a binary from the [Releases](../../releases) page:

- **Linux** (Ubuntu/Debian, amd64): `fin-linux-amd64`
- **Windows** (amd64): `fin-windows-amd64.exe`

```sh
# Linux
chmod +x fin-linux-amd64
sudo mv fin-linux-amd64 /usr/local/bin/fin
fin --help
```

### From source

Requires Go 1.26+.

```sh
go install github.com/SamuelDenani/fin-buddy/cmd/fin@latest   # or, in a clone:
go install ./cmd/fin
```

The binary lands in `$(go env GOPATH)/bin` — make sure that's on your `PATH`.

## Quick start

```sh
fin method add -n "Nubank" -k credit --closing 14 --due 21
fin category add -n Food
fin add expense -a 32,50 -c Food -t "Takeout"        # writes directly
fin add expense                                       # missing fields -> TUI form
fin list -m 2026-06
fin diag                                              # cashflow + breakdown
fin invoice                                           # open credit-card invoices
```

### Installments & recurring (from the expense flow)

```sh
fin add expense -a 1200,00 -c Electronics -t Phone --card Nubank --parcels 12
fin add expense -a 9,99 -c Subscriptions -t Spotify --card Nubank -r -f monthly --dy 11
fin sync                                               # materialize what's due
```

## Commands

| Command | Aliases | What |
|---|---|---|
| `add expense\|income` | `a` / `exp`,`e` / `inc`,`i` | add a transaction (one-off, `--parcels`, or `--recurring`) |
| `list` | `ls`, `l` | list/filter transactions |
| `tx edit\|rm` | `t` | edit/delete a transaction |
| `method` | `m` | manage payment methods |
| `category` | `cat`, `c` | manage categories |
| `installment` | `inst` | manage installments (`ls/show/pay/edit/rm`) |
| `recurring` | `rec` | manage recurring rules (`ls/pause/resume/rm`) |
| `sync` | `s` | materialize due recurring transactions |
| `budget` | `bud`, `b` | per-category monthly budgets |
| `diag` | `report`, `d` | local diagnostics |
| `invoice` | `bill`, `inv` | open credit-card invoice preview |
| `config` | `cfg` | app config |
| `serve` | | serve the ledger to your other machines |

Most flags have single-letter shorthands (`-a` amount, `-c` category, `-t`
title, …). Where two collide, the primary keeps the letter and the other gets a
two-letter alias (`--cd` card, `--dy` day, `--ty` type).

## Config

```sh
fin config ls
fin config set inputCurrencyCents true   # bare integers are cents: 500 -> R$ 5,00
fin config set default_method Nubank     # default card so you don't type it
```

Database lives at `$XDG_DATA_HOME/fin/fin.db` (default `~/.local/share/fin/fin.db`),
WAL-mode SQLite.

The first run after an upgrade that changes the schema copies the database to
`fin.db.v<N>-<timestamp>.bak` before touching it.

## Scripts and agents

`--json` works on every command except `audit`. Amounts are integer cents, and a
missing flag is an error instead of a form.

```sh
fin list -m 2026-06 --json
fin add expense -a 32,50 -c Food -t Takeout --json
```

| Exit code | Meaning |
|---|---|
| `0` | done |
| `1` | unexpected failure |
| `2` | wrong command line, or a value in it is invalid |
| `3` | no such name or id |
| `4` | a rule of the ledger forbids it (deleting one parcel, a category in use) |
| `5` | the server did not answer |

## One ledger, several machines

`fin serve` puts the local database behind HTTP. Any other machine runs the same
commands against it, `audit` included:

```sh
FIN_SERVER=https://fin.example.com fin add expense -a 32,50 -c Food -t Takeout
```

- Anyone who can reach the server can read and change everything. Keep it on a
  private network, never on a public address.
- Without `FIN_SERVER` nothing changes: `fin` uses its own database.
- With it and no answer, `fin` fails and saves nothing locally, so there is
  never a second ledger to merge.
- The server records recurring entries as they come due, and keeps the last 14
  daily copies in `backups/` next to the database.

| Variable | Default | What |
|---|---|---|
| `FIN_ADDR` | `127.0.0.1:8788` | where it listens |
| `FIN_HOSTS` | none | names it answers to besides `localhost`, comma-separated |
| `FIN_TZ` | the machine's | time zone that decides which day it is |

## From a chat

With `FIN_MCP_TOKEN` set (32 characters or more), `fin serve` opens a second
port that speaks [MCP](https://modelcontextprotocol.io) at `/mcp` and answers
nothing else. It is the one door made for a public address.

Through it a chat can record an entry, delete what it recorded itself, read a
month's totals, and list categories and payment methods. It cannot list entries,
change them, or see what each category spent. To the chat, those tools do not
exist.

| Variable | Default | What |
|---|---|---|
| `FIN_MCP_TOKEN` | none | sent by the client as `Authorization: Bearer` |
| `FIN_MCP_ADDR` | `127.0.0.1:8789` | where it listens |

`compose.yaml` runs all of this in a container. Give it the token through the
environment, from a secret manager, never from a file in the repo.

## Stack

Go · [Cobra](https://github.com/spf13/cobra) · [Charm Huh / Bubble Tea / Lip Gloss / Bubbles](https://github.com/charmbracelet) · [`modernc.org/sqlite`](https://modernc.org/sqlite).
