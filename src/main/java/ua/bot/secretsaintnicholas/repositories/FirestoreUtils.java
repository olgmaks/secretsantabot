package ua.bot.secretsaintnicholas.repositories;

import com.google.api.core.ApiFuture;

import java.util.concurrent.ExecutionException;

final class FirestoreUtils {

    private FirestoreUtils() {
    }

    static <T> T await(ApiFuture<T> future) {
        try {
            return future.get();
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException("Interrupted while waiting for Firestore", e);
        } catch (ExecutionException e) {
            throw new IllegalStateException("Firestore operation failed: " + e.getCause().getMessage(), e.getCause());
        }
    }
}
