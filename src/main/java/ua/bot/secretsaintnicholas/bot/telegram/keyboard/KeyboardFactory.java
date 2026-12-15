package ua.bot.secretsaintnicholas.bot.telegram.keyboard;

import org.telegram.telegrambots.meta.api.objects.replykeyboard.InlineKeyboardMarkup;
import org.telegram.telegrambots.meta.api.objects.replykeyboard.ReplyKeyboard;
import org.telegram.telegrambots.meta.api.objects.replykeyboard.buttons.InlineKeyboardButton;
import org.telegram.telegrambots.meta.api.objects.replykeyboard.buttons.InlineKeyboardRow;
import ua.bot.secretsaintnicholas.bot.telegram.constants.Consts;

public class KeyboardFactory {

    public static ReplyKeyboard startButtons() {
        return InlineKeyboardMarkup.builder()
                .keyboardRow(new InlineKeyboardRow(
                        InlineKeyboardButton.builder().text("Створити").callbackData(Consts.NEW_EVENT_CB).build(),
                        InlineKeyboardButton.builder().text("Приєднатися").callbackData(Consts.JOIN_EVENT_CB).build()))
                .build();
    }
}