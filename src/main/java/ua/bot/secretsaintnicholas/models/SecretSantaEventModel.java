package ua.bot.secretsaintnicholas.models;

import com.google.cloud.firestore.annotation.DocumentId;
import lombok.Data;

import java.util.List;

@Data
public class SecretSantaEventModel {

    public static final String STATUS_OPEN = "OPEN";
    public static final String STATUS_CLOSED = "CLOSED";

    @DocumentId
    private String id;

    private String evenName;

    private UserModel admin;

    private List<UserModel> participants;

    private String status;
}
