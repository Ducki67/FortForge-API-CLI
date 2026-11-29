# FortForge CLI

A small, dependency-free Go CLI and interactive console for the
[FortForge Builds API](https://docs.fortforge.co.uk/). Browse the Fortnite build
archive, inspect availability, fetch AES keys, follow the change feed and resolve
download links from your terminal.

## Features

- List, filter, search and page builds
- Build details, tags, stats, archive files
- Partner endpoints: full builds, AES keys, change feed, direct downloads
- Interactive console mode
- Tables for humans, `--json` (plus `--compact`) for scripts
- Shell completion (bash, zsh, fish, PowerShell)
- Standard library only; single binary
- Reuses HTTP connections; fetches `--all` pages in parallel

## Install

Requires Go 1.22+.

```sh
go build -o fortforge .
# or: go install .
```

On Windows the binary is `fortforge.exe`.

## Quick start

```sh
./fortforge builds --search v7.40 --platform pc
./fortforge build v7.40
./fortforge download v7.40 --open
./fortforge stats
./fortforge console
```

Running `fortforge` with no arguments opens the console.

## Commands

| Command | Description |
| --- | --- |
| `builds [query]` | List builds |
| `build <id\|version>` | Show one build (`--full` for partner data) |
| `full [query]` | List full partner build records |
| `search <query>` | Search builds |
| `download <id\|version>` | Print a download link (`--direct` for partner) |
| `tags [query]` | List tags and build counts |
| `stats [query]` | Show catalogue totals |
| `archive [query]` | List archive storage files |
| `meta` | Show API capabilities |
| `openapi` | Print the OpenAPI description |
| `shop [date]` | Show item shop JSON |
| `aes [id\|version]` | List AES records or show one build's keys |
| `changes` | Read the partner change feed |
| `completion <shell>` | Print a shell completion script |
| `console` | Start the interactive console |
| `version` | Print the version |

Run `fortforge help <command>` for flags.

## Filtering

`builds` and `search` share these flags. `tags` and `stats` accept filters but
not paging or sorting.

`-s/--search`, `--chapter`, `--season`, `-p/--platform`, `--type`
(`regular` or `uefn`), `--tag-any`, `--tag-all`, `--has-aes`,
`--has-mappings`, `--has-uefn`, `--release-from`, `--release-to`,
`--updated-since`, `--sort` (`newest`, `oldest`, `popular`, `alphabetical`),
`--page`, `--per-page`/`-n`, `--cursor`, `--limit`, `--all`,
`--concurrency N`.

```sh
./fortforge builds --chapter "Chapter 1" --season "Season 7" --has-aes
./fortforge builds --tag-all "Chapter 2" --tag-all "Season 1" --sort popular
./fortforge search "v7.40" --per-page 50 --json
./fortforge archive --query 7.40 --sort size --dir desc
```

`archive` takes `--query/-q`, `--limit`, `--cursor`, `--refresh`, `--sort`,
`--dir`, `--all`. `shop health` checks the shop service; without a date, `shop`
uses the current shop.

Versions can exist on several platforms; if ambiguous, pass the build ID.

## Partner endpoints

Partner commands need a key with the right scope (issued via FortForge Discord).

```sh
export FORTFORGE_API_KEY=ffk_live_...
./fortforge full --search v7.40
./fortforge build v7.40 --full
./fortforge aes v7.40
./fortforge changes --all
./fortforge download v7.40 --direct --open
```

Scopes: full builds/changes use `builds:read:all`, AES uses `builds:read:aes`,
direct downloads use `builds:download`, hidden builds need
`builds:read:inactive`. For a hidden build, pass its ID:
`build <id> --full --inactive`, `aes <id>` or `download <id> --direct`.

The key can also be passed with `--api-key` and is never written to disk.

## Output

Tables by default. Add `--json` for machine-readable output; `--compact` for
single-line JSON. `-v/--verbose` logs requests and timings to stderr. `--all
--json` returns `{"data": [...]}` (archive returns `{"files": [...]}`).

Download commands print only the URL to stdout (unless `--json`), so they pipe
cleanly:

```sh
./fortforge download v7.40 | xclip -selection clipboard
```

## Console

```sh
./fortforge console
```

```text
fortforge> builds --search v7.40
fortforge> json on
fortforge> compact on
fortforge> verbose on
fortforge> key ffk_live_...
fortforge> base https://fortforge.co.uk
fortforge> help
fortforge> exit
```

Console commands accept the same flags as the CLI. `json`, `compact`, `verbose`,
`key` and `base` set session defaults; flags on a command apply to that command
only.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `FORTFORGE_API_KEY` | unset | Partner API key |
| `FORTFORGE_BASE_URL` | `https://fortforge.co.uk` | API base URL |

Global flags: `-j/--json`, `--compact`, `-v/--verbose`, `--api-key`,
`--base-url`, `--timeout` (default `30s`), `--version`.

## Shell completion

```sh
fortforge completion bash > /etc/bash_completion.d/fortforge
fortforge completion zsh > ~/.zfunc/_fortforge
fortforge completion fish > ~/.config/fish/completions/fortforge.fish
fortforge completion powershell | Out-String | Invoke-Expression
```

## Notes

- Public endpoints are rate limited to 60 requests/minute/IP. Short `429` waits
  are retried; longer waits are reported.
- API errors show the stable error code and `request_id`.
- Not affiliated with Epic Games or FortForge.

## Development

```sh
go test ./...
go test -bench . -benchmem ./...
go vet ./...
go build -o fortforge .
```

Layout: `main.go` (entry), `internal/api` (HTTP client/types),
`internal/cli` (commands, formatting, console).

## License

MIT. See [LICENSE](LICENSE).