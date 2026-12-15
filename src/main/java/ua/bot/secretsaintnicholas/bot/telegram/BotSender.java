package ua.bot.secretsaintnicholas.bot.telegram;

import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;
import org.telegram.telegrambots.meta.api.methods.ParseMode;
import org.telegram.telegrambots.meta.api.methods.send.SendMessage;
import org.telegram.telegrambots.meta.api.objects.LinkPreviewOptions;
import org.telegram.telegrambots.meta.api.objects.message.Message;
import org.telegram.telegrambots.meta.exceptions.TelegramApiException;
import org.telegram.telegrambots.meta.exceptions.TelegramApiRequestException;
import org.telegram.telegrambots.meta.generics.TelegramClient;

import java.util.Optional;

/**
 * Sends chat messages. Failures are logged and returned as empty, never thrown,
 * so one undeliverable message doesn't break a whole flow.
 */
@Slf4j
@Component
@RequiredArgsConstructor
public class BotSender {

    private static final LinkPreviewOptions NO_PREVIEW = LinkPreviewOptions.builder().isDisabled(true).build();

    private final TelegramClient client;

    public Optional<Message> send(long chatId, Screen screen) {
        try {
            return Optional.ofNullable(client.execute(SendMessage.builder()
                    .chatId(chatId)
                    .text(screen.html())
                    .parseMode(ParseMode.HTML)
                    .linkPreviewOptions(NO_PREVIEW)
                    .replyMarkup(screen.buttons())
                    .build()));
        } catch (TelegramApiException e) {
            log.warn("Could not send message to {}: {}", chatId, describe(e));
            return Optional.empty();
        }
    }

    private static String describe(TelegramApiException e) {
        return e instanceof TelegramApiRequestException r && r.getApiResponse() != null
                ? r.getApiResponse() : String.valueOf(e.getMessage());
    }
}
