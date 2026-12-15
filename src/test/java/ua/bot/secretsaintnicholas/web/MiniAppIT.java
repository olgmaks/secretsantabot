package ua.bot.secretsaintnicholas.web;

import com.google.cloud.firestore.Firestore;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIf;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Primary;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.telegram.telegrambots.meta.api.interfaces.Validable;
import org.telegram.telegrambots.meta.api.methods.GetMe;
import org.telegram.telegrambots.meta.api.methods.send.SendMessage;
import org.telegram.telegrambots.meta.api.objects.User;
import org.telegram.telegrambots.meta.api.objects.chat.Chat;
import org.telegram.telegrambots.meta.api.objects.message.Message;
import org.telegram.telegrambots.meta.api.objects.replykeyboard.InlineKeyboardMarkup;
import org.telegram.telegrambots.meta.api.objects.replykeyboard.buttons.InlineKeyboardButton;
import org.telegram.telegrambots.meta.exceptions.TelegramApiRequestException;
import org.telegram.telegrambots.meta.generics.TelegramClient;
import ua.bot.secretsaintnicholas.FirestoreTestSupport;

import java.lang.reflect.Proxy;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

import static org.junit.jupiter.api.Assertions.*;

/**
 * The whole app (Tomcat, Thymeleaf, initData auth, Firestore, chat log) driven like Telegram would:
 * users with properly signed initData use the Mini App, and every chat message the bot sends is recorded.
 * Uses throwaway Firestore collections, see {@link FirestoreTestSupport}.
 */
@EnabledIf("ua.bot.secretsaintnicholas.FirestoreTestSupport#enabled")
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT, properties = {
        "telegram.bot.api.token=" + MiniAppIT.TOKEN,
        "telegram.bot.api.username=SecretSaintNicholasBot",
        "telegram.bot.enabled=false",
        "telegram.bot.creator-id=0",
        "app.public-url=https://santa.test"})
class MiniAppIT {

    static final String TOKEN = "123456:TEST-token_for-it";
    private static final String USERS = FirestoreTestSupport.collection("users");
    private static final String EVENTS = FirestoreTestSupport.collection("events");
    private static final Set<String> ALLOWED_TAGS = Set.of("b", "i", "a", "code", "tg-spoiler", "blockquote");

    static final List<SendMessage> sent = new CopyOnWriteArrayList<>();
    static final List<SendMessage> undelivered = new CopyOnWriteArrayList<>();
    static final Set<Long> blocked = Collections.synchronizedSet(new HashSet<>());

    private static final long OLENA = 2001, MARIA = 2002, IVAN = 2003, LATE = 2004, STRANGER = 2005;

    @DynamicPropertySource
    static void firestore(DynamicPropertyRegistry registry) {
        registry.add("app.firestore.users-collection", () -> USERS);
        registry.add("app.firestore.events-collection", () -> EVENTS);
        registry.add("firebase.database-id", () -> System.getenv().getOrDefault("FIREBASE_DATABASE_ID", "default"));
        if (System.getenv("FIRESTORE_EMULATOR_HOST") != null) {
            registry.add("firebase.project-id", () -> "demo-santa");
        }
    }

    @TestConfiguration
    static class FakeTelegram {
        /** Validates each call like the real client, checks the HTML, records it. */
        @Bean
        @Primary
        TelegramClient fakeTelegramClient() {
            return (TelegramClient) Proxy.newProxyInstance(TelegramClient.class.getClassLoader(),
                    new Class<?>[]{TelegramClient.class}, (proxy, method, args) -> {
                        if (method.getName().equals("execute") && args[0] instanceof GetMe) {
                            final User me = User.builder().id(1L).firstName("Santa").isBot(true).build();
                            me.setHasMainWebApp(true);
                            return me;
                        }
                        if (!method.getName().equals("execute") || !(args[0] instanceof SendMessage m)) {
                            throw new UnsupportedOperationException(method.getName() + " " + Arrays.toString(args));
                        }
                        ((Validable) m).validate();
                        checkHtml(m.getText());
                        final long chatId = Long.parseLong(m.getChatId());
                        if (blocked.contains(chatId)) {
                            undelivered.add(m);
                            throw new TelegramApiRequestException("Forbidden: bot was blocked by the user");
                        }
                        sent.add(m);
                        return Message.builder().messageId(sent.size()).date(0)
                                .chat(Chat.builder().id(chatId).type("private").build()).build();
                    });
        }
    }

