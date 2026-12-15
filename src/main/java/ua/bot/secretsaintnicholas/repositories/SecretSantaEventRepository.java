package ua.bot.secretsaintnicholas.repositories;

import com.google.cloud.firestore.CollectionReference;
import com.google.cloud.firestore.DocumentSnapshot;
import com.google.cloud.firestore.Firestore;
import org.springframework.stereotype.Repository;
import ua.bot.secretsaintnicholas.models.SecretSantaEventModel;

import static ua.bot.secretsaintnicholas.repositories.FirestoreUtils.await;

/**
 * Events are stored in the "events" collection, keyed by event name,
 * which makes the name unique and lookups a single document read.
 */
@Repository
public class SecretSantaEventRepository {

    static final String COLLECTION = "events";

    private final CollectionReference events;

    public SecretSantaEventRepository(Firestore firestore) {
        this.events = firestore.collection(COLLECTION);
    }

    public boolean existsByEvenName(String eventName) {
        return await(events.document(eventName).get()).exists();
    }

    public SecretSantaEventModel findByEvenName(String eventName) {
        final DocumentSnapshot snapshot = await(events.document(eventName).get());
        return snapshot.exists() ? snapshot.toObject(SecretSantaEventModel.class) : null;
    }

    public SecretSantaEventModel save(SecretSantaEventModel model) {
        await(events.document(model.getEvenName()).set(model));
        return model;
    }
}
