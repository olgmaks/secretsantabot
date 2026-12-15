package ua.bot.secretsaintnicholas.bot.telegram;

import com.google.cloud.firestore.Firestore;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIf;
import org.telegram.telegrambots.meta.api.interfaces.Validable;
import org.telegram.telegrambots.meta.api.methods.AnswerCallbackQuery;
import org.telegram.telegrambots.meta.api.methods.send.SendMessage;
import org.telegram.telegrambots.meta.api.methods.updatingmessages.EditMessageText;
import org.telegram.telegrambots.meta.api.objects.CallbackQuery;
import org.telegram.telegrambots.meta.api.objects.Update;
import org.telegram.telegrambots.meta.api.objects.User;
import org.telegram.telegrambots.meta.api.objects.chat.Chat;
import org.telegram.telegrambots.meta.api.objects.message.Message;
import org.telegram.telegrambots.meta.api.objects.replykeyboard.InlineKeyboardMarkup;
import org.telegram.telegrambots.meta.api.objects.replykeyboard.buttons.InlineKeyboardButton;
import org.telegram.telegrambots.meta.exceptions.TelegramApiRequestException;
import org.telegram.telegrambots.meta.generics.TelegramClient;
import ua.bot.secretsaintnicholas.FirestoreTestSupport;
import ua.bot.secretsaintnicholas.repositories.SecretSantaEventRepository;
import ua.bot.secretsaintnicholas.repositories.UserRepository;
import ua.bot.secretsaintnicholas.service.EventsService;
import ua.bot.secretsaintnicholas.service.UserService;

import java.lang.reflect.Proxy;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

import static org.junit.jupiter.api.Assertions.*;

/**
 * Drives the real bot handler through a whole Secret Santa, with Firestore behind it and a fake
 * Telegram client that records (and validates) everything the bot would send.
 */
@EnabledIf("ua.bot.secretsaintnicholas.FirestoreTestSupport#enabled")
class BotFlowIT {

    private static final String USERS = FirestoreTestSupport.collection("users");
    private static final String EVENTS = FirestoreTestSupport.collection("events");
    private static final Set<String> ALLOWED_TAGS = Set.of("b", "i", "code", "tg-spoiler", "blockquote");

    private static Firestore firestore;
    private static SecretSantaBot bot;

    private static final List<Object> sent = new ArrayList<>();
    /** Messages the fake Telegram refused because the user blocked the bot. */
    private static final List<SendMessage> undelivered = new ArrayList<>();
    private static final Set<Long> blocked = new HashSet<>();
    private static final AtomicInteger messageIds = new AtomicInteger(100);

    private static final User OLENA = user(1001, "Олена", "olena");
    private static final User MARIA = user(1002, "Марія", null);
    private static final User IVAN = user(1003, "Іван", "ivan_k");
    private static final User LATE = user(1004, "Запізнюк", null);
    private static final User STRANGER = user(1005, "Чужий", null);

    @BeforeAll
    static void setUp() {
        firestore = FirestoreTestSupport.firestore();
        bot = new SecretSantaBot(new BotSender(fakeClient()),
                new UserService(new UserRepository(firestore, USERS)),
                new EventsService(new SecretSantaEventRepository(firestore, EVENTS)),
                "SecretSaintNicholasBot", 0);
    }

    @AfterAll
    static void cleanUp() throws Exception {
        FirestoreTestSupport.deleteAll(firestore, List.of(USERS, EVENTS));
        firestore.close();
    }

    @BeforeEach
    void reset() {
        sent.clear();
        undelivered.clear();
        blocked.clear();
    }

