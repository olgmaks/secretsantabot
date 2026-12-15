package ua.bot.secretsaintnicholas.models;

import com.google.cloud.firestore.annotation.Exclude;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class UserModel {

    private Long id;
    private String firstName;
    private String lastName;
    private String username;

    @Exclude
    public String getStringName() {
        return new StringBuilder()
                .append(firstName != null ? firstName + " " : "")
                .append(lastName != null ? lastName + " " : "")
                .append(username != null ? username + " " : "")
                .toString().trim();
    }
}
