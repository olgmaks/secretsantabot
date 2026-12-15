package ua.bot.secretsaintnicholas.bot.telegram;

import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;

import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.util.function.BooleanSupplier;

/**
 * All links the bot and the Mini App hand out.
 */
@Component
public class AppLinks {

    private final String publicUrl;
    private final String botUsername;
    private final BooleanSupplier hasMainApp;

    @Autowired
    public AppLinks(@Value("${app.public-url:}") String publicUrl,
                    @Value("${telegram.bot.api.username}") String botUsername,
                    MainAppStatus hasMainApp) {
        this.publicUrl = publicUrl == null ? "" : publicUrl.replaceAll("/+$", "");
        this.botUsername = botUsername;
        this.hasMainApp = hasMainApp;
    }

    /** For tests. */
    public AppLinks(String publicUrl, String botUsername, boolean hasMainApp) {
        this.publicUrl = publicUrl == null ? "" : publicUrl.replaceAll("/+$", "");
        this.botUsername = botUsername;
        this.hasMainApp = () -> hasMainApp;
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
     * Invite link. With a Main Mini App configured in BotFather it opens the app directly on the
     * event's join screen ({@code ?startapp=}); without one Telegram would drop that parameter, so
     * the link goes through the chat instead ({@code ?start=}) and the bot answers with a button
     * that opens the event. Both kinds keep working if the setting changes later.
     */
    public String invite(String eventId) {
        return "https://t.me/" + botUsername + (hasMainApp.getAsBoolean() ? "?startapp=" : "?start=") + eventId;
    }

    /**
     * A link that opens the event in the Mini App from message text, or null if there is none.
     * Only Main Mini App links ({@code ?startapp=}) open an app from plain text; web_app buttons
     * are the only other way, and log messages deliberately have no buttons.
     */
    public String eventLink(String eventId) {
        return miniAppEnabled() && hasMainApp.getAsBoolean() ? "https://t.me/" + botUsername + "?startapp=" + eventId : null;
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
