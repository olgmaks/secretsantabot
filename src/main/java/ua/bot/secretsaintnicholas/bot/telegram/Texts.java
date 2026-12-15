package ua.bot.secretsaintnicholas.bot.telegram;

import ua.bot.secretsaintnicholas.models.SecretSantaEventModel;
import ua.bot.secretsaintnicholas.models.UserModel;
import ua.bot.secretsaintnicholas.service.EventsService;

import java.util.List;

/**
 * All user-facing texts (Telegram HTML parse mode). User-provided values are always escaped.
 */
public final class Texts {

    private Texts() {
    }

    /** Participant names above this count go into an expandable quote. */
    private static final int COLLAPSE_AFTER = 8;

    // ---------- screens ----------

    public static String home() {
        return """
                🎅 <b>Таємний Миколай</b>

                Обмін подарунками з друзями, колегами чи родиною — без зайвої метушні:

                1️⃣ Створіть подію
                2️⃣ Надішліть друзям посилання-запрошення
                3️⃣ Проведіть жеребкування — кожен <b>таємно</b> дізнається, кому дарує подарунок 🎁""";
    }

    public static String help() {
        return """
                ❓ <b>Як це працює</b>

                <b>Організатор</b> створює подію і ділиться посиланням-запрошенням. \
                Учасники відкривають посилання і натискають <b>Start</b> — більше нічого не потрібно.

                Коли всі зібралися, організатор натискає <b>🎲 Провести жеребкування</b>. \
                Кожен учасник отримає ім'я свого підопічного в особистому повідомленні \
                (його завжди можна переглянути ще раз у <b>📋 Мої події</b>).

                Команди: /start — головне меню, /new — нова подія, /events — мої події""";
    }

    public static String askTitle() {
        return """
                ✏️ <b>Як назвемо подію?</b>

                Напишіть назву у відповідь, наприклад: <i>Офіс 2026</i> або <i>Родина 🎄</i>""";
    }

    public static String titleAccepted(String title) {
        return "✏️ Назва: <b>" + esc(title) + "</b> ✅";
    }

    public static String invalidTitle() {
        return "🙈 Назва має бути від 1 до " + EventsService.MAX_TITLE_LENGTH
                + " символів і не починатися з «/». Спробуйте ще раз:";
    }

    public static String myEvents(List<SecretSantaEventModel> events) {
        if (events.isEmpty()) {
            return """
                    📋 <b>Мої події</b>

                    У вас ще немає подій.
                    Створіть свою або попросіть у друзів посилання-запрошення 💌""";
        }
        return "📋 <b>Мої події</b>\n\n"
                + "👑 — ви організатор · 🟢 — реєстрація відкрита · 🔒 — жеребкування проведено";
    }

    public static String eventButton(SecretSantaEventModel event, Long userId) {
        final String state = event.isOpen() ? "🟢" : "🔒";
        final String role = event.isAdmin(userId) ? " 👑" : "";
        return state + " " + event.getTitle() + role + " · " + event.participantCount() + " 👥";
    }

    /**
     * The event card: title, status, participants and (while open) the invite link.
     *
     * @param banner optional first line, e.g. "🎉 Подію створено!"
     */
    public static String eventCard(SecretSantaEventModel event, Long viewerId, String inviteLink, String banner) {
        final StringBuilder sb = new StringBuilder();
        if (banner != null) {
            sb.append(banner).append("\n\n");
        }
        sb.append("🎄 <b>").append(esc(event.getTitle())).append("</b>\n");
        sb.append(event.isOpen() ? "🟢 Реєстрація відкрита" : "🔒 Жеребкування проведено")
                .append(" · 👥 ").append(participants(event.participantCount())).append("\n\n");

        sb.append(participantList(event)).append("\n\n");

        if (event.isOpen()) {
            sb.append("🔗 <b>Посилання-запрошення:</b>\n").append(inviteLink).append("\n\n");
            sb.append(event.isAdmin(viewerId)
                    ? "Коли всі зберуться — проведіть жеребкування 🎲"
                    : "⏳ Чекаємо, поки організатор проведе жеребкування");
        } else {
            sb.append("Натисніть <b>🎁 Кому я дарую?</b>, щоб переглянути свого підопічного");
        }
        return sb.toString();
    }

    public static String confirmDraw(SecretSantaEventModel event) {
        return "🎲 <b>Провести жеребкування?</b>\n\n"
                + "У «" + esc(event.getTitle()) + "» " + participants(event.participantCount()) + ".\n"
                + "Після жеребкування реєстрацію буде закрито, а кожен учасник отримає "
                + "ім'я свого підопічного в особистому повідомленні.";
    }

