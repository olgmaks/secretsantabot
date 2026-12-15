package ua.bot.secretsaintnicholas.bot.telegram;

import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import ua.bot.secretsaintnicholas.models.SecretSantaEventModel;
import ua.bot.secretsaintnicholas.models.UserModel;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;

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
                Texts.name(UserModel.builder().id(1L).firstName("Марія").lastName("Петренко").username("maria").build()));
        assertEquals("Іван", Texts.name(UserModel.builder().id(2L).firstName("Іван").build()));
        assertEquals("@ghost", Texts.name(UserModel.builder().id(3L).username("ghost").build()));
        assertEquals("Учасник 4", Texts.name(UserModel.builder().id(4L).build()));
        assertEquals("&lt;script&gt;", Texts.name(UserModel.builder().id(5L).firstName("<script>").build()));
    }

    @Test
    void eventCardEscapesUserInputAndShowsInvite() {
        final UserModel admin = UserModel.builder().id(1L).firstName("Олег").build();
        final UserModel guest = UserModel.builder().id(2L).firstName("<i>Hacker</i>").build();
        final SecretSantaEventModel event = event("Офіс <2026>", admin, List.of(admin, guest));

        final String adminView = Texts.eventCard(event, 1L, "https://t.me/bot?start=join_X", null);
        assertTrue(adminView.contains("<b>Офіс &lt;2026&gt;</b>"));
        assertTrue(adminView.contains("&lt;i&gt;Hacker&lt;/i&gt;"));
        assertTrue(adminView.contains("👑 Олег"));
        assertTrue(adminView.contains("https://t.me/bot?start=join_X"));
        assertTrue(adminView.contains("2 учасники"));
        assertTrue(adminView.contains("проведіть жеребкування"));

        final String guestView = Texts.eventCard(event, 2L, "https://t.me/bot?start=join_X", null);
        assertTrue(guestView.contains("Чекаємо, поки організатор"));
    }

    @Test
    void longParticipantListCollapses() {
        final UserModel admin = UserModel.builder().id(0L).firstName("A").build();
        final List<UserModel> people = new ArrayList<>(List.of(admin));
        for (long i = 1; i <= 12; i++) {
            people.add(UserModel.builder().id(i).firstName("P" + i).build());
        }
        assertTrue(Texts.eventCard(event("Big", admin, people), 0L, "l", null).contains("<blockquote expandable>"));
        assertFalse(Texts.eventCard(event("Small", admin, people.subList(0, 3)), 0L, "l", null).contains("expandable"));
    }

    @Test
    void receiverIsHiddenUnderSpoiler() {
        final UserModel a = UserModel.builder().id(1L).firstName("Олег").build();
        final UserModel b = UserModel.builder().id(2L).firstName("Марія").build();
        final String text = Texts.yourReceiver(event("Офіс", a, List.of(a, b)), a, b);
        assertTrue(text.contains("<tg-spoiler>🎁 <b>Марія</b></tg-spoiler>"));
        assertTrue(text.startsWith("🎅 <b>Олег,"));
    }

    @Test
    void shareUrlIsEncoded() {
        final String url = Keyboards.shareUrl("https://t.me/bot?start=join_X", "Привіт & до зустрічі");
        assertEquals("https://t.me/share/url?url=https%3A%2F%2Ft.me%2Fbot%3Fstart%3Djoin_X"
                + "&text=%D0%9F%D1%80%D0%B8%D0%B2%D1%96%D1%82+%26+%D0%B4%D0%BE+%D0%B7%D1%83%D1%81%D1%82%D1%80%D1%96%D1%87%D1%96",
                url);
    }

    private static SecretSantaEventModel event(String title, UserModel admin, List<UserModel> participants) {
        final SecretSantaEventModel e = new SecretSantaEventModel();
        e.setId("CODE123456");
        e.setTitle(title);
        e.setAdmin(admin);
        e.setParticipants(participants);
        e.setParticipantIds(participants.stream().map(UserModel::getId).toList());
        e.setStatus(SecretSantaEventModel.STATUS_OPEN);
        e.setAssignments(Map.of());
        return e;
    }
}
