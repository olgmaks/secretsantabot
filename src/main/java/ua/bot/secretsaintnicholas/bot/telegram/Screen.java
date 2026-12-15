package ua.bot.secretsaintnicholas.bot.telegram;

import org.telegram.telegrambots.meta.api.objects.replykeyboard.InlineKeyboardMarkup;

/**
 * A message the bot shows: HTML text plus optional inline buttons under it.
 */
public record Screen(String html, InlineKeyboardMarkup buttons) {

    public static Screen of(String html) {
        return new Screen(html, null);
    }

    public static Screen of(String html, InlineKeyboardMarkup buttons) {
        return new Screen(html, buttons);
    }
}
