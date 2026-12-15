package ua.bot.secretsaintnicholas;

import com.google.cloud.firestore.Firestore;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIf;
import ua.bot.secretsaintnicholas.models.DrawResult;
import ua.bot.secretsaintnicholas.models.JoinResult;
import ua.bot.secretsaintnicholas.models.SecretSantaEventModel;
import ua.bot.secretsaintnicholas.models.UserModel;
import ua.bot.secretsaintnicholas.repositories.SecretSantaEventRepository;
import ua.bot.secretsaintnicholas.repositories.UserRepository;
import ua.bot.secretsaintnicholas.service.EventsService;
import ua.bot.secretsaintnicholas.service.UserService;

import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.*;

import static org.junit.jupiter.api.Assertions.*;

/**
 * Repository/service behaviour against Firestore, see {@link FirestoreTestSupport}.
 * <p>
 * Emulator: firebase emulators:exec --only firestore --project demo-santa "./mvnw test -Dtest='*IT'"
 * <br>
 * Real project: FIRESTORE_IT=true GOOGLE_APPLICATION_CREDENTIALS=key.json FIREBASE_DATABASE_ID=default ./mvnw test -Dtest='*IT'
 */
@EnabledIf("ua.bot.secretsaintnicholas.FirestoreTestSupport#enabled")
class FirestoreEmulatorIT {

    private static final String USERS = FirestoreTestSupport.collection("users");
    private static final String EVENTS = FirestoreTestSupport.collection("events");

    private static Firestore firestore;
    private static EventsService events;
    private static UserService users;

    @BeforeAll
    static void setUp() {
        firestore = FirestoreTestSupport.firestore();
        events = new EventsService(new SecretSantaEventRepository(firestore, EVENTS));
        users = new UserService(new UserRepository(firestore, USERS));
    }

    @AfterAll
    static void cleanUp() throws Exception {
        FirestoreTestSupport.deleteAll(firestore, List.of(USERS, EVENTS));
        firestore.close();
    }

    private static UserModel user(long id) {
        return users.welcomeUser(org.telegram.telegrambots.meta.api.objects.User.builder()
                .id(id).firstName("User" + id).isBot(false).build());
    }

    @Test
    void fullEventFlow() {
        final UserModel admin = user(1L);
        assertEquals(admin, user(1L), "welcomeUser should return the stored user");

        final SecretSantaEventModel created = events.createEvent("Офіс 2026 🎄", admin);
        final String code = created.getId();
        assertNotNull(code);
        assertTrue(code.matches("[A-Za-z0-9]{10}"), code);

        final SecretSantaEventModel stored = events.getEvent(code).orElseThrow();
        assertEquals("Офіс 2026 🎄", stored.getTitle());
        assertEquals(List.of(1L), stored.getParticipantIds());

        assertEquals(JoinResult.ALREADY_PARTICIPANT, events.joinUser(code, admin), "admin joined on create");
        assertEquals(JoinResult.JOINED, events.joinUser(code, user(2L)));
        assertEquals(JoinResult.JOINED, events.joinUser(code, user(3L)));
        assertEquals(JoinResult.ALREADY_PARTICIPANT, events.joinUser(code, user(2L)));
        assertEquals(JoinResult.NOT_FOUND, events.joinUser("missing0000", user(2L)));
        assertEquals(JoinResult.NOT_FOUND, events.joinUser("../bad/id", user(2L)), "invalid ids rejected");

        assertEquals(List.of(1L, 2L, 3L), events.getEvent(code).orElseThrow().getParticipantIds());
        assertEquals(1, events.eventsOf(3L).size(), "user 3 sees the event in 'my events'");
        assertTrue(events.eventsOf(99L).isEmpty());

        assertEquals(DrawResult.Status.NOT_ADMIN, events.draw(code, 2L).status());
        final DrawResult draw = events.draw(code, 1L);
        assertEquals(DrawResult.Status.DONE, draw.status());
        assertEquals(3, draw.pairs().size());
        assertEquals(DrawResult.Status.ALREADY_CLOSED, events.draw(code, 1L).status(), "no second draw");

        final SecretSantaEventModel closed = events.getEvent(code).orElseThrow();
        assertFalse(closed.isOpen());
        for (UserModel giver : closed.getParticipants()) {
            final UserModel receiver = closed.receiverOf(giver.getId()).orElseThrow();
            assertNotEquals(giver.getId(), receiver.getId());
            assertEquals(draw.pairs().get(giver).getId(), receiver.getId(), "stored assignment matches what was sent");
        }

        assertEquals(JoinResult.EVENT_CLOSED, events.joinUser(code, user(4L)));
        assertEquals(JoinResult.ALREADY_PARTICIPANT, events.joinUser(code, user(2L)), "old participant can still open it");
    }

    @Test
    void tooFewParticipantsCannotDraw() {
        final SecretSantaEventModel event = events.createEvent("Solo", user(50L));
        assertEquals(DrawResult.Status.TOO_FEW_PARTICIPANTS, events.draw(event.getId(), 50L).status());
        assertTrue(events.getEvent(event.getId()).orElseThrow().isOpen(), "event stays open");
    }

    @Test
    void concurrentJoinsAreNotLost() throws Exception {
        final String code = events.createEvent("Busy", user(100L)).getId();

        final int joiners = 10;
        final List<UserModel> people = new ArrayList<>();
        for (long id = 101; id < 101 + joiners; id++) {
            people.add(user(id));
        }
        final ExecutorService pool = Executors.newFixedThreadPool(joiners);
        try {
            final List<Future<JoinResult>> results = new ArrayList<>();
            for (UserModel p : people) {
                results.add(pool.submit(() -> events.joinUser(code, p)));
            }
            for (Future<JoinResult> r : results) {
                assertEquals(JoinResult.JOINED, r.get(60, TimeUnit.SECONDS));
            }
        } finally {
            pool.shutdownNow();
        }
        final SecretSantaEventModel event = events.getEvent(code).orElseThrow();
        assertEquals(joiners + 1, event.getParticipants().size());
        assertEquals(joiners + 1, event.getParticipantIds().size());
    }
}
