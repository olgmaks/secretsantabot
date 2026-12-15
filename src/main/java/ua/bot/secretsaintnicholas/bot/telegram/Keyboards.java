package ua.bot.secretsaintnicholas.bot.telegram;

import org.telegram.telegrambots.meta.api.objects.replykeyboard.InlineKeyboardMarkup;
import org.telegram.telegrambots.meta.api.objects.replykeyboard.buttons.InlineKeyboardButton;
import org.telegram.telegrambots.meta.api.objects.replykeyboard.buttons.InlineKeyboardRow;
import org.telegram.telegrambots.meta.api.objects.webapp.WebAppInfo;

import java.util.List;

/**
 * The single button under each chat log message: it opens the Mini App.
 */
public final class Keyboards {

    private Keyboards() {
    }

    /** Opens the Mini App at {@code url} (web_app buttons work in private chats only). */
    public static InlineKeyboardMarkup openApp(String text, String url) {
        return single(InlineKeyboardButton.builder().text(text).webApp(new WebAppInfo(url)).style("primary").build());
    }

    public static InlineKeyboardMarkup openBot(String botUrl) {
        return single(InlineKeyboardButton.builder().text("💬 Написати боту").url(botUrl).build());
    }

    private static InlineKeyboardMarkup single(InlineKeyboardButton button) {
        return new InlineKeyboardMarkup(List.of(new InlineKeyboardRow(button)));
    }
}