    @Test
    void wholeSecretSanta() {
        // 1. Olena opens the bot: home screen with buttons
        text(OLENA, "/start");
        final SendMessage home = only(SendMessage.class);
        assertTrue(home.getText().contains("Таємний Миколай"));
        assertTrue(callbackData(home.getReplyMarkup()).containsAll(List.of("new", "my", "help")));

        // 2. Taps "Create" -> the same message turns into the title prompt with a Cancel button
        final int homeId = messageIds.get();
        tap(OLENA, homeId, "new");
        final EditMessageText prompt = only(EditMessageText.class);
        assertEquals(homeId, prompt.getMessageId());
        assertTrue(prompt.getText().contains("Як назвемо подію"));
        assertEquals(List.of("cancel"), callbackData(prompt.getReplyMarkup()));
        assertTrue(answered().isEmpty() || answered().getFirst().getText() == null);

        // 3. Types a title (with HTML in it): prompt is tidied up, event card is sent
        text(OLENA, "  Офіс   <2026> 🎄 ");
        final EditMessageText accepted = only(EditMessageText.class);
        assertEquals(homeId, accepted.getMessageId());
        assertTrue(accepted.getText().contains("Офіс &lt;2026&gt; 🎄"));
        final SendMessage card = only(SendMessage.class);
        assertTrue(card.getText().contains("Подію створено"));
        assertTrue(card.getText().contains("<b>Офіс &lt;2026&gt; 🎄</b>"));
        assertTrue(card.getText().contains("1 учасник"));
        final String code = inviteCode(card.getText());
        assertTrue(callbackData(card.getReplyMarkup()).contains("draw:" + code), "organiser sees draw button");
        assertTrue(urls(card.getReplyMarkup()).getFirst().startsWith("https://t.me/share/url?url="));

        // 4. Maria opens the invite link -> joined; Olena is notified
        text(MARIA, "/start join_" + code);
        final List<SendMessage> afterJoin = all(SendMessage.class);
        assertEquals(2, afterJoin.size());
        assertEquals("1002", afterJoin.get(0).getChatId());
        assertTrue(afterJoin.get(0).getText().contains("Ви приєдналися"));
        assertTrue(afterJoin.get(0).getText().contains("Чекаємо, поки організатор"));
        assertFalse(callbackData(afterJoin.get(0).getReplyMarkup()).contains("draw:" + code), "no draw button for guests");
        assertEquals("1001", afterJoin.get(1).getChatId());
        assertTrue(afterJoin.get(1).getText().contains("Новий учасник: <b>Марія</b>"));
        assertTrue(afterJoin.get(1).getText().contains("2 учасники"));

        // 5. Ivan joins, then opens the link again
        text(IVAN, "/start join_" + code);
        sent.clear();
        text(IVAN, "/start join_" + code);
        assertTrue(only(SendMessage.class).getText().contains("вже берете участь"));

        // 6. Maria (not organiser) tries to draw -> popup, nothing changes
        tap(MARIA, 500, "draw:" + code);
        assertEquals(Texts.TOAST_ONLY_ADMIN, onlyAnswer().getText());
        assertTrue(onlyAnswer().getShowAlert());
        assertTrue(all(EditMessageText.class).isEmpty());

        // 7. A stranger cannot open the card
        tap(STRANGER, 501, "ev:" + code);
        assertEquals(Texts.TOAST_NOT_FOUND, onlyAnswer().getText());

        // 8. Olena taps draw -> confirmation; Ivan has blocked the bot meanwhile
        tap(OLENA, 600, "draw:" + code);
        final EditMessageText confirm = only(EditMessageText.class);
        assertTrue(confirm.getText().contains("Провести жеребкування?"));
        assertTrue(confirm.getText().contains("3 учасники"));
        assertEquals(List.of("drawok:" + code, "ev:" + code), callbackData(confirm.getReplyMarkup()));

        blocked.add(IVAN.getId());
        tap(OLENA, 600, "drawok:" + code);
        final List<SendMessage> secrets = new ArrayList<>(all(SendMessage.class));
        assertEquals(2, secrets.size(), "delivered to Olena and Maria");
        assertEquals(1, undelivered.size(), "attempted for Ivan too");
        assertEquals("1003", undelivered.getFirst().getChatId());
        secrets.addAll(undelivered);
        final Map<String, String> receiverOf = new HashMap<>();
        for (SendMessage s : secrets) {
            assertTrue(s.getText().contains("<tg-spoiler>"), "receiver hidden under spoiler");
            receiverOf.put(s.getChatId(), spoiler(s.getText()));
        }
        assertEquals(3, new HashSet<>(receiverOf.values()).size(), "everyone gets a different receiver");
        final EditMessageText summary = only(EditMessageText.class);
        assertTrue(summary.getText().contains("Надіслано 2 з 3"));
        assertTrue(summary.getText().contains("Не вдалося надіслати: Іван (@ivan_k)"));

        // 9. Double-tap on the confirm button does nothing harmful
        tap(OLENA, 600, "drawok:" + code);
        assertEquals(Texts.TOAST_ALREADY_DRAWN, onlyAnswer().getText());
        assertTrue(all(SendMessage.class).isEmpty(), "no second round of secrets");

        // 10. Ivan unblocks and looks up his receiver from the card -> same as the draw assigned
        blocked.clear();
        tap(IVAN, 700, "mine:" + code);
        final EditMessageText ivans = only(EditMessageText.class);
        assertEquals(receiverOf.get("1003"), spoiler(ivans.getText()));

        // 11. Late joiner: registration closed
        text(LATE, "/start join_" + code);
        assertTrue(only(SendMessage.class).getText().contains("Реєстрацію на «Офіс &lt;2026&gt; 🎄» закрито"));

        // 12. "My events" lists the event with its state
        tap(MARIA, 800, "my");
        final EditMessageText mine = only(EditMessageText.class);
        assertTrue(buttonTexts(mine.getReplyMarkup()).stream().anyMatch(t -> t.startsWith("🔒 Офіс <2026> 🎄 · 3")));
    }

