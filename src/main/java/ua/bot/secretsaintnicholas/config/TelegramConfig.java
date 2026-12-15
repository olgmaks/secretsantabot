package ua.bot.secretsaintnicholas.config;

import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.ApplicationRunner;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.telegram.telegrambots.client.okhttp.OkHttpTelegramClient;
import org.telegram.telegrambots.longpolling.TelegramBotsLongPollingApplication;
import org.telegram.telegrambots.meta.api.methods.botapimethods.BotApiMethod;
import org.telegram.telegrambots.meta.api.methods.commands.SetMyCommands;
import org.telegram.telegrambots.meta.api.methods.description.SetMyDescription;
import org.telegram.telegrambots.meta.api.methods.description.SetMyShortDescription;
import org.telegram.telegrambots.meta.api.objects.commands.BotCommand;
import org.telegram.telegrambots.meta.exceptions.TelegramApiException;
import org.telegram.telegrambots.meta.generics.TelegramClient;
import ua.bot.secretsaintnicholas.bot.telegram.SecretSantaBot;

import java.io.Serializable;
import java.util.List;

@Slf4j
@Configuration
public class TelegramConfig {

    @Bean
    public TelegramClient telegramClient(@Value("${telegram.bot.api.token}") String botToken) {
        return new OkHttpTelegramClient(botToken);
    }

    @Bean(destroyMethod = "close")
    public TelegramBotsLongPollingApplication telegramBotsApplication() {
        return new TelegramBotsLongPollingApplication();
    }

    /** Sets up the bot profile and starts long polling once the Spring context is ready. */
    @Bean
    public ApplicationRunner registerBot(TelegramBotsLongPollingApplication application,
                                         TelegramClient client,
                                         SecretSantaBot bot,
                                         @Value("${telegram.bot.api.token}") String botToken) {
        return args -> {
            setUpProfile(client);
            application.registerBot(botToken, bot);
        };
    }

    /**
     * Command menu (the "Menu" button next to the input field) and the texts shown
     * on the bot's profile / empty chat. Safe to repeat on every start.
     */
    private static void setUpProfile(TelegramClient client) {
        execute(client, SetMyCommands.builder().commands(List.of(
                new BotCommand("start", "🏠 Головне меню"),
                new BotCommand("new", "🎁 Створити подію"),
                new BotCommand("events", "📋 Мої події"),
                new BotCommand("help", "❓ Як це працює"))).build());
        execute(client, SetMyShortDescription.builder()
                .shortDescription("🎅 Таємний Миколай для друзів, колег і родини: запрошення за посиланням і чесне жеребкування 🎁")
                .build());
        execute(client, SetMyDescription.builder()
                .description("""
                        🎅 Таємний Миколай для друзів, колег і родини.

                        1️⃣ Створіть подію
                        2️⃣ Надішліть друзям посилання-запрошення
                        3️⃣ Проведіть жеребкування — кожен таємно дізнається, кому дарує подарунок 🎁

                        Натисніть «Start», щоб почати!""")
                .build());
    }

    private static <T extends Serializable> void execute(TelegramClient client, BotApiMethod<T> method) {
        try {
            client.execute(method);
        } catch (TelegramApiException e) {
            log.warn("Could not apply {}: {}", method.getMethod(), e.getMessage());
        }
    }
}
