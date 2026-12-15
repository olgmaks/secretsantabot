package ua.bot.secretsaintnicholas.bot.telegram;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;

import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;

/**
 * All links the bot and the Mini App hand out.
 */
@Component
public class AppLinks {

    private final String publicUrl;
    private final String botUsername;

    public AppLinks(@Value("${app.public-url:}") String publicUrl,
                    @Value("${telegram.bot.api.username}") String botUsername) {
        this.publicUrl = publicUrl == null ? "" : publicUrl.replaceAll("/+$", "");
        this.botUsername = botUsername;
    }

    /** Mini Apps need a public HTTPS URL; without it the bot works but shows no app buttons. */
    public boolean miniAppEnabled() {
        return publicUrl.startsWith("https://");
    }

    public String publicUrl() {
        return publicUrl;
    }

    public String botUsername() {
        return botUsername;
    }

    /** The Mini App, opened from bot buttons. */
    public String app() {
        return publicUrl + "/app";
    }

    /** The Mini App opened straight on an event. */
    public String appEvent(String eventId) {
        return app() + "?event=" + eventId;
    }

    /**
     * Invite link that opens the Mini App directly on the event's join screen. Requires the
     * bot's Main Mini App to be configured in BotFather (Bot Settings → Configure Mini App).
     */
    public String invite(String eventId) {
        return "https://t.me/" + botUsername + "?startapp=" + eventId;
    }

    public String bot() {
        return "https://t.me/" + botUsername;
    }

    /** Telegram's "share to chat" picker with a link and a message. */
    public static String share(String link, String text) {
        return "https://t.me/share/url?url=" + URLEncoder.encode(link, StandardCharsets.UTF_8)
                + "&text=" + URLEncoder.encode(text, StandardCharsets.UTF_8);
    }
}