    @LocalServerPort
    int port;

    @Autowired
    Firestore firestore;

    private static Firestore cleanupFirestore;
    private final HttpClient http = HttpClient.newHttpClient();

    @BeforeEach
    void reset() {
        cleanupFirestore = firestore;
        sent.clear();
        undelivered.clear();
        blocked.clear();
    }

    @AfterAll
    static void cleanUp() throws Exception {
        if (cleanupFirestore != null) {
            FirestoreTestSupport.deleteAll(cleanupFirestore, List.of(USERS, EVENTS));
        }
    }

    @Test
    void shellAndAuth() throws Exception {
        final HttpResponse<String> shell = raw("GET", "/app", null, null);
        assertEquals(200, shell.statusCode());
        assertTrue(shell.body().contains("telegram-web-app.js"));
        assertTrue(shell.body().contains("/js/app.js"));
        assertTrue(shell.body().contains("https://t.me/SecretSaintNicholasBot"), "fallback link outside Telegram");
        for (String path : List.of("/", "/app/", "/app?event=X", "/?tgWebAppStartParam=X")) {
            final HttpResponse<String> alt = raw("GET", path, null, null);
            assertEquals(200, alt.statusCode(), path);
            assertTrue(alt.body().contains("telegram-web-app.js"), path + " serves the app");
        }
        assertEquals(200, raw("GET", "/js/app.js", null, null).statusCode());
        assertEquals(200, raw("GET", "/css/app.css", null, null).statusCode());

        assertEquals(401, raw("GET", "/app/ui/home", null, null).statusCode(), "no initData");
        assertEquals(401, raw("GET", "/app/ui/home", "auth_date=1&user=%7B%22id%22%3A1%7D&hash=00", null).statusCode(), "forged");
        final String otherBot = TestInitData.sign("999:other-bot", OLENA, "Олена");
        assertEquals(401, raw("GET", "/app/ui/home", otherBot, null).statusCode(), "signed for another bot");
        final String expired = TestInitData.sign(TOKEN, OLENA, "Олена", null, true, null,
                System.currentTimeMillis() / 1000 - 3 * 24 * 3600);
        assertEquals(401, raw("GET", "/app/ui/home", expired, null).statusCode(), "expired");
    }

