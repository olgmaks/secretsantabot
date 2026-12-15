package ua.bot.secretsaintnicholas.config;

import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.ApplicationRunner;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.telegram.telegrambots.client.okhttp.OkHttpTelegramClient;
import org.telegram.telegrambots.longpolling.TelegramBotsLongPollingApplication;
import org.telegram.telegrambots.meta.api.methods.botapimethods.BotApiMethod;
import org.telegram.telegrambots.meta.api.methods.commands.SetMyCommands;
import org.telegram.telegrambots.meta.api.methods.description.SetMyDescription;
import org.telegram.telegrambots.meta.api.methods.description.SetMyShortDescription;
import org.telegram.telegrambots.meta.api.methods.menubutton.SetChatMenuButton;
import org.telegram.telegrambots.meta.api.methods.updates.DeleteWebhook;
import org.telegram.telegrambots.meta.api.methods.updates.SetWebhook;
import org.telegram.telegrambots.meta.api.objects.commands.BotCommand;
import org.telegram.telegrambots.meta.api.objects.menubutton.MenuButtonCommands;
import org.telegram.telegrambots.meta.api.objects.menubutton.MenuButtonWebApp;
import org.telegram.telegrambots.meta.api.objects.webapp.WebAppInfo;
import org.telegram.telegrambots.meta.exceptions.TelegramApiException;
import org.telegram.telegrambots.meta.generics.TelegramClient;
import ua.bot.secretsaintnicholas.bot.telegram.AppLinks;
import ua.bot.secretsaintnicholas.bot.telegram.SecretSantaBot;
import ua.bot.secretsaintnicholas.web.WebhookController;

import java.io.Serializable;
import java.util.List;

/**
 * Connects the bot to Telegram on startup.
 * <ul>
 *   <li>With a public HTTPS URL (deployed): webhook mode. Telegram posts updates to
 *       {@link WebhookController}, which also wakes the app on hosts that sleep when idle (Render).</li>
 *   <li>Without (local dev): long polling.</li>
 * </ul>
 * Only one of them can be active per bot token, so use a separate test bot for local development.
 */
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

    @Bean
    @ConditionalOnProperty(name = "telegram.bot.enabled", havingValue = "true", matchIfMissing = true)
    public ApplicationRunner connectBot(TelegramBotsLongPollingApplication polling,
                                        TelegramClient client,
                                        SecretSantaBot bot,
                                        AppLinks links,
                                        @Value("${telegram.bot.api.token}") String botToken) {
        return args -> {
            setUpProfile(client, links);
            if (links.miniAppEnabled()) {
                final String url = links.publicUrl() + WebhookController.PATH;
                client.execute(SetWebhook.builder()
                        .url(url)
                        .secretToken(WebhookController.webhookSecret(botToken))
                        .allowedUpdates(List.of("message"))
                        .build());
                log.info("Webhook mode: Telegram will deliver updates to {}", url);
            } else {
                client.execute(DeleteWebhook.builder().build());
                polling.registerBot(botToken, bot);
                log.info("Long polling mode (no app.public-url set, Mini App disabled)");
            }
        };
    }

    /**
     * Command list, the menu button next to the input field (opens the Mini App) and the texts
     * shown on the bot's profile / empty chat. Safe to repeat on every start.
     */
    private static void setUpProfile(TelegramClient client, AppLinks links) {
        execute(client, SetMyCommands.builder().commands(List.of(
                new BotCommand("start", "🎅 Відкрити Таємного Миколая"))).build());
        execute(client, SetChatMenuButton.builder().menuButton(links.miniAppEnabled()
                ? MenuButtonWebApp.builder().text("🎅 Відкрити").webAppInfo(new WebAppInfo(links.app())).build()
                : MenuButtonCommands.builder().build()).build());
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
