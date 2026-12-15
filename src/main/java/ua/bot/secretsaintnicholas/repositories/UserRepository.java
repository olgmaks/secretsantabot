package ua.bot.secretsaintnicholas.repositories;

import com.google.cloud.firestore.CollectionReference;
import com.google.cloud.firestore.DocumentSnapshot;
import com.google.cloud.firestore.Firestore;
import org.springframework.stereotype.Repository;
import ua.bot.secretsaintnicholas.models.UserModel;

import java.util.Optional;

import static ua.bot.secretsaintnicholas.repositories.FirestoreUtils.await;

@Repository
public class UserRepository {

    static final String COLLECTION = "users";

    private final CollectionReference users;

    public UserRepository(Firestore firestore) {
        this.users = firestore.collection(COLLECTION);
    }

    public Optional<UserModel> findById(Long id) {
        final DocumentSnapshot snapshot = await(users.document(String.valueOf(id)).get());
        return snapshot.exists() ? Optional.ofNullable(snapshot.toObject(UserModel.class)) : Optional.empty();
    }

    public UserModel save(UserModel user) {
        await(users.document(String.valueOf(user.getId())).set(user));
        return user;
    }
}