    @Test
    void edgeCases() {
        // Broken invite link
        text(MARIA, "/start join_NOPE000000");
        assertTrue(only(SendMessage.class).getText().contains("Запрошення недійсне"));

        // Random text without a pending action
        text(MARIA, "привіт");
        assertTrue(only(SendMessage.class).getText().contains("Не зовсім зрозумів"));

        // Cancel the title prompt: the next text is not treated as a title
        text(MARIA, "/new");
        final int promptId = messageIds.get();
        tap(MARIA, promptId, "cancel");
        assertTrue(only(EditMessageText.class).getText().contains("Таємний Миколай"));
        text(MARIA, "Не назва");
        assertTrue(only(SendMessage.class).getText().contains("Не зовсім зрозумів"));

        // Too long title is rejected, prompt stays active
        text(MARIA, "/new");
        text(MARIA, "x".repeat(EventsService.MAX_TITLE_LENGTH + 1));
        assertTrue(only(SendMessage.class).getText().contains("Назва має бути"));
        text(MARIA, "Родина");
        assertTrue(only(SendMessage.class).getText().contains("Подію створено"));

        // Organiser alone cannot draw
        final String code = inviteCode(last(SendMessage.class).getText());
        sent.clear();
        tap(MARIA, 900, "draw:" + code);
        assertEquals(Texts.TOAST_TOO_FEW, onlyAnswer().getText());

        // Commands in a group chat point to the private chat
        update(Message.builder().messageId(1).date(0).from(MARIA).text("/start")
                .chat(Chat.builder().id(-500L).type("group").build()).build());
        final SendMessage group = only(SendMessage.class);
        assertEquals("-500", group.getChatId());
        assertTrue(group.getText().contains("особистих повідомленнях"));
    }

    // ------------------------------------------------------------------ simulation helpers

    private static void text(User from, String text) {
        sent.clear();
        update(Message.builder().messageId(messageIds.incrementAndGet()).date(0).from(from).text(text)
                .chat(Chat.builder().id(from.getId()).type("private").build()).build());
    }

    private static void tap(User from, int messageId, String data) {
        sent.clear();
        final Message message = Message.builder().messageId(messageId).date(0)
                .chat(Chat.builder().id(from.getId()).type("private").build()).build();
        final Update update = new Update();
        update.setCallbackQuery(new CallbackQuery(UUID.randomUUID().toString(), from, message, null, data, null, "x"));
        bot.consume(update);
    }

    private static void update(Message message) {
        final Update update = new Update();
        update.setMessage(message);
        bot.consume(update);
    }

    private static User user(long id, String firstName, String username) {
        return User.builder().id(id).firstName(firstName).userName(username).isBot(false).build();
    }

