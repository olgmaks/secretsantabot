package ua.bot.secretsaintnicholas.web;

import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.util.HexFormat;
import java.util.Map;
import java.util.TreeMap;
import java.util.stream.Collectors;

/**
 * Builds initData strings signed like Telegram does, so tests can act as Mini App users.
 */
public final class TestInitData {

    private TestInitData() {
    }

    public static String sign(String botToken, long userId, String firstName, String username,
                              boolean allowsWrite, String startParam, long authDate) {
        final Map<String, String> fields = new TreeMap<>();
        fields.put("auth_date", String.valueOf(authDate));
        fields.put("query_id", "AAHtest" + userId);
        fields.put("user", "{\"id\":" + userId + ",\"first_name\":\"" + firstName + "\""
                + (username != null ? ",\"username\":\"" + username + "\"" : "")
                + ",\"language_code\":\"uk\",\"allows_write_to_pm\":" + allowsWrite + "}");
        if (startParam != null) {
            fields.put("start_param", startParam);
        }
        final String dataCheckString = fields.entrySet().stream()
                .map(e -> e.getKey() + "=" + e.getValue()).collect(Collectors.joining("\n"));
        final byte[] secret = InitDataValidator.hmac("WebAppData".getBytes(StandardCharsets.UTF_8), botToken);
        fields.put("hash", HexFormat.of().formatHex(InitDataValidator.hmac(secret, dataCheckString)));
        return fields.entrySet().stream()
                .map(e -> URLEncoder.encode(e.getKey(), StandardCharsets.UTF_8) + "="
                        + URLEncoder.encode(e.getValue(), StandardCharsets.UTF_8))
                .collect(Collectors.joining("&"));
    }

    public static String sign(String botToken, long userId, String firstName) {
        return sign(botToken, userId, firstName, null, true, null, System.currentTimeMillis() / 1000);
    }
}
