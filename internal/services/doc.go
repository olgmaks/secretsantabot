// Package services holds the application's services:
//
//   - FirestoreService persists users and events (it implements Repository)
//   - SecretSantaService applies the Secret Santa rules: events, joining and the draw
//   - TelegramService talks to the Telegram Bot API: sends messages, sets up the bot, polls
//   - TextMessageService writes the chat messages and display names
//   - LinkService builds the links the bot and the Mini App hand out
//   - NotificationService tells users in their chat what happened in the Mini App
package services