    public static String drawDone(SecretSantaEventModel event, int delivered, List<UserModel> notDelivered) {
        final StringBuilder sb = new StringBuilder()
                .append("✅ <b>Жеребкування проведено!</b>\n\n")
                .append("🎄 ").append(esc(event.getTitle())).append("\n")
                .append("📬 Надіслано ").append(delivered).append(" з ").append(event.participantCount());
        if (!notDelivered.isEmpty()) {
            sb.append("\n\n⚠️ Не вдалося надіслати: ");
            sb.append(String.join(", ", notDelivered.stream().map(Texts::name).toList()));
            sb.append("\nВони можуть переглянути результат у 📋 Мої події.");
        }
        return sb.toString();
    }

    /** The secret message each participant gets. The receiver's name is hidden under a spoiler. */
    public static String yourReceiver(SecretSantaEventModel event, UserModel giver, UserModel receiver) {
        return "🎅 <b>" + esc(firstName(giver)) + ", жеребкування відбулося!</b>\n"
                + "🎄 " + esc(event.getTitle()) + "\n\n"
                + "Ви — Таємний Миколай для:\n"
                + "<tg-spoiler>🎁 <b>" + name(receiver) + "</b></tg-spoiler>\n\n"
                + "<i>Торкніться, щоб побачити. Тссс… це секрет 🤫</i>";
    }

    public static String joined(SecretSantaEventModel event) {
        return "🎉 <b>Ви приєдналися до «" + esc(event.getTitle()) + "»!</b>";
    }

    public static String alreadyJoined() {
        return "👌 <b>Ви вже берете участь у цій події</b>";
    }

    public static String created() {
        return "🎉 <b>Подію створено!</b> Надішліть друзям посилання-запрошення 👇";
    }

    public static String newParticipant(SecretSantaEventModel event, UserModel participant, int count) {
        return "➕ Новий учасник: <b>" + name(participant) + "</b>\n"
                + "🎄 " + esc(event.getTitle()) + " · 👥 " + participants(count);
    }

    public static String inviteNotFound() {
        return """
                😕 <b>Запрошення недійсне</b>

                Таку подію не знайдено — перевірте посилання в організатора.""";
    }

    public static String registrationClosed(SecretSantaEventModel event) {
        return "🔒 <b>Реєстрацію на «" + esc(event.getTitle()) + "» закрито</b>\n\n"
                + "Жеребкування вже відбулося. Попросіть організатора створити нову подію.";
    }

    public static String privateOnly() {
        return "🎅 Я працюю в особистих повідомленнях — напишіть мені напряму 👇";
    }

    public static String unknownInput() {
        return "🤔 Не зовсім зрозумів. Ось що я вмію:";
    }

    public static String somethingWentWrong() {
        return "😵 Щось пішло не так. Спробуйте ще раз трохи пізніше.";
    }

    // ---------- short popups (answerCallbackQuery) ----------

    public static final String TOAST_NOT_FOUND = "Подію не знайдено";
    public static final String TOAST_ONLY_ADMIN = "Провести жеребкування може лише організатор 👑";
    public static final String TOAST_ALREADY_DRAWN = "Жеребкування вже проведено 🔒";
    public static final String TOAST_NO_RECEIVER = "Для вас немає результату в цій події";
    public static final String TOAST_TOO_FEW = "Потрібно щонайменше " + EventsService.MIN_PARTICIPANTS
            + " учасники. Надішліть запрошення друзям 📤";

    // ---------- share message ----------

    public static String shareText(SecretSantaEventModel event) {
        return "🎅 Запрошую тебе на Таємного Миколая «" + event.getTitle() + "»! Відкрий посилання, щоб приєднатися 🎁";
    }

    // ---------- helpers ----------

    private static String participantList(SecretSantaEventModel event) {
        final List<UserModel> list = event.getParticipants() == null ? List.of() : event.getParticipants();
        final StringBuilder names = new StringBuilder();
        for (UserModel p : list) {
            if (!names.isEmpty()) {
                names.append('\n');
            }
            names.append(event.isAdmin(p.getId()) ? "👑 " : "• ").append(name(p));
        }
        return list.size() > COLLAPSE_AFTER
                ? "<blockquote expandable>" + names + "</blockquote>"
                : "<blockquote>" + names + "</blockquote>";
    }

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

    /** Escaped display name: "Марія Петренко (@maria)". */
    public static String name(UserModel u) {
        final StringBuilder sb = new StringBuilder();
        if (u.getFirstName() != null) {
            sb.append(u.getFirstName());
        }
        if (u.getLastName() != null) {
            sb.append(sb.isEmpty() ? "" : " ").append(u.getLastName());
        }
        if (u.getUsername() != null) {
            sb.append(sb.isEmpty() ? "@" + u.getUsername() : " (@" + u.getUsername() + ")");
        }
        return esc(sb.isEmpty() ? "Учасник " + u.getId() : sb.toString());
    }

    private static String firstName(UserModel u) {
        return u.getFirstName() != null ? u.getFirstName() : "Привіт";
    }

    /** Escapes text for Telegram HTML parse mode. */
    public static String esc(String s) {
        if (s == null) {
            return "";
        }
        return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;").replace("\"", "&quot;");
    }
}
