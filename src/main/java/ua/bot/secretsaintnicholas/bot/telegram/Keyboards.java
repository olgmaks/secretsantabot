package ua.bot.secretsaintnicholas.bot.telegram;

import org.telegram.telegrambots.meta.api.objects.replykeyboard.InlineKeyboardMarkup;
import org.telegram.telegrambots.meta.api.objects.replykeyboard.buttons.InlineKeyboardButton;
import org.telegram.telegrambots.meta.api.objects.replykeyboard.buttons.InlineKeyboardRow;
import ua.bot.secretsaintnicholas.models.SecretSantaEventModel;

import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;

/**
 * Inline buttons shown under the bot's messages. Callback data formats are defined here
 * and parsed in {@link SecretSantaBot}. Telegram limits callback data to 64 bytes.
 */
public final class Keyboards {

    private Keyboards() {
    }

    // callback data
    static final String HOME = "home";
    static final String HELP = "help";
    static final String NEW = "new";
    static final String CANCEL = "cancel";
    static final String MY_EVENTS = "my";
    static final String EVENT = "ev:";           // ev:<code>      open event card
    static final String DRAW = "draw:";          // draw:<code>    ask for confirmation
    static final String DRAW_CONFIRM = "drawok:"; // drawok:<code> run the draw
    static final String MY_RECEIVER = "mine:";   // mine:<code>    show my receiver again

    // Bot API button styles; older apps just show the default look
    private static final String GREEN = "success";
    private static final String BLUE = "primary";

    public static InlineKeyboardMarkup home() {
        return rows(
                row(styled("🎁 Створити подію", NEW, BLUE)),
                row(cb("📋 Мої події", MY_EVENTS), cb("❓ Як це працює", HELP)));
    }

    public static InlineKeyboardMarkup help() {
        return rows(row(styled("🎁 Створити подію", NEW, BLUE)), row(cb("⬅️ Головне меню", HOME)));
    }

    public static InlineKeyboardMarkup cancel() {
        return rows(row(cb("✖️ Скасувати", CANCEL)));
    }

    public static InlineKeyboardMarkup myEvents(List<SecretSantaEventModel> events, Long userId) {
        final List<InlineKeyboardRow> rows = new ArrayList<>();
        for (SecretSantaEventModel e : events) {
            rows.add(row(cb(Texts.eventButton(e, userId), EVENT + e.getId())));
        }
        rows.add(row(styled("🎁 Створити подію", NEW, events.isEmpty() ? BLUE : null), cb("⬅️ Меню", HOME)));
        return new InlineKeyboardMarkup(rows);
    }

    public static InlineKeyboardMarkup eventCard(SecretSantaEventModel event, Long viewerId, String inviteLink) {
        final List<InlineKeyboardRow> rows = new ArrayList<>();
        if (event.isOpen()) {
            rows.add(row(url("📤 Запросити друзів", shareUrl(inviteLink, Texts.shareText(event)))));
            if (event.isAdmin(viewerId)) {
                rows.add(row(styled("🎲 Провести жеребкування", DRAW + event.getId(), GREEN)));
            }
            rows.add(row(cb("🔄 Оновити", EVENT + event.getId()), cb("⬅️ Мої події", MY_EVENTS)));
        } else {
            rows.add(row(styled("🎁 Кому я дарую?", MY_RECEIVER + event.getId(), GREEN)));
            rows.add(row(cb("⬅️ Мої події", MY_EVENTS)));
        }
        return new InlineKeyboardMarkup(rows);
    }

    public static InlineKeyboardMarkup confirmDraw(SecretSantaEventModel event) {
        return rows(
                row(styled("✅ Так, провести", DRAW_CONFIRM + event.getId(), GREEN)),
                row(cb("⬅️ Назад", EVENT + event.getId())));
    }

    public static InlineKeyboardMarkup openEvent(SecretSantaEventModel event) {
        return rows(row(cb("🎄 Відкрити подію", EVENT + event.getId())));
    }

    public static InlineKeyboardMarkup backToEvent(SecretSantaEventModel event) {
        return rows(row(cb("⬅️ До події", EVENT + event.getId()), cb("📋 Мої події", MY_EVENTS)));
    }

    public static InlineKeyboardMarkup backHome() {
        return rows(row(cb("📋 Мої події", MY_EVENTS), cb("⬅️ Меню", HOME)));
    }

    public static InlineKeyboardMarkup openBot(String botUsername) {
        return rows(row(url("💬 Написати боту", "https://t.me/" + botUsername)));
    }

    /** Opens Telegram's "share to chat" picker with the invite link and a short message. */
    static String shareUrl(String link, String text) {
        return "https://t.me/share/url?url=" + URLEncoder.encode(link, StandardCharsets.UTF_8)
                + "&text=" + URLEncoder.encode(text, StandardCharsets.UTF_8);
    }

    // ---------- builders ----------

    private static InlineKeyboardButton cb(String text, String data) {
        return InlineKeyboardButton.builder().text(text).callbackData(data).build();
    }

    private static InlineKeyboardButton styled(String text, String data, String style) {
        return InlineKeyboardButton.builder().text(text).callbackData(data).style(style).build();
    }

    private static InlineKeyboardButton url(String text, String url) {
        return InlineKeyboardButton.builder().text(text).url(url).build();
    }

    private static InlineKeyboardRow row(InlineKeyboardButton... buttons) {
        return new InlineKeyboardRow(buttons);
    }

    private static InlineKeyboardMarkup rows(InlineKeyboardRow... rows) {
        return new InlineKeyboardMarkup(List.of(rows));
    }
}
