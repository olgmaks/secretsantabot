package ua.bot.secretsaintnicholas;

import com.google.cloud.firestore.Firestore;
import com.google.cloud.firestore.FirestoreOptions;
import com.google.cloud.firestore.QueryDocumentSnapshot;

import java.util.List;
import java.util.UUID;

/**
 * Shared setup for tests that talk to Firestore. They run against the emulator
 * (FIRESTORE_EMULATOR_HOST) or, with FIRESTORE_IT=true, against the real project
 * using throwaway "it_*" collections that are deleted afterwards.
 */
public final class FirestoreTestSupport {

    private FirestoreTestSupport() {
    }

    public static boolean enabled() {
        return System.getenv("FIRESTORE_EMULATOR_HOST") != null || "true".equals(System.getenv("FIRESTORE_IT"));
    }

    public static Firestore firestore() {
        final FirestoreOptions.Builder options = FirestoreOptions.getDefaultInstance().toBuilder();
        if (System.getenv("FIRESTORE_EMULATOR_HOST") != null) {
            options.setProjectId("demo-santa");
        } else {
            options.setDatabaseId(System.getenv().getOrDefault("FIREBASE_DATABASE_ID", "(default)"));
        }
        return options.build().getService();
    }

    public static String collection(String name) {
        return "it_" + name + "_" + UUID.randomUUID().toString().substring(0, 8);
    }

    public static void deleteAll(Firestore firestore, List<String> collections) throws Exception {
        for (String collection : collections) {
            for (QueryDocumentSnapshot doc : firestore.collection(collection).get().get().getDocuments()) {
                doc.getReference().delete().get();
            }
        }
    }
}
