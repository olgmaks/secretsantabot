// Package e2e drives the whole bot from the outside, the way Telegram and its users do:
// signed Mini App requests over HTTP, webhook and polled updates, and a fake Bot API
// server that records every message. It uses the in-memory store, so it needs no credentials.
package e2e
