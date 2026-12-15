package ua.bot.secretsaintnicholas.web;

import org.telegram.telegrambots.meta.api.objects.User;

/**
 * The verified identity of a Mini App user, taken from Telegram's signed initData.
 *
 * @param startParam   the "startapp" parameter of the link that opened the app (event code), may be null
 * @param canWriteToPm whether the bot is allowed to send this user private messages
 */
public record TelegramInitData(long userId, String firstName, String lastName, String username,
                               boolean canWriteToPm, String startParam, long authDate) {

    /** As a Telegram API user, for {@link ua.bot.secretsaintnicholas.service.UserService}. */
    public User toTelegramUser() {
        return User.builder().id(userId).firstName(firstName == null ? "" : firstName)
                .lastName(lastName).userName(username).isBot(false).build();
    }
}
