# Environment variables

| Variable | Required | Default | Description |
|---|---|---|---|
| `TELEGRAM_BOT_API_TOKEN` | yes | – | Bot token from [@BotFather](https://t.me/BotFather) |
| `PUBLIC_URL` | yes² | – | Public HTTPS URL of the app, e.g. `https://secretsantabot-0sit.onrender.com`. Enables the Mini App and webhook mode |
| `TELEGRAM_BOT_API_USERNAME` | no | `SecretSaintNicholasBot` | Bot username (without `@`), used in invite links |
| `TELEGRAM_BOT_CREATOR_ID` | no | `428951355` | Telegram user id that gets error reports; `0` disables |
| `FIREBASE_CREDENTIALS` | yes¹ | – | Service-account key: raw JSON or base64-encoded JSON |
| `GOOGLE_APPLICATION_CREDENTIALS` | yes¹ | – | Path to the service-account key file (alternative to the above) |
| `FIREBASE_DATABASE_ID` | no | `default` | Firestore database id. `default` is a *named* database, not the implicit `(default)` |
| `FIREBASE_PROJECT_ID` | no | from key | Firebase project id |
| `PORT` | no | `8080` | HTTP port. Set automatically by Render / Heroku |

¹ Set one of `FIREBASE_CREDENTIALS` or `GOOGLE_APPLICATION_CREDENTIALS`.
² Without it the bot runs in long-polling mode with no Mini App (local development).

**Service-account key:** Firebase console → Project settings → Service accounts → *Generate new private key*.
Never commit it (`*firebase-adminsdk*.json` is git-ignored).

## How it runs

- **Mini App** (`/app`): all controls. Server-rendered Thymeleaf screens; every request carries Telegram's
  signed `initData`, verified with the bot token.
- **Chat**: a log of what happened (event created, new participant, draw result) with a button back into the app.
- **Updates**: with `PUBLIC_URL` set, Telegram posts to `PUBLIC_URL/telegram/webhook` (secret header derived from
  the token). This also wakes the app on hosts that sleep when idle. Without it: long polling.
- Only one instance can receive updates per bot token. Use a **separate test bot** for local development,
  otherwise running locally removes production's webhook.

## Render (production)

1. Render → service → *Environment*: `TELEGRAM_BOT_API_TOKEN`, `FIREBASE_CREDENTIALS` (base64 key),
   `PUBLIC_URL=https://secretsantabot-0sit.onrender.com`.
2. Deploy. On startup the bot sets the webhook, the menu button and its descriptions.
3. Once, in [@BotFather](https://t.me/BotFather): `/mybots` → bot → *Bot Settings* → *Configure Mini App* →
   *Enable Mini App* → URL `https://secretsantabot-0sit.onrender.com/app`.
   This makes invite links `t.me/SecretSaintNicholasBot?startapp=<code>` open the app directly.

## Local

```sh
export TELEGRAM_BOT_API_TOKEN=<token>
export GOOGLE_APPLICATION_CREDENTIALS=~/Downloads/<project>-firebase-adminsdk-<id>.json
./mvnw spring-boot:run
```

## Docker

```sh
docker build -t santabot .
docker run -p 8080:8080 \
  -e TELEGRAM_BOT_API_TOKEN=<token> \
  -e FIREBASE_CREDENTIALS="$(base64 -i key.json)" \
  santabot
```

## Heroku

```sh
heroku config:set TELEGRAM_BOT_API_TOKEN=<token> FIREBASE_CREDENTIALS="$(base64 -i key.json)"
```

## Integration tests

`*IT` tests need Firestore. They use throwaway `it_*` collections and delete them afterwards.

```sh
# against the emulator (no credentials)
firebase emulators:exec --only firestore --project demo-santa "./mvnw test -Dtest='*IT'"

# against the real project
FIRESTORE_IT=true FIREBASE_DATABASE_ID=default GOOGLE_APPLICATION_CREDENTIALS=key.json ./mvnw test -Dtest='*IT'
```

When `FIRESTORE_EMULATOR_HOST` is set the app skips credentials; set `FIREBASE_PROJECT_ID` too.

> Only one instance may poll Telegram per bot token. A second one gets `409 Conflict`.
