package ua.bot.secretsaintnicholas.web;

import org.junit.jupiter.api.Test;

import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneOffset;

import static org.junit.jupiter.api.Assertions.*;

class InitDataValidatorTest {

    private static final String TOKEN = "123456:TEST-token_for-unit-tests";
    private static final long AUTH_DATE = 1765800000L;

    /** Signed independently with a Python implementation of Telegram's algorithm. */
    private static final String REFERENCE = "auth_date=1765800000&query_id=AAHdF6IQAAAAAN0XohDhrOrc"
            + "&start_param=Kx7mP2qRzA&user=%7B%22id%22%3A279058397%2C%22first_name%22%3A%22%D0%9C%D0%B0%D1%80%D1%96%D1%8F%22"
            + "%2C%22last_name%22%3A%22%D0%9F%D0%B5%D1%82%D1%80%D0%B5%D0%BD%D0%BA%D0%BE%22%2C%22username%22%3A%22maria%22"
            + "%2C%22language_code%22%3A%22uk%22%2C%22allows_write_to_pm%22%3Atrue%7D"
            + "&hash=da3b7cace022a8c51060f0c74952af160bee83ae05783842ece4d5803e181d47";

    private static InitDataValidator validatorAt(long epochSeconds) {
        return new InitDataValidator(TOKEN, Duration.ofHours(24),
                Clock.fixed(Instant.ofEpochSecond(epochSeconds), ZoneOffset.UTC));
    }

    @Test
    void acceptsDataSignedByTelegramAlgorithm() {
        final TelegramInitData data = validatorAt(AUTH_DATE + 60).validate(REFERENCE).orElseThrow();
        assertEquals(279058397L, data.userId());
        assertEquals("Марія", data.firstName());
        assertEquals("Петренко", data.lastName());
        assertEquals("maria", data.username());
        assertTrue(data.canWriteToPm());
        assertEquals("Kx7mP2qRzA", data.startParam());
        assertEquals(AUTH_DATE, data.authDate());
    }

    @Test
    void rejectsTampering() {
        final InitDataValidator validator = validatorAt(AUTH_DATE + 60);
        assertTrue(validator.validate(REFERENCE.replace("279058397", "279058398")).isEmpty(), "changed user id");
        assertTrue(validator.validate(REFERENCE.replace("Kx7mP2qRzA", "OtherEvent")).isEmpty(), "changed start param");
        assertTrue(validator.validate(REFERENCE.replace("hash=da3b", "hash=0000")).isEmpty(), "wrong hash");
        assertTrue(validator.validate(REFERENCE.replaceAll("&hash=[0-9a-f]+", "")).isEmpty(), "no hash");
        assertTrue(validator.validate(REFERENCE.replace("hash=da3b", "hash=zz3b")).isEmpty(), "non-hex hash");
    }

    @Test
    void rejectsOtherBotsToken() {
        final InitDataValidator other = new InitDataValidator("999:other", Duration.ofHours(24),
                Clock.fixed(Instant.ofEpochSecond(AUTH_DATE + 60), ZoneOffset.UTC));
        assertTrue(other.validate(REFERENCE).isEmpty());
    }

    @Test
    void rejectsExpiredOrFutureData() {
        assertTrue(validatorAt(AUTH_DATE + Duration.ofHours(25).toSeconds()).validate(REFERENCE).isEmpty(), "too old");
        assertTrue(validatorAt(AUTH_DATE - 3600).validate(REFERENCE).isEmpty(), "from the future");
        assertTrue(validatorAt(AUTH_DATE + Duration.ofHours(23).toSeconds()).validate(REFERENCE).isPresent());
    }

    @Test
    void rejectsGarbage() {
        final InitDataValidator validator = validatorAt(AUTH_DATE);
        assertTrue(validator.validate(null).isEmpty());
        assertTrue(validator.validate("").isEmpty());
        assertTrue(validator.validate("hello").isEmpty());
        assertTrue(validator.validate("user=%7Bbroken&hash=00").isEmpty());
    }

    @Test
    void testSignerMatchesTelegramFormat() {
        final String signed = TestInitData.sign(TOKEN, 42, "Іван", "ivan", false, "ABC", AUTH_DATE);
        final TelegramInitData data = validatorAt(AUTH_DATE).validate(signed).orElseThrow();
        assertEquals(42, data.userId());
        assertEquals("Іван", data.firstName());
        assertFalse(data.canWriteToPm());
        assertEquals("ABC", data.startParam());
    }
}
