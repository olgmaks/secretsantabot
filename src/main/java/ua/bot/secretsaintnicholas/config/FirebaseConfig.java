package ua.bot.secretsaintnicholas.config;

import com.google.auth.oauth2.AccessToken;
import com.google.auth.oauth2.GoogleCredentials;
import com.google.cloud.firestore.Firestore;
import com.google.firebase.FirebaseApp;
import com.google.firebase.FirebaseOptions;
import com.google.firebase.cloud.FirestoreClient;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.Base64;

@Slf4j
@Configuration
public class FirebaseConfig {

    @Bean
    public FirebaseApp firebaseApp(@Value("${firebase.credentials:}") String credentials,
                                   @Value("${firebase.project-id:}") String projectId) throws IOException {
        if (!FirebaseApp.getApps().isEmpty()) {
            return FirebaseApp.getInstance();
        }

        final FirebaseOptions.Builder options = FirebaseOptions.builder()
                .setCredentials(resolveCredentials(credentials));
        if (projectId != null && !projectId.isBlank()) {
            options.setProjectId(projectId);
        }
        return FirebaseApp.initializeApp(options.build());
    }

    @Bean
    public Firestore firestore(FirebaseApp firebaseApp,
                               @Value("${firebase.database-id:(default)}") String databaseId) {
        log.info("Using Firestore database '{}'", databaseId);
        return FirestoreClient.getFirestore(firebaseApp, databaseId);
    }

    private GoogleCredentials resolveCredentials(String credentials) throws IOException {
        if (System.getenv("FIRESTORE_EMULATOR_HOST") != null && !System.getenv("FIRESTORE_EMULATOR_HOST").isBlank()) {
            log.info("FIRESTORE_EMULATOR_HOST is set, using Firestore emulator");
            return GoogleCredentials.create(new AccessToken("owner", null));
        }
        if (credentials == null || credentials.isBlank()) {
            log.info("firebase.credentials not set, using Application Default Credentials");
            return GoogleCredentials.getApplicationDefault();
        }
        final String trimmed = credentials.trim();
        final byte[] json = trimmed.startsWith("{")
                ? trimmed.getBytes(StandardCharsets.UTF_8)
                : Base64.getDecoder().decode(trimmed);
        return GoogleCredentials.fromStream(new ByteArrayInputStream(json));
    }
}
