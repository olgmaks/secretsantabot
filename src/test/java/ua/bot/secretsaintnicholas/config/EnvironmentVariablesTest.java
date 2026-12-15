package ua.bot.secretsaintnicholas.config;

import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.springframework.boot.context.properties.source.ConfigurationPropertySources;
import org.springframework.core.env.MapPropertySource;
import org.springframework.core.env.StandardEnvironment;
import org.springframework.core.env.SystemEnvironmentPropertySource;
import org.springframework.core.io.ClassPathResource;
import org.springframework.core.io.support.ResourcePropertySource;

import java.util.Map;

import static org.junit.jupiter.api.Assertions.assertEquals;

/**
 * The environment variable names documented in ENV.md must reach the settings the app reads,
 * resolved the way Spring Boot does at runtime (application.properties + OS environment).
 */
class EnvironmentVariablesTest {

    @ParameterizedTest
    @CsvSource({
            "PUBLIC_URL, https://santa.example.com, app.public-url",
            "TELEGRAM_BOT_API_TOKEN, 123:abc, telegram.bot.api.token",
            "TELEGRAM_BOT_API_USERNAME, OtherBot, telegram.bot.api.username",
            "TELEGRAM_BOT_CREATOR_ID, 42, telegram.bot.creator-id",
            "FIREBASE_CREDENTIALS, e30=, firebase.credentials",
            "FIREBASE_PROJECT_ID, my-project, firebase.project-id",
            "FIREBASE_DATABASE_ID, other-db, firebase.database-id"})
    void documentedVariableReachesSetting(String variable, String value, String property) throws Exception {
        final StandardEnvironment env = new StandardEnvironment();
        env.getPropertySources().remove(StandardEnvironment.SYSTEM_ENVIRONMENT_PROPERTY_SOURCE_NAME);
        env.getPropertySources().addLast(new SystemEnvironmentPropertySource(
                StandardEnvironment.SYSTEM_ENVIRONMENT_PROPERTY_SOURCE_NAME, Map.of(variable, value)));
        env.getPropertySources().addLast(new ResourcePropertySource(new ClassPathResource("application.properties")));
        ConfigurationPropertySources.attach(env);

        assertEquals(value, env.getProperty(property));
    }

    @org.junit.jupiter.api.Test
    void publicUrlDefaultsToEmpty() throws Exception {
        final StandardEnvironment env = new StandardEnvironment();
        env.getPropertySources().remove(StandardEnvironment.SYSTEM_ENVIRONMENT_PROPERTY_SOURCE_NAME);
        env.getPropertySources().addLast(new MapPropertySource("empty", Map.of()));
        env.getPropertySources().addLast(new ResourcePropertySource(new ClassPathResource("application.properties")));
        ConfigurationPropertySources.attach(env);

        assertEquals("", env.getProperty("app.public-url"));
    }
}