    @Test
    void wholeSecretSanta() throws Exception {
        // Olena opens the app: empty home with "Create" as the main button
        String html = get(OLENA, "Олена", "/app/ui/home");
        assertScreen(html);
        assertTrue(html.contains("Привіт, Олена!"));
        assertEquals("get:/app/ui/new", attr(html, "data-main-action"));
        assertTrue(html.contains("step-num"), "how-it-works steps on empty home");

        html = get(OLENA, "Олена", "/app/ui/new");
        assertEquals("submit:create-form", attr(html, "data-main-action"));
        assertEquals("/app/ui/home", attr(html, "data-back"));

        // Invalid then valid title
        html = post(OLENA, "Олена", "/app/ui/events", "title=" + enc("   "));
        assertTrue(html.contains("Назва має бути"));
        html = post(OLENA, "Олена", "/app/ui/events", "title=" + enc("  Офіс   <2026> 🎄 "));
        assertScreen(html);
        assertTrue(html.contains("<h1>Офіс &lt;2026&gt; 🎄</h1>"), "title normalized and escaped");
        assertTrue(html.contains("Подію створено"));
        final String code = match(html, "https://t\\.me/SecretSaintNicholasBot\\?startapp=([A-Za-z0-9]+)");
        assertNull(attr(html, "data-main-action"), "no draw with a single participant");
        assertTrue(html.contains("Запросіть хоча б ще одного учасника"));
        assertTrue(html.contains("data-share=\"https://t.me/share/url?url="));

        // ...and the chat log got it, with a button back into the app
        // ...and the chat log got it: compact, no buttons, the event name links into the app
        final String eventLink = "<a href=\"https://t.me/SecretSaintNicholasBot?startapp=" + code + "\">«Офіс &lt;2026&gt; 🎄»</a>";
        SendMessage log = onlyMessageTo(OLENA);
        assertTrue(log.getText().contains("Подію " + eventLink + " створено"), log.getText());
        assertTrue(log.getText().contains("Надішліть друзям посилання-запрошення:\nhttps://t.me/SecretSaintNicholasBot?startapp=" + code));
        assertNull(log.getReplyMarkup(), "log messages have no buttons");

        // Maria opens the invite: join screen
        sent.clear();
        html = get(MARIA, "Марія", "/app/ui/events/" + code);
        assertScreen(html);
        assertTrue(html.contains("Вас запрошено"));
        assertTrue(html.contains("Вже 1 учасник"));
        assertEquals("post:/app/ui/events/" + code + "/join", attr(html, "data-main-action"));
        assertEquals("true", attr(html, "data-main-write-access"));

        html = post(MARIA, "Марія", "/app/ui/events/" + code + "/join", "");
        assertTrue(html.contains("Ви в грі"));
        assertEquals("success", attr(html, "data-haptic"));
        assertTrue(html.contains("Чекаємо, поки організатор"));
        assertNull(attr(html, "data-main-action"), "guests have no draw button");
        assertTrue(onlyMessageTo(MARIA).getText().contains("Ви приєдналися до <b>" + eventLink + "</b>"));
        assertTrue(onlyMessageTo(OLENA).getText().contains("Новий учасник у <b>" + eventLink + "</b>: Марія"));
        assertTrue(sent.stream().allMatch(m -> m.getReplyMarkup() == null), "no buttons in the log");

        // Joining twice changes nothing
        sent.clear();
        html = post(MARIA, "Марія", "/app/ui/events/" + code + "/join", "");
        assertFalse(html.contains("Ви в грі"));
        assertTrue(sent.isEmpty());

        post(IVAN, "Іван", "/app/ui/events/" + code + "/join", "");

        // Organiser now sees the draw as the main button, with a confirmation
        html = get(OLENA, "Олена", "/app/ui/events/" + code);
        assertEquals("post:/app/ui/events/" + code + "/draw", attr(html, "data-main-action"));
        assertTrue(attr(html, "data-main-confirm").contains("3 учасники"));
        assertTrue(html.contains("Учасники · 3"));

        // Maria cannot draw; a stranger cannot see a receiver
        sent.clear();
        html = post(MARIA, "Марія", "/app/ui/events/" + code + "/draw", "");
        assertTrue(html.contains("лише організатор"));
        assertTrue(sent.isEmpty());
        assertTrue(get(STRANGER, "Чужий", "/app/ui/events/" + code + "/receiver").contains("Подію не знайдено"));

        // Ivan has blocked the bot; Olena draws
        blocked.add(IVAN);
        html = post(OLENA, "Олена", "/app/ui/events/" + code + "/draw", "");
        assertTrue(html.contains("Надіслано 2 з 3"), html);
        assertTrue(html.contains("Не вдалося написати: Іван"));
        assertEquals("get:/app/ui/events/" + code + "/receiver", attr(html, "data-main-action"));

        final Map<Long, String> secret = new HashMap<>();
        for (SendMessage m : concat(sent, undelivered)) {
            if (m.getText().contains("<tg-spoiler>")) {
                secret.put(Long.parseLong(m.getChatId()), match(m.getText(), "<tg-spoiler>🎁 <b>(.*?)</b></tg-spoiler>"));
            }
        }
        assertEquals(Set.of(OLENA, MARIA, IVAN), secret.keySet(), "a secret for everyone, including blocked Ivan");
        assertEquals(3, new HashSet<>(secret.values()).size(), "everyone has a different receiver");
        assertTrue(sent.stream().anyMatch(m -> m.getChatId().equals(String.valueOf(OLENA))
                && m.getText().contains("Надіслано 2 з 3")), "organiser gets a summary in chat");
        assertTrue(sent.stream().allMatch(m -> m.getReplyMarkup() == null && m.getText().contains(eventLink)),
                "draw messages: no buttons, linked event name");

        // Double draw does nothing
        sent.clear();
        html = post(OLENA, "Олена", "/app/ui/events/" + code + "/draw", "");
        assertTrue(html.contains("вже проведено"));
        assertTrue(sent.isEmpty());

        // Ivan sees his receiver in the app: same as the draw assigned
        html = get(IVAN, "Іван", "/app/ui/events/" + code + "/receiver");
        assertScreen(html);
        assertEquals(secret.get(IVAN), match(html, "<span class=\"reveal-name\">(.*?)</span>"));
        assertEquals("/app/ui/events/" + code, attr(html, "data-back"));

        // Late joiner: closed
        assertTrue(get(LATE, "Запізнюк", "/app/ui/events/" + code).contains("Реєстрацію закрито"));
        assertTrue(post(LATE, "Запізнюк", "/app/ui/events/" + code + "/join", "").contains("Реєстрацію закрито"));

        // Home lists the event
        html = get(MARIA, "Марія", "/app/ui/home");
        assertTrue(html.contains("Офіс &lt;2026&gt; 🎄"));
        assertTrue(html.contains("Проведено"));
        assertTrue(html.contains("data-get=\"/app/ui/events/" + code + "\""));

        // Unknown event
        assertTrue(get(MARIA, "Марія", "/app/ui/events/NOPE000000").contains("Подію не знайдено"));
        assertEquals(400, raw("GET", "/app/ui/events/..%2Fusers", TestInitData.sign(TOKEN, MARIA, "Марія"), null)
                .statusCode(), "encoded path traversal rejected by Tomcat");
        assertTrue(get(MARIA, "Марія", "/app/ui/events/a.b").contains("Подію не знайдено"), "invalid id characters");
    }

