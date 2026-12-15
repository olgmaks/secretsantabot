# Environment variables

| Variable | Required | Default | Description |
|---|---|---|---|
| `TELEGRAM_BOT_API_TOKEN` | yes | – | Bot token from [@BotFather](https://t.me/BotFather) |
| `TELEGRAM_BOT_API_USERNAME` | no | `SecretSaintNicholasBot` | Bot username (without `@`), used in invite links |
| `TELEGRAM_BOT_CREATOR_ID` | no | `428951355` | Telegram user id that gets error reports; `0` disables |
| `FIREBASE_CREDENTIALS` | yes¹ | – | Service-account key: raw JSON or base64-encoded JSON |
| `GOOGLE_APPLICATION_CREDENTIALS` | yes¹ | – | Path to the service-account key file (alternative to the above) |
| `FIREBASE_DATABASE_ID` | no | `default` | Firestore database id. `default` is a *named* database, not the implicit `(default)` |
| `FIREBASE_PROJECT_ID` | no | from key | Firebase project id |
| `PORT` | no | `8080` | HTTP port for `/health`. Heroku only (passed via `Procfile`); elsewhere use `SERVER_PORT` |

¹ Set one of `FIREBASE_CREDENTIALS` or `GOOGLE_APPLICATION_CREDENTIALS`.

**Service-account key:** Firebase console → Project settings → Service accounts → *Generate new private key*.
Never commit it (`*firebase-adminsdk*.json` is git-ignored).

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
