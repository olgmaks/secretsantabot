package ua.bot.secretsaintnicholas.service;

import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.telegram.telegrambots.meta.api.objects.User;
import ua.bot.secretsaintnicholas.models.UserModel;
import ua.bot.secretsaintnicholas.repositories.UserRepository;

import java.util.Optional;

@Service
@Slf4j
@RequiredArgsConstructor
public class UserService {

    private final UserRepository userRepository;

    /**
     * Returns the stored user, creating it on first contact and refreshing
     * the name if it changed in Telegram since.
     */
    public UserModel welcomeUser(User user) {
        final UserModel current = UserModel.builder()
                .id(user.getId())
                .username(user.getUserName())
                .firstName(user.getFirstName())
                .lastName(user.getLastName())
                .build();

        final Optional<UserModel> existing = userRepository.findById(user.getId());
        if (existing.isPresent() && existing.get().equals(current)) {
            return existing.get();
        }
        log.info(existing.isPresent() ? "updating user {}" : "creating new user {}", user.getId());
        return userRepository.save(current);
    }
}
