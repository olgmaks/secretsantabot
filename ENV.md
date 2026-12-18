# Environment variables

| Variable | Required | Default | Description |
|---|---|---|---|
| `TELEGRAM_BOT_API_TOKEN` | yes | – | Bot token from [@BotFather](https://t.me/BotFather) |
| `PUBLIC_URL` | yes² | – | Public HTTPS URL of the app, e.g. `https://secretsantabot-0sit.onrender.com`. Enables the Mini App and webhook mode |
| `TELEGRAM_BOT_API_USERNAME` | no | `SecretSaintNicholasBot` | Bot username (without `@`), used in invite links |
| `TELEGRAM_BOT_CREATOR_ID` | no | `428951355` | Telegram user id that gets error reports; `0` disables |
| `TELEGRAM_API_URL` | no | `https://api.telegram.org` | Bot API server, e.g. a self-hosted one |
| `FIREBASE_CREDENTIALS` | yes¹ | – | Service-account key: raw JSON or base64-encoded JSON |
| `GOOGLE_APPLICATION_CREDENTIALS` | yes¹ | – | Path to the service-account key file (alternative to the above) |
| `FIREBASE_DATABASE_ID` | no | `default` | Firestore database id. `default` is a *named* database, not the implicit `(default)` |
| `FIREBASE_PROJECT_ID` | no | from key | Firebase project id |
| `INIT_DATA_MAX_AGE` | no | `24h` | How long a Mini App session (Telegram's signed initData) is accepted |
| `PORT` | no | `8080` | HTTP port. Set automatically by Render |

¹ Set one of `FIREBASE_CREDENTIALS` or `GOOGLE_APPLICATION_CREDENTIALS`.
² Without it the bot runs in long-polling mode with no Mini App (local development).

**Service-account key:** Firebase console → Project settings → Service accounts → *Generate new private key*.
Never commit it (`*firebase-adminsdk*.json` is git-ignored).

## How it runs

A single static Go binary (`cmd/secretsantabot`) with the templates and assets embedded.

- **Mini App** (`/app`): all controls. Server-rendered `html/template` screens; every request carries Telegram's
  signed `initData`, verified with the bot token.
- **Chat**: a log of what happened (event created, new participant, draw result).
- **Updates**: with `PUBLIC_URL` set, Telegram posts to `PUBLIC_URL/telegram/webhook` (secret header derived from
  the token). This also wakes the app on hosts that sleep when idle. Without it: long polling.
  If Telegram is unreachable at startup the bot keeps retrying; the Mini App works meanwhile.
- Only one instance can receive updates per bot token. Use a **separate test bot** for local development,
  otherwise running locally removes production's webhook.

Layout:

```
cmd/secretsantabot/        main: configuration, Firestore, HTTP server, graceful shutdown
internal/
  app/                     wires everything together (used by main and the end-to-end tests)
  config/                  environment variables
  model/                   users, events, results, errors; Firestore field names (same as the Java version)
  santa/                   the rules: create, join, draw (AssignPairs), title validation, invite codes
  store/                   Firestore storage (transactions for joins and draws)
    storetest/             in-memory store + contract test every store must pass
  telegram/                chat texts, links, chat log, update handler, bot profile and webhook setup
    telegramtest/          fake Bot API server and signed Mini App initData for tests
  web/                     Mini App screens, templates and assets (embedded), initData auth, webhook
test/                      all tests (`go test ./...`), each folder testing one package through its exported API
  config/                  environment variables
  e2e/                     the whole bot driven over HTTP against the fake Bot API
  integration/             Firestore store against a real database (build tag `integration`)
  santa/                   the rules and the service, on the in-memory store
  store/                   the store contract, on the in-memory store
  telegram/                chat texts and links
  web/                     Mini App login (initData) check
```

Production code lives in `internal/`, tests in `test/`. The tests use only what each package exports, so they
check behaviour rather than internals. Test helpers that tests share are in `internal/store/storetest` and
`internal/telegram/telegramtest`.

Telegram client: [go-telegram/bot](https://github.com/go-telegram/bot). Firestore: `cloud.google.com/go/firestore`.

## Render (production, native Go runtime, no Docker)

1. Render → *New* → *Web Service* → this repository, branch with the Go code.
   - **Language:** Go
   - **Build Command:** `go build -trimpath -ldflags="-s -w" -o bin/secretsantabot ./cmd/secretsantabot`
   - **Start Command:** `./bin/secretsantabot`
   - **Health Check Path:** `/health`
2. *Environment*:

   | Key | Value |
   |---|---|
   | `TELEGRAM_BOT_API_TOKEN` | token from @BotFather |
   | `FIREBASE_CREDENTIALS` | the service-account key, base64: `base64 -i key.json \| pbcopy` |
   | `PUBLIC_URL` | the service URL Render shows, e.g. `https://secretsantabot-0sit.onrender.com` (no trailing path) |

   Optional: `TELEGRAM_BOT_CREATOR_ID` (error reports, default `428951355`), `TELEGRAM_BOT_API_USERNAME`
   (default `SecretSaintNicholasBot`), `FIREBASE_DATABASE_ID` (default `default`). Don't set `PORT`: Render does.
3. Deploy. On startup the bot sets the webhook, the menu button and its descriptions (see the log line
   `webhook mode: Telegram will deliver updates`).
4. Once, in [@BotFather](https://t.me/BotFather): `/mybots` → bot → *Bot Settings* → *Configure Mini App* →
   *Enable Mini App* → URL `<PUBLIC_URL>/app`. If the URL changed (new service), update it there too.
   This makes invite links `t.me/SecretSaintNicholasBot?startapp=<code>` open the app directly.

## Local

```sh
export TELEGRAM_BOT_API_TOKEN=<token>
export GOOGLE_APPLICATION_CREDENTIALS=~/Downloads/<project>-firebase-adminsdk-<id>.json
go run ./cmd/secretsantabot
```

## Docker

```sh
docker build -t santabot .
docker run -p 8080:8080 \
  -e TELEGRAM_BOT_API_TOKEN=<token> \
  -e FIREBASE_CREDENTIALS="$(base64 -i key.json)" \
  santabot
```

## Tests

```sh
go test -race ./...
```

Runs the unit tests and the end-to-end tests: the Mini App, the webhook and long polling are driven through the
real Telegram client against a fake Bot API server and an in-memory store. No credentials needed.

Integration tests against a real Firestore database are opt-in. They use throwaway `it_*` collections and delete
them afterwards:

```sh
GOOGLE_APPLICATION_CREDENTIALS=key.json FIREBASE_DATABASE_ID=default go test -tags integration ./test/integration
```

> Only one instance may poll Telegram per bot token. A second one gets `409 Conflict`.
