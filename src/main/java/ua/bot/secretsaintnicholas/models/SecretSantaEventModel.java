package ua.bot.secretsaintnicholas.models;

import com.google.cloud.firestore.annotation.DocumentId;
import com.google.cloud.firestore.annotation.Exclude;
import lombok.Data;

import java.util.List;
import java.util.Map;
import java.util.Optional;

/**
 * A Secret Santa event. The Firestore document id is a short random code used in invite links.
 */
@Data
public class SecretSantaEventModel {

    public static final String STATUS_OPEN = "OPEN";
    public static final String STATUS_CLOSED = "CLOSED";

    @DocumentId
    private String id;

    private String title;

    private UserModel admin;

    private List<UserModel> participants;

    /** Participant ids, duplicated from {@link #participants} so Firestore can query "events of a user". */
    private List<Long> participantIds;

    private String status;

    private Long createdAt;

    /** giver id -> receiver id, filled when the draw is done. Keys are strings (Firestore map keys). */
    private Map<String, Long> assignments;

    @Exclude
    public boolean isOpen() {
        return STATUS_OPEN.equals(status);
    }

    @Exclude
    public boolean isAdmin(Long userId) {
        return admin != null && admin.getId().equals(userId);
    }

    @Exclude
    public boolean hasParticipant(Long userId) {
        return participants != null && participants.stream().anyMatch(p -> p.getId().equals(userId));
    }

    @Exclude
    public int participantCount() {
        return participants == null ? 0 : participants.size();
    }

    @Exclude
    public Optional<UserModel> receiverOf(Long giverId) {
        if (assignments == null || participants == null) {
            return Optional.empty();
        }
        final Long receiverId = assignments.get(String.valueOf(giverId));
        return participants.stream().filter(p -> p.getId().equals(receiverId)).findFirst();
    }
}