    @Test
    void webhook() throws Exception {
        final String secret = WebhookController.webhookSecret(TOKEN);
        final String start = update(MARIA, "private", "/start");
        assertEquals(403, webhook(null, start).statusCode());
        assertEquals(403, webhook("wrong", start).statusCode());
        assertTrue(sent.isEmpty());

        assertEquals(200, webhook(secret, start).statusCode());
        SendMessage welcome = onlyMessageTo(MARIA);
        assertTrue(welcome.getText().contains("Таємний Миколай"));
        assertEquals("https://santa.test/app", webAppUrl(welcome));

        // Unknown code: plain welcome
        sent.clear();
        assertEquals(200, webhook(secret, update(MARIA, "private", "/start ABCDEF1234")).statusCode());
        assertEquals("https://santa.test/app", webAppUrl(onlyMessageTo(MARIA)));

        // Invite through the chat (t.me/<bot>?start=<code>): the invitation, with a button to join in the app
        final String html = post(OLENA, "Олена", "/app/ui/events", "title=" + enc("Родина"));
        final String code = match(html, "startapp=([A-Za-z0-9]+)");
        sent.clear();
        assertEquals(200, webhook(secret, update(MARIA, "private", "/start " + code)).statusCode());
        final SendMessage invitation = onlyMessageTo(MARIA);
        assertTrue(invitation.getText().contains("Вас запрошено на Таємного Миколая «Родина»"));
        assertTrue(invitation.getText().contains("Організатор: Олена"));
        assertEquals("https://santa.test/app?event=" + code, webAppUrl(invitation));
        assertEquals("🎁 Приєднатися", ((InlineKeyboardMarkup) invitation.getReplyMarkup()).getKeyboard().getFirst().getFirst().getText());

        sent.clear();
        assertEquals(200, webhook(secret, update(-700, "group", "/start")).statusCode());
        assertTrue(onlyMessageTo(-700).getText().contains("особистих повідомленнях"));

        sent.clear();
        assertEquals(200, webhook(secret, "{\"update_id\": 1, \"something_new\": {}}").statusCode(), "unknown update ignored");
        assertEquals(200, webhook(secret, "not json").statusCode(), "broken update acknowledged");
        assertTrue(sent.isEmpty());
    }

