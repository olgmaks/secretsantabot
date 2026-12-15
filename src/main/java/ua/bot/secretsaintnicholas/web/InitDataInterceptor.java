package ua.bot.secretsaintnicholas.web;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.HandlerInterceptor;

import java.util.Optional;

/**
 * Every Mini App request carries Telegram's signed initData in a header (no cookies: Telegram Web
 * runs Mini Apps in an iframe where cookies are often blocked). Requests without valid data get 401.
 */
@Component
@RequiredArgsConstructor
public class InitDataInterceptor implements HandlerInterceptor {

    public static final String HEADER = "X-Telegram-Init-Data";
    public static final String ATTRIBUTE = "telegramUser";

    private final InitDataValidator validator;

    @Override
    public boolean preHandle(HttpServletRequest request, HttpServletResponse response, Object handler) {
        final Optional<TelegramInitData> user = validator.validate(request.getHeader(HEADER));
        if (user.isEmpty()) {
            response.setStatus(HttpServletResponse.SC_UNAUTHORIZED);
            return false;
        }
        request.setAttribute(ATTRIBUTE, user.get());
        return true;
    }
}
