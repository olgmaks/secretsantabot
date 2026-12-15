package ua.bot.secretsaintnicholas.models;

import java.util.Map;

/**
 * Outcome of running the draw. {@code pairs} and {@code event} are set only when status is DONE.
 */
public record DrawResult(Status status, SecretSantaEventModel event, Map<UserModel, UserModel> pairs) {

    public enum Status {
        DONE,
        NOT_FOUND,
        NOT_ADMIN,
        ALREADY_CLOSED,
        TOO_FEW_PARTICIPANTS
    }

    public static DrawResult of(Status status) {
        return new DrawResult(status, null, Map.of());
    }
}
