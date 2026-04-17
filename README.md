# smtp2cf

A tiny SMTP-to-API bridge that lets legacy systems (WordPress, GitLab, Jenkins, …) relay mail through **Cloudflare Email Sending**, which only exposes a REST API and Workers binding.

- SMTP AUTH PLAIN / LOGIN (bcrypt, backed by SQLite)
- STARTTLS
- MIME parse → Cloudflare structured JSON (HTML / text / attachments)
- Per-user sliding-window rate limit
- MAIL FROM domain whitelist
- Dev backend: writes `.eml` files to a local maildrop (no CF account needed)
- Structured JSON logs (slog)
- Single static binary / distroless Docker image

## Why

Cloudflare's Email Sending API has no SMTP endpoint. Most self-hosted tools only speak SMTP. `smtp2cf` translates between the two.

## Quick start (dev mode)

```bash
make build

# generate a password hash
./bin/smtp2cf -hash 'secret'
# -> $2a$10$...

SMTP_USERS='alice:$2a$10$...' \
ALLOWED_FROM_DOMAINS=mail.example.com \
make run-dev

swaks --server localhost:2525 \
  --auth PLAIN --auth-user alice --auth-password secret \
  --from alice@mail.example.com \
  --to recipient@example.com \
  --subject "Test" --body "hello"

ls maildrop/ && cat maildrop/*.eml
```

## Cloudflare backend

Generate an API token with the `Email Sending:Edit` permission, then:

```bash
export BACKEND=cloudflare
export CF_ACCOUNT_ID=...
export CF_API_TOKEN=...
export ALLOWED_FROM_DOMAINS=mail.yourdomain.com
export SMTP_USERS='wordpress:$2a$10$...'
./bin/smtp2cf -config config.example.yaml
```

Point any SMTP client at `host:2525` (AUTH PLAIN/LOGIN, optional STARTTLS).

## Configuration

Order of precedence: defaults → `config.yaml` → environment variables.

| Env var | YAML path | Notes |
|---|---|---|
| `SMTP_ADDR` | `smtp.addr` | default `:2525` |
| `SMTP_DOMAIN` | `smtp.domain` | EHLO hostname |
| `SMTP_TLS_CERT` / `SMTP_TLS_KEY` | `smtp.tls_cert` / `tls_key` | enables STARTTLS |
| `BACKEND` | `backend.type` | `dev` or `cloudflare` |
| `CF_ACCOUNT_ID` | `cloudflare.account_id` | |
| `CF_API_TOKEN` | `cloudflare.api_token` | scope: Email Sending |
| `DEV_MAILDROP_DIR` | `dev.maildrop_dir` | default `./maildrop` |
| `DB_PATH` | `db.path` | SQLite file |
| `ALLOWED_FROM_DOMAINS` | `security.allowed_from_domains` | comma-separated |
| `RATE_LIMIT_PER_MIN` | `security.rate_limit_per_min` | per user (or MAIL FROM if unauthed) |
| `SMTP_USERS` | — | `user:$2a$10$hash,user2:$2a$10$…`; seeded into SQLite at startup |
| `LOG_LEVEL` / `LOG_FORMAT` | `log.level` / `log.format` | `json` or `text` |

See `config.example.yaml` for the full schema.

## SMTP → Cloudflare error mapping

| HTTP | CF code | SMTP response | Meaning |
|---|---|---|---|
| 400 | 10001, 10200 | 550 | bad format / invalid content |
| 400 | 10202 | 552 | message too large |
| 403 | 10203 | 550 | sending disabled |
| 429 | 10004 | 451 | rate limited — client retries |
| 5xx | 10002 | 451 | CF internal error — client retries |

## Docker

```bash
docker compose up -d
```

## Security notes

- `allow_insecure_auth` defaults to `true` so AUTH works on a plain socket (for localhost / private network use). Set it to `false` and configure TLS cert+key for public deployment.
- Passwords are stored as bcrypt hashes. The `-hash` CLI flag generates them; `SMTP_USERS` can supply pre-generated hashes for containers.
- STARTTLS is advertised only when a cert is configured.

## Development

```bash
make test
make vet
make build
```

## License

MIT — see `LICENSE`.