    /** Fake client: validates each call like the real one, checks HTML and buttons, records it. */
    private static TelegramClient fakeClient() {
        return (TelegramClient) Proxy.newProxyInstance(TelegramClient.class.getClassLoader(),
                new Class<?>[]{TelegramClient.class}, (proxy, method, args) -> {
                    if (!method.getName().equals("execute")) {
                        throw new UnsupportedOperationException(method.getName());
                    }
                    final Object call = args[0];
                    if (call instanceof Validable v) {
                        v.validate();
                    }
                    if (call instanceof SendMessage m) {
                        checkHtml(m.getText());
                        checkButtons(m.getReplyMarkup() instanceof InlineKeyboardMarkup k ? k : null);
                        if (blocked.contains(Long.parseLong(m.getChatId()))) {
                            undelivered.add(m);
                            throw new TelegramApiRequestException("Forbidden: bot was blocked by the user");
                        }
                        sent.add(m);
                        return Message.builder().messageId(messageIds.incrementAndGet()).date(0)
                                .chat(Chat.builder().id(Long.parseLong(m.getChatId())).type("private").build()).build();
                    }
                    if (call instanceof EditMessageText e) {
                        checkHtml(e.getText());
                        checkButtons(e.getReplyMarkup());
                    }
                    sent.add(call);
                    return Boolean.TRUE;
                });
    }

    private static void checkHtml(String html) {
        final Deque<String> open = new ArrayDeque<>();
        final Matcher m = Pattern.compile("<(/?)([a-z-]+)[^>]*>").matcher(html);
        while (m.find()) {
            final String tag = m.group(2);
            assertTrue(ALLOWED_TAGS.contains(tag), "unsupported tag <" + tag + "> in: " + html);
            if (m.group(1).isEmpty()) {
                open.push(tag);
            } else {
                assertEquals(open.pop(), tag, "unbalanced tags in: " + html);
            }
        }
        assertTrue(open.isEmpty(), "unclosed tags in: " + html);
        assertFalse(html.replaceAll("<[^>]+>", "").replaceAll("&(amp|lt|gt|quot);", "").contains("<"), html);
    }

    private static void checkButtons(InlineKeyboardMarkup markup) {
        if (markup == null) {
            return;
        }
        markup.getKeyboard().forEach(row -> row.forEach(b -> {
            if (b.getCallbackData() != null) {
                assertTrue(b.getCallbackData().getBytes(StandardCharsets.UTF_8).length <= 64, b.getCallbackData());
            }
            assertTrue(b.getStyle() == null || Set.of("success", "primary", "danger").contains(b.getStyle()));
        }));
    }

    private static <T> List<T> all(Class<T> type) {
        return sent.stream().filter(type::isInstance).map(type::cast).toList();
    }

    private static <T> T only(Class<T> type) {
        final List<T> list = all(type);
        assertEquals(1, list.size(), "expected exactly one " + type.getSimpleName() + " but got " + sent);
        return list.getFirst();
    }

    private static <T> T last(Class<T> type) {
        return all(type).getLast();
    }

    private static List<AnswerCallbackQuery> answered() {
        return all(AnswerCallbackQuery.class);
    }

    private static AnswerCallbackQuery onlyAnswer() {
        return only(AnswerCallbackQuery.class);
    }

    private static List<InlineKeyboardButton> buttons(Object markup) {
        return markup instanceof InlineKeyboardMarkup k
                ? k.getKeyboard().stream().flatMap(List::stream).toList() : List.of();
    }

    private static List<String> callbackData(Object markup) {
        return buttons(markup).stream().map(InlineKeyboardButton::getCallbackData).filter(Objects::nonNull).toList();
    }

    private static List<String> urls(Object markup) {
        return buttons(markup).stream().map(InlineKeyboardButton::getUrl).filter(Objects::nonNull).toList();
    }

    private static List<String> buttonTexts(Object markup) {
        return buttons(markup).stream().map(InlineKeyboardButton::getText).toList();
    }

    private static String inviteCode(String text) {
        final Matcher m = Pattern.compile("\\?start=join_([A-Za-z0-9]+)").matcher(text);
        assertTrue(m.find(), "no invite link in: " + text);
        return m.group(1);
    }

    private static String spoiler(String text) {
        final Matcher m = Pattern.compile("<tg-spoiler>(.*?)</tg-spoiler>").matcher(text);
        assertTrue(m.find(), text);
        return m.group(1);
    }
}
