package ua.bot.secretsaintnicholas.web;

import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;
import java.net.URLDecoder;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.MessageDigest;
import java.time.Clock;
import java.time.Duration;
import java.util.HexFormat;
import java.util.Map;
import java.util.Optional;
import java.util.TreeMap;
import java.util.stream.Collectors;

/**
 * Verifies the initData string Telegram passes to a Mini App, as described in
 * https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app
 * <pre>
 * data_check_string = all fields except "hash", sorted by key, as "key=value" joined by "\n"
 * secret_key        = HMAC_SHA256(key = "WebAppData", data = bot_token)
 * hash              = hex(HMAC_SHA256(key = secret_key, data = data_check_string))
 * </pre>
 */
@Component
public class InitDataValidator {

    private static final JsonMapper JSON = JsonMapper.builder().build();

    private final byte[] secretKey;
    private final Duration maxAge;
    private final Clock clock;

    @Autowired
    public InitDataValidator(@Value("${telegram.bot.api.token}") String botToken,
                             @Value("${app.init-data-max-age:24h}") Duration maxAge) {
        this(botToken, maxAge, Clock.systemUTC());
    }

    InitDataValidator(String botToken, Duration maxAge, Clock clock) {
        this.secretKey = hmac("WebAppData".getBytes(StandardCharsets.UTF_8), botToken);
        this.maxAge = maxAge;
        this.clock = clock;
    }

    /** @return the verified user, or empty if the data is missing, forged, malformed or too old */
    public Optional<TelegramInitData> validate(String initData) {
        if (initData == null || initData.isBlank()) {
            return Optional.empty();
        }
        try {
            final Map<String, String> fields = parse(initData);
            final String hash = fields.remove("hash");
            if (hash == null) {
                return Optional.empty();
            }
            final String dataCheckString = fields.entrySet().stream()
                    .map(e -> e.getKey() + "=" + e.getValue())
                    .collect(Collectors.joining("\n"));
            final byte[] expected = hmac(secretKey, dataCheckString);
            if (!MessageDigest.isEqual(expected, HexFormat.of().parseHex(hash))) {
                return Optional.empty();
            }

            final long authDate = Long.parseLong(fields.getOrDefault("auth_date", "0"));
            final long age = clock.instant().getEpochSecond() - authDate;
            if (age > maxAge.toSeconds() || age < -300) {
                return Optional.empty();
            }

            final JsonNode user = JSON.readTree(fields.getOrDefault("user", "{}"));
            if (!user.hasNonNull("id")) {
                return Optional.empty();
            }
            return Optional.of(new TelegramInitData(
                    user.get("id").asLong(),
                    text(user, "first_name"),
                    text(user, "last_name"),
                    text(user, "username"),
                    user.path("allows_write_to_pm").asBoolean(false),
                    fields.get("start_param"),
                    authDate));
        } catch (RuntimeException e) {
            return Optional.empty(); // malformed hex, numbers, JSON...
        }
    }

    private static Map<String, String> parse(String query) {
        final Map<String, String> fields = new TreeMap<>();
        for (String pair : query.split("&")) {
            final int eq = pair.indexOf('=');
            if (eq > 0) {
                fields.put(URLDecoder.decode(pair.substring(0, eq), StandardCharsets.UTF_8),
                        URLDecoder.decode(pair.substring(eq + 1), StandardCharsets.UTF_8));
            }
        }
        return fields;
    }

    private static String text(JsonNode node, String field) {
        return node.hasNonNull(field) ? node.get(field).asString() : null;
    }

    static byte[] hmac(byte[] key, String data) {
        try {
            final Mac mac = Mac.getInstance("HmacSHA256");
            mac.init(new SecretKeySpec(key, "HmacSHA256"));
            return mac.doFinal(data.getBytes(StandardCharsets.UTF_8));
        } catch (GeneralSecurityException e) {
            throw new IllegalStateException(e);
        }
    }
}