    // ------------------------------------------------------------------ helpers

    private String get(long userId, String name, String path) throws Exception {
        final HttpResponse<String> r = raw("GET", path, TestInitData.sign(TOKEN, userId, name), null);
        assertEquals(200, r.statusCode(), path + " -> " + r.body());
        return r.body();
    }

    private String post(long userId, String name, String path, String form) throws Exception {
        final HttpResponse<String> r = raw("POST", path, TestInitData.sign(TOKEN, userId, name), form);
        assertEquals(200, r.statusCode(), path + " -> " + r.body());
        return r.body();
    }

    private HttpResponse<String> raw(String method, String path, String initData, String form) throws Exception {
        final HttpRequest.Builder b = HttpRequest.newBuilder(URI.create("http://localhost:" + port + path));
        if (initData != null) {
            b.header(InitDataInterceptor.HEADER, initData);
        }
        if (form != null) {
            b.header("Content-Type", "application/x-www-form-urlencoded").method(method, HttpRequest.BodyPublishers.ofString(form));
        } else {
            b.method(method, HttpRequest.BodyPublishers.noBody());
        }
        return http.send(b.build(), HttpResponse.BodyHandlers.ofString());
    }

    private HttpResponse<String> webhook(String secret, String json) throws Exception {
        final HttpRequest.Builder b = HttpRequest.newBuilder(URI.create("http://localhost:" + port + WebhookController.PATH))
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(json));
        if (secret != null) {
            b.header(WebhookController.SECRET_HEADER, secret);
        }
        return http.send(b.build(), HttpResponse.BodyHandlers.ofString());
    }

    private static String update(long chatId, String chatType, String text) {
        return """
                {"update_id": 1, "message": {"message_id": 1, "date": 1765800000, "text": "%s",
                 "from": {"id": %d, "is_bot": false, "first_name": "Марія"},
                 "chat": {"id": %d, "type": "%s"}}}""".formatted(text, Math.abs(chatId), chatId, chatType);
    }

    private static void assertScreen(String html) {
        assertTrue(html.stripLeading().startsWith("<section class=\"screen\""), html);
        assertFalse(html.contains("th:"), "unprocessed Thymeleaf attribute");
        assertFalse(html.contains("${"), "unprocessed expression");
    }

    private static String attr(String html, String name) {
        final Matcher m = Pattern.compile(name + "=\"([^\"]*)\"").matcher(html);
        return m.find() ? m.group(1).replace("&#39;", "'").replace("&quot;", "\"").replace("&amp;", "&") : null;
    }

    private static String match(String text, String regex) {
        final Matcher m = Pattern.compile(regex).matcher(text);
        assertTrue(m.find(), "no " + regex + " in: " + text);
        return m.group(1);
    }

    private static SendMessage onlyMessageTo(long chatId) {
        final List<SendMessage> list = sent.stream().filter(m -> m.getChatId().equals(String.valueOf(chatId))).toList();
        assertEquals(1, list.size(), "messages to " + chatId + ": " + sent);
        return list.getFirst();
    }

    private static String webAppUrl(SendMessage m) {
        final InlineKeyboardButton button = ((InlineKeyboardMarkup) m.getReplyMarkup()).getKeyboard().getFirst().getFirst();
        assertNotNull(button.getWebApp(), "button opens the Mini App");
        return button.getWebApp().getUrl();
    }

    private static String enc(String s) {
        return URLEncoder.encode(s, StandardCharsets.UTF_8);
    }

    private static List<SendMessage> concat(List<SendMessage> a, List<SendMessage> b) {
        final List<SendMessage> all = new ArrayList<>(a);
        all.addAll(b);
        return all;
    }

    static void checkHtml(String html) {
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
    }
}
