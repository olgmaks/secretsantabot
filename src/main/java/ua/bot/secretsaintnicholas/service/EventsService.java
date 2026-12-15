package ua.bot.secretsaintnicholas.service;

import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import ua.bot.secretsaintnicholas.models.DrawResult;
import ua.bot.secretsaintnicholas.models.JoinResult;
import ua.bot.secretsaintnicholas.models.SecretSantaEventModel;
import ua.bot.secretsaintnicholas.models.UserModel;
import ua.bot.secretsaintnicholas.repositories.SecretSantaEventRepository;

import java.security.SecureRandom;
import java.util.*;

@Service
@Slf4j
@RequiredArgsConstructor
public class EventsService {

    public static final int MAX_TITLE_LENGTH = 60;
    public static final int MIN_PARTICIPANTS = 2;

    private static final Random RANDOM = new SecureRandom();
    private static final String CODE_ALPHABET = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789";
    private static final int CODE_LENGTH = 10;

    private final SecretSantaEventRepository secretSantaEventRepository;

    public Optional<SecretSantaEventModel> getEvent(String id) {
        return secretSantaEventRepository.findById(id);
    }

    public List<SecretSantaEventModel> eventsOf(Long userId) {
        return secretSantaEventRepository.findByParticipant(userId, 20);
    }

    /**
     * Creates an open event with the admin as its first participant and a fresh invite code.
     */
    public SecretSantaEventModel createEvent(String title, UserModel admin) {
        final SecretSantaEventModel model = new SecretSantaEventModel();
        model.setTitle(title);
        model.setAdmin(admin);
        model.setParticipants(new ArrayList<>(List.of(admin)));
        model.setParticipantIds(new ArrayList<>(List.of(admin.getId())));
        model.setStatus(SecretSantaEventModel.STATUS_OPEN);
        model.setCreatedAt(System.currentTimeMillis());
        for (int attempt = 0; attempt < 5; attempt++) {
            if (secretSantaEventRepository.create(newCode(), model)) {
                return model;
            }
        }
        throw new IllegalStateException("Could not generate a unique event code");
    }

    public JoinResult joinUser(String eventId, UserModel user) {
        return secretSantaEventRepository.addParticipant(eventId, user);
    }

    public DrawResult draw(String eventId, Long adminId) {
        return secretSantaEventRepository.drawAndClose(eventId, adminId, EventsService::assignPairs);
    }

    /**
     * Normalizes a user-typed event title.
     *
     * @return the cleaned title, or empty if it is blank or too long
     */
    public static Optional<String> normalizeTitle(String raw) {
        if (raw == null) {
            return Optional.empty();
        }
        final String title = raw.strip().replaceAll("\\s+", " ");
        if (title.isEmpty() || title.length() > MAX_TITLE_LENGTH || title.startsWith("/")) {
            return Optional.empty();
        }
        return Optional.of(title);
    }

    /**
     * Assigns every participant exactly one receiver: shuffle, then each person gives
     * to the next one in the list and the last gives to the first. Always terminates,
     * nobody draws themselves, and everyone receives exactly one gift.
     *
     * @return gifter -> receiver in shuffled order, empty if there are too few participants
     */
    public static Map<UserModel, UserModel> assignPairs(List<UserModel> participants) {
        if (participants == null || participants.size() < MIN_PARTICIPANTS) {
            return Collections.emptyMap();
        }
        final List<UserModel> shuffled = new ArrayList<>(participants);
        Collections.shuffle(shuffled, RANDOM);
        final Map<UserModel, UserModel> pairs = new LinkedHashMap<>();
        for (int i = 0; i < shuffled.size(); i++) {
            pairs.put(shuffled.get(i), shuffled.get((i + 1) % shuffled.size()));
        }
        return pairs;
    }

    /** 10 chars from an alphabet without look-alikes (0/O, 1/l/I): ~58 bits of entropy, safe for deep links. */
    static String newCode() {
        final StringBuilder sb = new StringBuilder(CODE_LENGTH);
        for (int i = 0; i < CODE_LENGTH; i++) {
            sb.append(CODE_ALPHABET.charAt(RANDOM.nextInt(CODE_ALPHABET.length())));
        }
        return sb.toString();
    }
}
