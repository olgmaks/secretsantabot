package ua.bot.secretsaintnicholas;

import com.google.cloud.firestore.Firestore;
import com.google.cloud.firestore.FirestoreOptions;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIfEnvironmentVariable;
import ua.bot.secretsaintnicholas.models.SecretSantaEventModel;
import ua.bot.secretsaintnicholas.models.UserModel;
import ua.bot.secretsaintnicholas.repositories.SecretSantaEventRepository;
import ua.bot.secretsaintnicholas.repositories.UserRepository;
import ua.bot.secretsaintnicholas.service.EventsService;
import ua.bot.secretsaintnicholas.service.UserService;

import java.util.Map;
import java.util.UUID;

import static org.junit.jupiter.api.Assertions.*;

/**
 * Runs against the Firestore emulator:
 * firebase emulators:exec --only firestore --project demo-santa "./mvnw test -Dtest=FirestoreEmulatorIT"
 */
@EnabledIfEnvironmentVariable(named = "FIRESTORE_EMULATOR_HOST", matches = ".+")
class FirestoreEmulatorIT {

    private static EventsService events;
    private static UserService users;

    @BeforeAll
    static void setUp() {
        Firestore firestore = FirestoreOptions.getDefaultInstance().toBuilder()
                .setProjectId("demo-santa").build().getService();
        events = new EventsService(new SecretSantaEventRepository(firestore));
        users = new UserService(new UserRepository(firestore));
    }

    private static UserModel user(long id) {
        return users.welcomeUser(org.telegram.telegrambots.meta.api.objects.User.builder()
                .id(id).firstName("User" + id).isBot(false).build());
    }

    @Test
    void fullEventFlow() {
        String name = "event-" + UUID.randomUUID();
        UserModel admin = user(1L);
        assertEquals(admin, user(1L), "welcomeUser should return the stored user");

        assertFalse(events.isEventAlreadyExists(name));
        events.createEvent(name, admin);
        events.joinUser(name, admin);
        assertTrue(events.isEventAlreadyExists(name));

        UserModel u2 = user(2L);
        UserModel u3 = user(3L);
        assertFalse(events.isAlreadyParticipant(name, u2));
        events.joinUser(name, u2);
        events.joinUser(name, u3);
        assertTrue(events.isAlreadyParticipant(name, u2));

        SecretSantaEventModel event = events.getEvent(name);
        assertEquals(name, event.getId());
        assertEquals(admin.getId(), event.getAdmin().getId());
        assertEquals(3, event.getParticipants().size());
        assertEquals(SecretSantaEventModel.STATUS_OPEN, event.getStatus());

        Map<UserModel, UserModel> pairs = events.processEvent(name);
        assertEquals(3, pairs.size());
        pairs.forEach((g, r) -> assertNotEquals(g.getId(), r.getId()));

        events.closeEvent(name);
        assertEquals(SecretSantaEventModel.STATUS_CLOSED, events.getEvent(name).getStatus());
    }
}
