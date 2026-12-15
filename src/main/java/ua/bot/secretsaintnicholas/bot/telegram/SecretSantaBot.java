package ua.bot.secretsaintnicholas.bot.telegram;

import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;
import org.telegram.telegrambots.longpolling.util.LongPollingSingleThreadUpdateConsumer;
import org.telegram.telegrambots.meta.api.objects.Update;
import org.telegram.telegrambots.meta.api.objects.message.Message;
import ua.bot.secretsaintnicholas.service.UserService;

/**
 * Handles chat messages. All controls live in the Mini App, so the chat only answers
 * with a welcome message and a button that opens it. Receives updates from long polling
 * (local) or from {@link ua.bot.secretsaintnicholas.web.WebhookController} (deployed).
 */
@Slf4j
@Component
public class SecretSantaBot implements LongPollingSingleThreadUpdateConsumer {

    private final BotSender sender;
    private final UserService userService;
    private final AppLinks links;
    private final long creatorId;

    public SecretSantaBot(BotSender sender, UserService userService, AppLinks links,
                          @Value("${telegram.bot.creator-id:0}") long creatorId) {
        this.sender = sender;
        this.userService = userService;
        this.links = links;
        this.creatorId = creatorId;
    }

    @Override
    public void consume(Update update) {
        try {
            if (update.hasMessage() && update.getMessage().hasText()) {
                onText(update.getMessage());
            }
        } catch (RuntimeException e) {
            log.error("Failed to handle update {}", update.getUpdateId(), e);
            if (creatorId != 0) {
                sender.send(creatorId, Screen.of("⚠️ <b>Bot error</b>\n<code>" + Texts.esc(String.valueOf(e)) + "</code>"));
            }
        }
    }

    private void onText(Message message) {
        final long chatId = message.getChatId();
        if (!message.isUserMessage()) {
            // Group chats: only react to commands, and point people to the private chat
            if (message.getText().startsWith("/")) {
                sender.send(chatId, Screen.of(Texts.privateOnly(), Keyboards.openBot(links.bot())));
            }
            return;
        }
        // Anything typed in the private chat: remember the user and offer the app.
        // An invite code after /start (t.me/<bot>?start=<code>) opens that event.
        userService.welcomeUser(message.getFrom());
        final String[] parts = message.getText().strip().split("\\s+", 2);
        final String payload = parts[0].equals("/start") && parts.length > 1 ? parts[1] : null;
        sender.send(chatId, welcome(payload));
    }

    private Screen welcome(String eventId) {
        if (!links.miniAppEnabled()) {
            return Screen.of(Texts.welcomeNoApp());
        }
        final String url = eventId != null && eventId.matches("[A-Za-z0-9_-]{1,64}")
                ? links.appEvent(eventId) : links.app();
        return Screen.of(Texts.welcome(), Keyboards.openApp("🎅 Відкрити Таємного Миколая", url));
    }
}
