package ua.bot.secretsaintnicholas.bot.telegram;

import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import ua.bot.secretsaintnicholas.models.SecretSantaEventModel;
import ua.bot.secretsaintnicholas.models.UserModel;

import java.util.List;

import static org.junit.jupiter.api.Assertions.*;

class TextsTest {

    @ParameterizedTest
    @CsvSource({
            "0, 0 учасників", "1, 1 учасник", "2, 2 учасники", "4, 4 учасники", "5, 5 учасників",
            "11, 11 учасників", "12, 12 учасників", "14, 14 учасників", "21, 21 учасник",
            "22, 22 учасники", "25, 25 учасників", "101, 101 учасник", "111, 111 учасників"})
    void ukrainianPlurals(int n, String expected) {
        assertEquals(expected, Texts.participants(n));
    }

    @Test
    void escapesHtml() {
        assertEquals("&lt;b&gt;Tom &amp; &quot;Jerry&quot;&lt;/b&gt;", Texts.esc("<b>Tom & \"Jerry\"</b>"));
        assertEquals("", Texts.esc(null));
    }

    @Test
    void displayNames() {
        assertEquals("Марія Петренко (@maria)",
                Texts.plainName(UserModel.builder().id(1L).firstName("Марія").lastName("Петренко").username("maria").build()));
        assertEquals("Іван", Texts.plainName(UserModel.builder().id(2L).firstName("Іван").build()));
        assertEquals("@ghost", Texts.plainName(UserModel.builder().id(3L).username("ghost").build()));
        assertEquals("Учасник 4", Texts.plainName(UserModel.builder().id(4L).build()));
        assertEquals("&lt;script&gt;", Texts.name(UserModel.builder().id(5L).firstName("<script>").build()));
    }

    @Test
    void initials() {
        assertEquals("М", Texts.initial(UserModel.builder().id(1L).firstName("марія").build()));
        assertEquals("G", Texts.initial(UserModel.builder().id(2L).username("ghost").build()));
        assertEquals("🎅", Texts.initial(UserModel.builder().id(3L).firstName("🎅 Санта").build()), "emoji kept whole");
    }

    @Test
    void chatLogEscapesUserInput() {
        final UserModel admin = UserModel.builder().id(1L).firstName("Олена").build();
        final UserModel guest = UserModel.builder().id(2L).firstName("<i>Hacker</i>").build();
        final SecretSantaEventModel event = event("Офіс <2026>", admin, List.of(admin, guest));

        assertTrue(Texts.eventCreated(event, "https://t.me/bot?startapp=X").contains("«Офіс &lt;2026&gt;»"));
        assertTrue(Texts.newParticipant(event, guest).contains("&lt;i&gt;Hacker&lt;/i&gt;"));
        assertTrue(Texts.newParticipant(event, guest).contains("2 учасники"));
    }

    @Test
    void receiverIsHiddenUnderSpoiler() {
        final UserModel a = UserModel.builder().id(1L).firstName("Олена").build();
        final UserModel b = UserModel.builder().id(2L).firstName("Марія").build();
        final String text = Texts.yourReceiver(event("Офіс", a, List.of(a, b)), a, b);
        assertTrue(text.contains("<tg-spoiler>🎁 <b>Марія</b></tg-spoiler>"));
        assertTrue(text.startsWith("🎅 <b>Олена,"));
    }

    @Test
    void drawSummaryListsUndelivered() {
        final UserModel a = UserModel.builder().id(1L).firstName("Олена").build();
        final UserModel b = UserModel.builder().id(2L).firstName("Іван").username("ivan").build();
        final SecretSantaEventModel event = event("Офіс", a, List.of(a, b));
        assertFalse(Texts.drawSummary(event, 2, List.of()).contains("⚠️"));
        assertTrue(Texts.drawSummary(event, 1, List.of(b)).contains("Не вдалося написати: Іван (@ivan)"));
    }

    @Test
    void links() {
        final AppLinks links = new AppLinks("https://santa.example.com/", "SantaBot", true);
        assertTrue(links.miniAppEnabled());
        assertEquals("https://santa.example.com/app", links.app());
        assertEquals("https://santa.example.com/app?event=ABC", links.appEvent("ABC"));
        assertEquals("https://t.me/SantaBot?startapp=ABC", links.invite("ABC"), "opens the app directly");
        assertEquals("https://t.me/SantaBot?start=ABC",
                new AppLinks("https://santa.example.com", "SantaBot", false).invite("ABC"),
                "without a Main Mini App the link goes through the chat");
        assertFalse(new AppLinks("", "SantaBot", true).miniAppEnabled());
        assertFalse(new AppLinks("http://localhost:8080", "SantaBot", true).miniAppEnabled(), "Telegram needs HTTPS");

        assertEquals("https://t.me/share/url?url=https%3A%2F%2Ft.me%2Fbot%3Fstartapp%3DX"
                        + "&text=%D0%9F%D1%80%D0%B8%D0%B2%D1%96%D1%82+%26+%D0%B4%D0%BE+%D0%B7%D1%83%D1%81%D1%82%D1%80%D1%96%D1%87%D1%96",
                AppLinks.share("https://t.me/bot?startapp=X", "Привіт & до зустрічі"));
    }

    private static SecretSantaEventModel event(String title, UserModel admin, List<UserModel> participants) {
        final SecretSantaEventModel e = new SecretSantaEventModel();
        e.setId("CODE123456");
        e.setTitle(title);
        e.setAdmin(admin);
        e.setParticipants(participants);
        e.setParticipantIds(participants.stream().map(UserModel::getId).toList());
        e.setStatus(SecretSantaEventModel.STATUS_OPEN);
        return e;
    }
}
