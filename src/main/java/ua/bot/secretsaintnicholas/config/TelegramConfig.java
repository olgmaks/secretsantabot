package ua.bot.secretsaintnicholas.config;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.ApplicationRunner;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.telegram.telegrambots.client.okhttp.OkHttpTelegramClient;
import org.telegram.telegrambots.longpolling.TelegramBotsLongPollingApplication;
import org.telegram.telegrambots.meta.generics.TelegramClient;
import ua.bot.secretsaintnicholas.bot.telegram.SecretSaintNicholasBot;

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

    /**
     * Starts long polling once the Spring context is ready.
     * Since telegrambots 7, AbilityBot.onRegister() must be called explicitly.
     */
    @Bean
    public ApplicationRunner registerBot(TelegramBotsLongPollingApplication application,
                                         SecretSaintNicholasBot bot,
                                         @Value("${telegram.bot.api.token}") String botToken) {
        return args -> {
            bot.onRegister();
            application.registerBot(botToken, bot);
        };
    }
}
