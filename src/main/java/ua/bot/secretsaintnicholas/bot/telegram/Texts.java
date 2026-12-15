package ua.bot.secretsaintnicholas.bot.telegram;

import ua.bot.secretsaintnicholas.models.SecretSantaEventModel;
import ua.bot.secretsaintnicholas.models.UserModel;

import java.util.List;

/**
 * Chat texts (Telegram HTML parse mode) and formatting helpers shared with the Mini App templates.
 * The chat is a log: each message records something that happened and never changes afterwards.
 * User-provided values are always escaped.
 */
public final class Texts {

    private Texts() {
    }

    // ---------- chat: welcome ----------

    public static String welcome() {
        return """
                🎅 <b>Таємний Миколай</b>

                Обмін подарунками з друзями, колегами чи родиною:

                1️⃣ Створіть подію
                2️⃣ Надішліть друзям посилання-запрошення
                3️⃣ Проведіть жеребкування — кожен <b>таємно</b> дізнається, кому дарує подарунок 🎁

                Тут, у чаті, я повідомлятиму про все, що відбувається. \
                А керувати подіями — у застосунку 👇""";
    }

    public static String invitation(SecretSantaEventModel event) {
        if (!event.isOpen()) {
            return "🔒 <b>Реєстрацію на «" + esc(event.getTitle()) + "» закрито</b>\n\n"
                    + "Жеребкування вже відбулося.";
        }
        return "💌 <b>Вас запрошено на Таємного Миколая «" + esc(event.getTitle()) + "»!</b>\n\n"
                + "👑 Організатор: " + name(event.getAdmin()) + "\n"
                + "👥 Вже " + participants(event.participantCount()) + "\n\n"
                + "Натисніть кнопку нижче, щоб приєднатися 👇";
    }

    public static String welcomeNoApp() {
        return "🎅 <b>Таємний Миколай</b>\n\nЗастосунок ще не налаштовано — спробуйте трохи пізніше.";
    }

    public static String privateOnly() {
        return "🎅 Я працюю в особистих повідомленнях — напишіть мені напряму 👇";
    }

    // ---------- chat: event log ----------

    // Log messages have no buttons: the event name links into the Mini App when such a link
    // exists (eventLink != null), otherwise it is plain text and the chat's menu button opens the app.

    public static String eventCreated(SecretSantaEventModel event, String eventLink, String inviteLink) {
        return "🎉 <b>Подію " + eventRef(event, eventLink) + " створено!</b>\n\n"
                + "Надішліть друзям посилання-запрошення:\n" + esc(inviteLink);
    }

    public static String youJoined(SecretSantaEventModel event, String eventLink) {
        return "✅ Ви приєдналися до <b>" + eventRef(event, eventLink) + "</b>\n"
                + "👥 " + participants(event.participantCount()) + " · чекаємо на жеребкування";
    }

    public static String newParticipant(SecretSantaEventModel event, String eventLink, UserModel participant) {
        return "➕ Новий учасник у <b>" + eventRef(event, eventLink) + "</b>: " + name(participant) + "\n"
                + "👥 " + participants(event.participantCount());
    }

    /** The secret message each participant gets. The receiver's name is hidden under a spoiler. */
    public static String yourReceiver(SecretSantaEventModel event, String eventLink, UserModel giver, UserModel receiver) {
        return "🎅 <b>" + esc(giver.getFirstName() != null ? giver.getFirstName() : "Привіт")
                + ", жеребкування " + eventRef(event, eventLink) + " відбулося!</b>\n\n"
                + "Ви — Таємний Миколай для:\n"
                + "<tg-spoiler>🎁 <b>" + name(receiver) + "</b></tg-spoiler>\n\n"
                + "<i>Торкніться, щоб побачити. Тссс… це секрет 🤫</i>";
    }

    public static String drawSummary(SecretSantaEventModel event, String eventLink, int delivered,
                                     List<UserModel> notDelivered) {
        final StringBuilder sb = new StringBuilder()
                .append("🎲 <b>Жеребкування ").append(eventRef(event, eventLink)).append(" проведено</b>\n")
                .append("📬 Надіслано ").append(delivered).append(" з ").append(event.participantCount());
        if (!notDelivered.isEmpty()) {
            sb.append("\n\n⚠️ Не вдалося написати: ")
                    .append(String.join(", ", notDelivered.stream().map(Texts::name).toList()))
                    .append("\nВони побачать результат у застосунку.");
        }
        return sb.toString();
    }

    /** «Title», as a link into the app when one is given. */
    static String eventRef(SecretSantaEventModel event, String eventLink) {
        final String title = "«" + esc(event.getTitle()) + "»";
        return eventLink == null ? title : "<a href=\"" + esc(eventLink) + "\">" + title + "</a>";
    }

    public static String shareText(SecretSantaEventModel event) {
        return "🎅 Запрошую тебе на Таємного Миколая «" + event.getTitle() + "»! Відкрий посилання, щоб приєднатися 🎁";
    }

    // ---------- helpers (also used from Thymeleaf templates) ----------

    /** "5 учасників", "2 учасники", "1 учасник", "21 учасник", "11 учасників". */
    public static String participants(int n) {
        return n + " " + plural(n, "учасник", "учасники", "учасників");
    }

    public static String plural(int n, String one, String few, String many) {
        final int mod100 = Math.abs(n) % 100;
        final int mod10 = mod100 % 10;
        if (mod100 >= 11 && mod100 <= 14) {
            return many;
        }
        if (mod10 == 1) {
            return one;
        }
        if (mod10 >= 2 && mod10 <= 4) {
            return few;
        }
        return many;
    }

    /** Escaped display name for chat messages: "Марія Петренко (@maria)". */
    public static String name(UserModel u) {
        return esc(plainName(u));
    }

    /** Unescaped display name (Thymeleaf escapes on its own). */
    public static String plainName(UserModel u) {
        final StringBuilder sb = new StringBuilder();
        if (u.getFirstName() != null && !u.getFirstName().isBlank()) {
            sb.append(u.getFirstName());
        }
        if (u.getLastName() != null && !u.getLastName().isBlank()) {
            sb.append(sb.isEmpty() ? "" : " ").append(u.getLastName());
        }
        if (u.getUsername() != null) {
            sb.append(sb.isEmpty() ? "@" + u.getUsername() : " (@" + u.getUsername() + ")");
        }
        return sb.isEmpty() ? "Учасник " + u.getId() : sb.toString();
    }

    /** First letter for avatar circles. */
    public static String initial(UserModel u) {
        final String n = plainName(u).replace("@", "");
        return n.isEmpty() ? "?" : n.substring(0, n.offsetByCodePoints(0, 1)).toUpperCase();
    }

    /** Escapes text for Telegram HTML parse mode. */
    public static String esc(String s) {
        if (s == null) {
            return "";
        }
        return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;").replace("\"", "&quot;");
    }
}
