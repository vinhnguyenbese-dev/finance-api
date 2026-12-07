# finance-api

[![CI](https://github.com/vinhnguyenbese-dev/finance-api/actions/workflows/ci.yml/badge.svg)](https://github.com/vinhnguyenbese-dev/finance-api/actions/workflows/ci.yml)

A personal expense API in Go. It imports bank statements (CSV / Excel),
categorizes every transaction automatically, learns from the user's
corrections, and reports income and spending per month and per category.

**Stack:** Go 1.27 · Gin · MySQL 8.4 · `database/sql` + sqlc · golang-migrate ·
Docker Compose · GitHub Actions

## Run it in 3 commands

Needs Docker.

```bash
cp .env.example .env    # then fill in JWT_SECRET (.env.example shows how to make one)
docker compose up -d --build
go run ./cmd/create-user -username <name>    # asks for a password twice, without echo
```

Then open <http://localhost:8080> and sign in. The web pages, one per sidebar link:
**Tổng quan** (the month's totals, six months of income and spending, and
both by category), **Giao dịch** (the month's transactions, filtered by category,
each with a category and a note, saved one row at a time or every changed row
at once with **Lưu tất cả**) and **Nhập dữ liệu** (statement upload, a form
for manual entries and the list of tags). The API docs are at
<http://localhost:8080/swagger/index.html>, where **Try it out** calls each
endpoint (Swagger UI).

`docker compose up` starts MySQL, applies the migrations in a one-shot
container, then starts the API. Load the categories and some sample data:

```bash
docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u "$MYSQL_USER" --default-character-set=utf8mb4 "$MYSQL_DATABASE"' < db/seed/seed.sql
```

To develop on the host instead: `docker compose up -d mysql`, run the
migrations (`migrate -path migrations -database "mysql://<DB_DSN>&multiStatements=true" up`),
then `go run ./cmd/api`.

## API examples

Every route except `/health`, `/swagger`, `/auth/*` and `/gmail/push` needs
an access token. In Swagger UI, paste it into **Authorize**.

```bash
# Sign in: a 15-minute access token and a 30-day refresh token.
TOKEN=$(curl -s -X POST localhost:8080/auth/login -H "Content-Type: application/json" \
  -d '{"username":"<name>","password":"<password>"}' | jq -r .access_token)
AUTH="Authorization: Bearer $TOKEN"
# When it expires: POST /auth/refresh {"refresh_token": "..."} gives a new pair.

# Categories
curl -H "$AUTH" localhost:8080/categories

# Add a transaction (amount in VND: negative = expense). No category given:
# it is guessed, here "move" because of the keyword GRAB.
curl -H "$AUTH" -X POST localhost:8080/transactions -H "Content-Type: application/json" \
  -d '{"occurred_at":"2026-11-20","amount":-38000,"description":"GRAB*TRIP","counterparty":"GRAB"}'

# List a month
curl -H "$AUTH" "localhost:8080/transactions?month=2026-11"

# Correct a category. The API also learns "this counterparty -> this category".
curl -H "$AUTH" -X PATCH localhost:8080/transactions/1/category -H "Content-Type: application/json" \
  -d '{"category":"food"}'

# Split one transfer: 1,000,000 of it was a debt repayment, the rest keeps its
# category. Amounts are positive; each part may carry an optional note; []
# removes the split.
curl -H "$AUTH" -X PUT localhost:8080/transactions/1/splits -H "Content-Type: application/json" \
  -d '{"splits":[{"category":"debt","amount":1000000,"note":"tra no thang 11"}]}'

# Import a statement (.csv or .xlsx). Bad lines are reported, good ones imported,
# re-importing the same file skips rows already there.
curl -H "$AUTH" -F "file=@db/seed/sample-statement.csv" localhost:8080/imports
# {"imported":8,"skipped":0,"errors":[{"line":10,"error":"amount \"-1,5\" has a fraction of a đồng"}, ...]}

# Reports
curl -H "$AUTH" "localhost:8080/stats/monthly?from=2026-01&to=2026-11"
curl -H "$AUTH" "localhost:8080/stats/categories?month=2026-11"
curl -H "$AUTH" "localhost:8080/stats/income-split?month=2026-11"
```

| Method | Path | |
|---|---|---|
| GET | `/health` | 200 when the database answers, 503 otherwise |
| POST | `/auth/login` | username and password → access token (JWT, 15 min) and refresh token; no token needed |
| POST | `/auth/refresh` | refresh token → new pair; the old refresh token stops working |
| POST | `/auth/logout` | revoke a refresh token |
| GET | `/categories` | all categories |
| POST | `/transactions` | add one (validated, auto-categorized) |
| GET | `/transactions?month=YYYY-MM` | transactions of a month |
| PATCH | `/transactions/:id/category` | correct the category and learn a rule; `note` says what the money was for |
| PUT | `/transactions/:id/splits` | split a transaction into parts in other categories; the rest keeps its own category |
| POST | `/imports` | upload a statement, multipart field `file` |
| GET | `/stats/monthly?from=YYYY-MM&to=YYYY-MM` | income / expense / net per month |
| GET | `/stats/categories?month=YYYY-MM` | expense per category with share |
| GET | `/stats/income-split?month=YYYY-MM` | spending as shares of income by 50/30/20 group: needs, wants, saving (investment and debt repayments), and what is left |

Errors are JSON `{"error": "..."}`: 400 for bad input, 401 missing or bad token, 404 unknown id,
409 duplicate, 500 with a generic message (details only in the server log).

## Gmail import (transfer receipts)

Every transfer made in VCB Digibank sends a receipt email. With the Gmail
sync on, the API reads those emails and stores each transfer as an expense,
so outgoing money shows up without downloading a statement. Income still
comes from the statement export.

1. In Google Cloud: create a project, enable the Gmail API, set up the OAuth
   consent screen (External, in Testing, with your Gmail as a test user), and
   create an OAuth client of type **Desktop app**. Save its JSON as
   `secrets/credentials.json` (`secrets/` is git-ignored).
2. In `.env`: `GMAIL_TOKEN_FILE=secrets/token.json` and `GMAIL_SENDER=` the
   sender address of the receipt emails.
3. `go run ./cmd/gmail-auth`, open the printed URL, and allow read-only access.
   The token lands in `secrets/token.json`. While the OAuth app is in Testing,
   Google expires it after 7 days: run the command again then.
4. `docker compose up -d --build`. The sync runs at start and every
   `GMAIL_SYNC_INTERVAL` (10 minutes by default).

The sync keeps Gmail's `historyId` in table `gmail_sync` and asks only for
mail added since then, so nothing is downloaded twice. A transfer that is
already stored, from an earlier sync or from a statement, is skipped by its
order number (`bank_ref`, unique across sources).

### Push (optional, needs a public HTTPS URL)

With push, Gmail tells the API about new mail through Pub/Sub within seconds,
and the scheduled sync becomes a safety net (`GMAIL_SYNC_INTERVAL=1h`).

```bash
gcloud services enable gmail.googleapis.com pubsub.googleapis.com
gcloud pubsub topics create gmail-receipts
# Gmail publishes as this Google-owned account; without it users.watch fails with 403.
gcloud pubsub topics add-iam-policy-binding gmail-receipts   --member=serviceAccount:gmail-api-push@system.gserviceaccount.com --role=roles/pubsub.publisher
# The account Pub/Sub signs its push requests with.
gcloud iam service-accounts create gmail-push
gcloud pubsub subscriptions create gmail-receipts-push --topic=gmail-receipts   --push-endpoint=https://<your-host>/gmail/push   --push-auth-service-account=gmail-push@<project>.iam.gserviceaccount.com   --push-auth-token-audience=<audience>
```

Then set `GMAIL_PUBSUB_TOPIC=projects/<project>/topics/gmail-receipts`,
`GMAIL_PUSH_AUDIENCE=<audience>`, and
`GMAIL_PUSH_SERVICE_ACCOUNT=gmail-push@<project>.iam.gserviceaccount.com`.
The API renews the watch every day (a watch lasts 7 days) and accepts a push
only with a Google-signed token for that audience, issued to that service
account. Projects created before April 2021 may also need
`roles/iam.serviceAccountTokenCreator` for the Pub/Sub service agent on that
account.

## Architecture

```mermaid
flowchart LR
    client[HTTP client] --> handler
    subgraph api[cmd/api: wiring + graceful shutdown]
      handler[internal/handler<br/>Gin: parse request, map errors] --> service
      service[internal/service<br/>business rules, no HTTP] --> repo[internal/repository<br/>generated by sqlc]
      service --> importer[internal/importer<br/>CSV / XLSX rows]
      service --> cat[internal/categorizer<br/>tags → rules → keywords]
      job[internal/job<br/>ticker + context] --> service
      service --> gmail[internal/gmail<br/>Gmail API, read-only]
    end
    repo --> mysql[(MySQL)]
```

- Dependencies point one way: handler → service → repository.
- Each consumer declares the small interface it needs (`service.TransactionRepo`,
  `handler.TransactionService`, ...). The generated `*repository.Queries`
  satisfies them directly, and tests pass in-memory fakes.
- `internal/service` never imports Gin, so a desktop app can call the same
  services later.

## Design decisions

- **Money is `BIGINT` VND, never float.** Amounts are parsed from text such as
  `1.250.000`, `-1,250,000` or `(45,000)` straight into `int64`. Percentages in
  reports are rounded on integers and only become a float for display.
- **sqlc instead of an ORM.** Queries are plain SQL in `db/query/`; sqlc turns
  them into typed Go methods at build time, so a wrong column fails at
  `sqlc generate`, not in production, and there is no runtime reflection.
  The reports are `GROUP BY` / `SUM` queries, which are clearer in SQL anyway.
- **Schema is owned by migrations** (`migrations/`, golang-migrate, every
  `up` has a `down`). Seed data is separate (`db/seed/`) and fake.
- **Sign-in: short JWT, revocable refresh token.** The access token is an
  HS256 JWT checked without the database, so it lasts only 15 minutes. The
  refresh token is 256 random bits stored as a SHA-256 hash; each refresh
  retires it and issues a new pair, and a retired token coming back (copied
  or stolen) signs out every session. Passwords are bcrypt (cost 12); an
  unknown username takes as long as a wrong password. The API takes the
  token from `Authorization: Bearer`; the web pages keep both tokens in
  HttpOnly, SameSite=Lax cookies and refresh them on the fly. One account,
  shared data: `users` exists so more accounts can come later.
- **Categorizer as a chain.** A `Chain` of `Categorizer`s stops at the first
  answer: tags the user writes in the transfer note, rules learned from the
  user's corrections, then an ordered keyword list. Anything else stays
  uncategorized for the user to pick. Rules come *before* keywords: once the user moves "GRAB FOOD" to food, the
  generic `GRAB → move` keyword must not win again.
- **Tags in the transfer note.** A short tag written in the note when sending
  money (`fd com trua`) picks the category on import: `fd` food, `fdo` eating out, `mv` move,
  `bl` bill, `spp` shop, `hl` health, `et` entertainment, `tf` transfer, `oth`
  other, `dpt` debt, `invt` invest, and `nb` internal transfer. Tags run
  before learned rules because they are chosen per transaction: the same
  person can get `fd` one day and `mv` the next.
- **Moving money between your own accounts is neither income nor expense.**
  Otherwise a transfer from the bank to an e-wallet and back would count once
  as spending and once as income. Such rows go in the `internal` category
  (tag `nb`, a learned rule, or by hand), and the report queries leave it out.
  No keyword sets it, because a wrong guess would hide real spending. The SQL keeps uncategorized rows with
  `c.id IS NULL OR c.code <> 'internal'`: for a NULL code the comparison is
  unknown, not true, and `WHERE` would drop the row.
- **Learning is atomic.** Correcting a category updates the transaction and
  upserts the rule in one DB transaction.
- **One transfer, several purposes.** 3,000,000 sent to mum can be 2,000,000
  monthly support (a need) and 1,000,000 debt repayment (the 20%). The parts
  live in `transaction_splits`; the transaction keeps its amount, bank
  reference and category, which holds what is left. Reports read the view
  `transaction_lines` (one line for the rest, one per part), so each part
  counts in its own category and re-importing the statement still finds the
  original row. Splitting learns no rule: the same person can be paid for
  several things at once.
- **Imports never fail on one bad line.** The importer finds the header row
  (statements start with account lines), handles signed amounts or
  debit/credit columns, strips Excel's UTF-8 BOM, and reports errors per line.
  CSV and XLSX share the same row parser. The bank's document number makes
  re-imports idempotent (`UNIQUE (source, external_ref)`). When a file has no
  counterparty column (Vietcombank's export), the other side of a transfer is
  read from the bank's own words, `CT tu <account> <sender> toi <account>
  <receiver> tai <bank>`, so learned rules, which are keyed by counterparty,
  work for those statements too.
- **Gmail sync resumes, never rescans.** The saved `historyId` moves only when
  every new mail was handled: a network or database error leaves it, so the
  next run reads the same mails again and duplicates are skipped by order
  number. A deleted mail or one from another sender never holds it up. Push
  notifications only wake one goroutine through a channel of capacity 1, so a
  burst of them becomes one sync, and a mutex keeps the scheduled sync and
  push from running together.
- **Background job without leaks.** `monthly_summaries` is rebuilt by a
  goroutine driven by `time.Ticker` and stopped through the same signal
  `context` as the server; recomputing a month is delete + insert in one
  transaction, so running it twice never doubles the totals.
- **Graceful shutdown.** On SIGTERM the server drains in-flight requests, the
  job stops, then the database closes. Logs are structured JSON (`log/slog`).
- **Small image.** Multi-stage Dockerfile, static binary (`CGO_ENABLED=0`) on
  distroless, about 54 MB (Swagger UI and its libraries add about 14 MB).
- **Web pages without a frontend stack.** `/ui` is rendered by Go's
  `html/template` from the same services as the JSON API, with the templates
  embedded in the binary (`go:embed`). `html/template` escapes text taken from
  bank statements, forms use post/redirect/get, and cross-site form posts are
  rejected with `http.CrossOriginProtection` (the app has no login).
- **API docs from annotations.** Every Gin handler is `func(*gin.Context)`, so
  there are no request/response types to reflect on. `swag` reads `@Param` /
  `@Success` comments on the handlers and generates the OpenAPI spec into
  `docs/`, which is committed like the sqlc output.

## Project layout

```
cmd/api/              main: config → DB → repository → service → handler → router, shutdown
internal/config       settings from environment variables
internal/handler      Gin handlers (JSON API and the /ui pages) and error → status mapping
internal/service      transactions, imports, stats, summaries
internal/repository   sqlc output (+ hand-written tx.go, errors.go)
internal/categorizer  Categorizer interface, tag / rule / keyword, Chain
internal/importer     CSV / XLSX parsing, amount and date parsing
internal/job          periodic jobs: monthly summary, Gmail sync, watch renewal, push worker
internal/gmail        Gmail API client (read-only), push token check
cmd/gmail-auth/       one-time Gmail sign-in, saves the OAuth token
docs/                 OpenAPI spec generated by swag (do not edit by hand)
db/query/             SQL for sqlc        migrations/   schema        db/seed/   fake data
```

## Development

```bash
go test ./...                 # unit tests, no database needed
gofmt -l . ; go vet ./...     # format and lint (also run by CI, with -race)
sqlc generate                 # after changing db/query or migrations
swag init -g cmd/api/main.go -o docs   # after changing a handler annotation
```

Install the `swag` CLI at the same version as `github.com/swaggo/swag` in
`go.mod` (`go install github.com/swaggo/swag/cmd/swag@v1.16.6`); a newer CLI
generates code the older library cannot compile.

Configuration lives in `.env` (see `.env.example`); `.env` is never committed.

## Roadmap (phase 2, deliberately out of scope)

- Rule-based spending suggestions
- Receipt / MoMo screenshot OCR
- Desktop and mobile app with Wails, reusing `internal/service`
- Integration tests with testcontainers
