package ua.bot.secretsaintnicholas.web;

import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RestController;
import org.telegram.telegrambots.meta.api.objects.Update;
import tools.jackson.databind.json.JsonMapper;
import ua.bot.secretsaintnicholas.bot.telegram.SecretSantaBot;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;

/**
 * Receives updates from Telegram when the bot runs in webhook mode (see TelegramConfig).
 * Telegram sends the secret configured in setWebhook in a header, so nobody else can post fake updates.
 */
@Slf4j
@RestController
public class WebhookController {

    public static final String PATH = "/telegram/webhook";
    static final String SECRET_HEADER = "X-Telegram-Bot-Api-Secret-Token";

    private static final JsonMapper JSON = JsonMapper.builder().build();

    private final SecretSantaBot bot;
    private final byte[] secret;

    public WebhookController(SecretSantaBot bot, @Value("${telegram.bot.api.token}") String botToken) {
        this.bot = bot;
        this.secret = webhookSecret(botToken).getBytes(StandardCharsets.UTF_8);
    }

    @PostMapping(PATH)
    public ResponseEntity<Void> onUpdate(@RequestHeader(value = SECRET_HEADER, required = false) String token,
                                         @RequestBody String body) {
        if (token == null || !MessageDigest.isEqual(secret, token.getBytes(StandardCharsets.UTF_8))) {
            return ResponseEntity.status(HttpStatus.FORBIDDEN).build();
        }
        try {
            bot.consume(JSON.readValue(body, Update.class));
        } catch (RuntimeException e) {
            // Always acknowledge, otherwise Telegram keeps re-sending the same broken update
            log.error("Could not process webhook update", e);
        }
        return ResponseEntity.ok().build();
    }

    /** Derived from the bot token, so no extra setting is needed; only [0-9a-f] as Telegram requires. */
    public static String webhookSecret(String botToken) {
        return java.util.HexFormat.of().formatHex(
                InitDataValidator.hmac("webhook-secret".getBytes(StandardCharsets.UTF_8), botToken));
    }
}
