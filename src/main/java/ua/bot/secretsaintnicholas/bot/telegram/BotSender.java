package ua.bot.secretsaintnicholas.bot.telegram;

import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;
import org.telegram.telegrambots.meta.api.methods.AnswerCallbackQuery;
import org.telegram.telegrambots.meta.api.methods.ParseMode;
import org.telegram.telegrambots.meta.api.methods.send.SendMessage;
import org.telegram.telegrambots.meta.api.methods.updatingmessages.EditMessageText;
import org.telegram.telegrambots.meta.api.objects.LinkPreviewOptions;
import org.telegram.telegrambots.meta.api.objects.message.Message;
import org.telegram.telegrambots.meta.exceptions.TelegramApiException;
import org.telegram.telegrambots.meta.exceptions.TelegramApiRequestException;
import org.telegram.telegrambots.meta.generics.TelegramClient;

import java.util.Optional;

/**
 * Sends and edits bot messages. Failures are logged and reported as return values,
 * never thrown, so one undeliverable message doesn't break a whole flow.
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

    /** Replaces the text and buttons of an existing message. */
    public boolean edit(long chatId, int messageId, Screen screen) {
        try {
            client.execute(EditMessageText.builder()
                    .chatId(chatId)
                    .messageId(messageId)
                    .text(screen.html())
                    .parseMode(ParseMode.HTML)
                    .linkPreviewOptions(NO_PREVIEW)
                    .replyMarkup(screen.buttons())
                    .build());
            return true;
        } catch (TelegramApiException e) {
            if (describe(e).contains("message is not modified")) {
                return true; // e.g. "Refresh" with nothing new: the message already shows this
            }
            log.warn("Could not edit message {} in {}: {}", messageId, chatId, describe(e));
            return false;
        }
    }

    /** Edits the message the user tapped, or sends a new one if it can no longer be edited. */
    public void show(long chatId, Integer messageId, Screen screen) {
        if (messageId == null || !edit(chatId, messageId, screen)) {
            send(chatId, screen);
        }
    }

    /** Stops the loading spinner on a tapped button, optionally with a short popup. */
    public void answer(String callbackQueryId, String text, boolean alert) {
        try {
            client.execute(AnswerCallbackQuery.builder()
                    .callbackQueryId(callbackQueryId)
                    .text(text)
                    .showAlert(alert)
                    .build());
        } catch (TelegramApiException e) {
            log.debug("Could not answer callback {}: {}", callbackQueryId, describe(e));
        }
    }

    private static String describe(TelegramApiException e) {
        return e instanceof TelegramApiRequestException r && r.getApiResponse() != null
                ? r.getApiResponse() : String.valueOf(e.getMessage());
    }
}
