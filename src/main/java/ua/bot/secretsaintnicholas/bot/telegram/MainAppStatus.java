package ua.bot.secretsaintnicholas.bot.telegram;

import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;
import org.telegram.telegrambots.meta.api.methods.GetMe;
import org.telegram.telegrambots.meta.api.objects.User;
import org.telegram.telegrambots.meta.generics.TelegramClient;

import java.time.Duration;
import java.util.function.BooleanSupplier;

/**
 * Whether the bot has a Main Mini App configured in BotFather (Bot Settings → Configure Mini App).
 * Only then do {@code t.me/<bot>?startapp=<code>} links open the app; otherwise Telegram silently
 * opens the plain chat and drops the code. Cached briefly, so enabling it in BotFather takes
 * effect without a restart.
 */
@Slf4j
@Component
public class MainAppStatus implements BooleanSupplier {

    private static final Duration TTL = Duration.ofMinutes(5);

    private final TelegramClient client;
    private volatile boolean enabled;
    private volatile long checkedAt;

    public MainAppStatus(TelegramClient client) {
        this.client = client;
    }

    @Override
    public boolean getAsBoolean() {
        final long now = System.currentTimeMillis();
        if (now - checkedAt > TTL.toMillis()) {
            checkedAt = now;
            try {
                final User me = client.execute(new GetMe());
                final boolean current = Boolean.TRUE.equals(me.getHasMainWebApp());
                if (current != enabled) {
                    log.info(current ? "Main Mini App is configured: invite links open the app directly"
                            : "No Main Mini App configured in BotFather: invite links go through the chat");
                }
                enabled = current;
            } catch (Exception e) {
                log.warn("Could not check the bot's Main Mini App: {}", e.getMessage());
            }
        }
        return enabled;
    }
}
