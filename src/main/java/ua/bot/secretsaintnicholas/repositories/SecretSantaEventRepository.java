package ua.bot.secretsaintnicholas.repositories;

import com.google.api.gax.rpc.ApiException;
import com.google.api.gax.rpc.StatusCode;
import com.google.cloud.firestore.CollectionReference;
import com.google.cloud.firestore.DocumentReference;
import com.google.cloud.firestore.DocumentSnapshot;
import com.google.cloud.firestore.Firestore;
import com.google.cloud.firestore.FirestoreException;
import io.grpc.Status;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Repository;
import ua.bot.secretsaintnicholas.models.DrawResult;
import ua.bot.secretsaintnicholas.models.JoinResult;
import ua.bot.secretsaintnicholas.models.SecretSantaEventModel;
import ua.bot.secretsaintnicholas.models.UserModel;

import java.util.*;
import java.util.function.Function;

import static ua.bot.secretsaintnicholas.repositories.FirestoreUtils.await;

/**
 * Events live in the "events" collection, keyed by their invite code.
 * All read-modify-write operations run in transactions, so concurrent
 * joins / draws cannot overwrite each other.
 */
@Repository
public class SecretSantaEventRepository {

    static final String COLLECTION = "events";

    private final Firestore firestore;
    private final CollectionReference events;

    @Autowired
    public SecretSantaEventRepository(Firestore firestore,
                  @Value("${app.firestore.events-collection:" + COLLECTION + "}") String collection) {
        this.firestore = firestore;
        this.events = firestore.collection(collection);
    }

    public Optional<SecretSantaEventModel> findById(String id) {
        if (!isValidId(id)) {
            return Optional.empty();
        }
        final DocumentSnapshot snapshot = await(events.document(id).get());
        return snapshot.exists() ? Optional.ofNullable(snapshot.toObject(SecretSantaEventModel.class)) : Optional.empty();
    }

    /** Events the user takes part in, newest first. */
    public List<SecretSantaEventModel> findByParticipant(Long userId, int limit) {
        final List<SecretSantaEventModel> result = new ArrayList<>(
                await(events.whereArrayContains("participantIds", userId).get())
                        .toObjects(SecretSantaEventModel.class));
        result.sort(Comparator.comparing(SecretSantaEventModel::getCreatedAt,
                Comparator.nullsLast(Comparator.reverseOrder())));
        return result.size() > limit ? result.subList(0, limit) : result;
    }

    /**
     * Creates the event under {@code id} atomically.
     *
     * @return false if an event with this id already exists
     */
    public boolean create(String id, SecretSantaEventModel model) {
        try {
            await(events.document(id).create(model));
            model.setId(id);
            return true;
        } catch (IllegalStateException e) {
            if (isAlreadyExists(e.getCause())) {
                return false;
            }
            throw e;
        }
    }

    public JoinResult addParticipant(String id, UserModel user) {
        if (!isValidId(id)) {
            return JoinResult.NOT_FOUND;
        }
        final DocumentReference ref = events.document(id);
        return await(firestore.runTransaction(tx -> {
            final DocumentSnapshot snapshot = tx.get(ref).get();
            if (!snapshot.exists()) {
                return JoinResult.NOT_FOUND;
            }
            final SecretSantaEventModel event = snapshot.toObject(SecretSantaEventModel.class);
            if (event.hasParticipant(user.getId())) {
                return JoinResult.ALREADY_PARTICIPANT;
            }
            if (!event.isOpen()) {
                return JoinResult.EVENT_CLOSED;
            }
            final List<UserModel> participants = new ArrayList<>(
                    Objects.requireNonNullElse(event.getParticipants(), List.of()));
            participants.add(user);
            final List<Long> ids = participants.stream().map(UserModel::getId).toList();
            tx.update(ref, Map.of("participants", participants, "participantIds", ids));
            return JoinResult.JOINED;
        }));
    }

    /**
     * Atomically checks the event can be drawn, assigns pairs from the current participant list,
     * stores the assignments and closes the event, so a double tap cannot produce two draws.
     */
    public DrawResult drawAndClose(String id, Long adminId,
                                   Function<List<UserModel>, Map<UserModel, UserModel>> assigner) {
        if (!isValidId(id)) {
            return DrawResult.of(DrawResult.Status.NOT_FOUND);
        }
        final DocumentReference ref = events.document(id);
        return await(firestore.runTransaction(tx -> {
            final DocumentSnapshot snapshot = tx.get(ref).get();
            if (!snapshot.exists()) {
                return DrawResult.of(DrawResult.Status.NOT_FOUND);
            }
            final SecretSantaEventModel event = snapshot.toObject(SecretSantaEventModel.class);
            if (!event.isAdmin(adminId)) {
                return DrawResult.of(DrawResult.Status.NOT_ADMIN);
            }
            if (!event.isOpen()) {
                return DrawResult.of(DrawResult.Status.ALREADY_CLOSED);
            }
            final Map<UserModel, UserModel> pairs = assigner.apply(event.getParticipants());
            if (pairs.isEmpty()) {
                return DrawResult.of(DrawResult.Status.TOO_FEW_PARTICIPANTS);
            }
            final Map<String, Long> assignments = new HashMap<>();
            pairs.forEach((giver, receiver) -> assignments.put(String.valueOf(giver.getId()), receiver.getId()));
            tx.update(ref, Map.of(
                    "status", SecretSantaEventModel.STATUS_CLOSED,
                    "assignments", assignments));
            event.setStatus(SecretSantaEventModel.STATUS_CLOSED);
            event.setAssignments(assignments);
            return new DrawResult(DrawResult.Status.DONE, event, pairs);
        }));
    }

    /** Ids come from links and buttons; reject anything that is not a plain code before it reaches Firestore. */
    private static boolean isValidId(String id) {
        return id != null && id.matches("[A-Za-z0-9_-]{1,64}");
    }

    private static boolean isAlreadyExists(Throwable t) {
        for (Throwable cur = t; cur != null; cur = cur.getCause()) {
            if (cur instanceof FirestoreException fe && fe.getStatus() != null
                    && fe.getStatus().getCode() == Status.Code.ALREADY_EXISTS) {
                return true;
            }
            if (cur instanceof ApiException api
                    && api.getStatusCode().getCode() == StatusCode.Code.ALREADY_EXISTS) {
                return true;
            }
        }
        return false;
    }
}
