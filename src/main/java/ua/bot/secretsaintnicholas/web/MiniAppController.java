package ua.bot.secretsaintnicholas.web;

import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Controller;
import org.springframework.ui.Model;
import org.springframework.web.bind.annotation.*;
import ua.bot.secretsaintnicholas.bot.telegram.AppLinks;
import ua.bot.secretsaintnicholas.bot.telegram.ChatLog;
import ua.bot.secretsaintnicholas.bot.telegram.Texts;
import ua.bot.secretsaintnicholas.models.DrawResult;
import ua.bot.secretsaintnicholas.models.JoinResult;
import ua.bot.secretsaintnicholas.models.SecretSantaEventModel;
import ua.bot.secretsaintnicholas.models.UserModel;
import ua.bot.secretsaintnicholas.service.EventsService;
import ua.bot.secretsaintnicholas.service.UserService;

import java.util.List;
import java.util.Optional;

/**
 * The Telegram Mini App. {@code GET /app} is a static shell; it loads screens from
 * {@code /app/ui/**} as server-rendered HTML fragments, sending Telegram's signed initData
 * with every request (checked by {@link InitDataInterceptor}).
 */
@Slf4j
@Controller
@RequiredArgsConstructor
public class MiniAppController {

    private final EventsService eventsService;
    private final UserService userService;
    private final ChatLog chatLog;
    private final AppLinks links;

    /**
     * The Mini App shell. Also served at "/" and "/app/", so it works whichever of these URLs is
     * configured in BotFather (Telegram passes its launch data in the URL fragment, which works on any path).
     */
    @GetMapping({"/app", "/app/", "/"})
    public String shell(Model model) {
        model.addAttribute("botUrl", links.bot());
        return "app";
    }

    // ------------------------------------------------------------------ screens

    @GetMapping("/app/ui/home")
    public String home(@RequestAttribute(InitDataInterceptor.ATTRIBUTE) TelegramInitData me, Model model) {
        final UserModel user = userService.welcomeUser(me.toTelegramUser());
        final List<SecretSantaEventModel> events = eventsService.eventsOf(user.getId());
        model.addAttribute("me", user);
        model.addAttribute("events", events);
        return "screens/home";
    }

    @GetMapping("/app/ui/new")
    public String newEvent(Model model) {
        model.addAttribute("maxLength", EventsService.MAX_TITLE_LENGTH);
        return "screens/new";
    }

    @PostMapping("/app/ui/events")
    public String create(@RequestAttribute(InitDataInterceptor.ATTRIBUTE) TelegramInitData me,
                         @RequestParam(defaultValue = "") String title, Model model) {
        final Optional<String> normalized = EventsService.normalizeTitle(title);
        if (normalized.isEmpty()) {
            model.addAttribute("maxLength", EventsService.MAX_TITLE_LENGTH);
            model.addAttribute("title", title);
            model.addAttribute("error", "Назва має бути від 1 до " + EventsService.MAX_TITLE_LENGTH
                    + " символів і не починатися з «/»");
            return "screens/new";
        }
        final UserModel admin = userService.welcomeUser(me.toTelegramUser());
        final SecretSantaEventModel event = eventsService.createEvent(normalized.get(), admin);
        chatLog.eventCreated(event);
        return eventScreen(event, admin.getId(), model,
                Banner.success("🎉 Подію створено! Надішліть друзям запрошення"));
    }

    @GetMapping("/app/ui/events/{id}")
    public String event(@RequestAttribute(InitDataInterceptor.ATTRIBUTE) TelegramInitData me,
                        @PathVariable String id, Model model) {
        final Optional<SecretSantaEventModel> event = eventsService.getEvent(id);
        if (event.isEmpty()) {
            return "screens/not-found";
        }
        if (event.get().hasParticipant(me.userId())) {
            return eventScreen(event.get(), me.userId(), model, null);
        }
        model.addAttribute("event", event.get());
        return event.get().isOpen() ? "screens/join" : "screens/closed";
    }

    @PostMapping("/app/ui/events/{id}/join")
    public String join(@RequestAttribute(InitDataInterceptor.ATTRIBUTE) TelegramInitData me,
                       @PathVariable String id, Model model) {
        final UserModel user = userService.welcomeUser(me.toTelegramUser());
        final JoinResult result = eventsService.joinUser(id, user);
        final Optional<SecretSantaEventModel> event = eventsService.getEvent(id);
        if (result == JoinResult.NOT_FOUND || event.isEmpty()) {
            return "screens/not-found";
        }
        model.addAttribute("event", event.get());
        return switch (result) {
            case JOINED -> {
                chatLog.joined(event.get(), user);
                yield eventScreen(event.get(), user.getId(), model, Banner.success("🎉 Ви в грі! Чекаємо на жеребкування"));
            }
            case ALREADY_PARTICIPANT -> eventScreen(event.get(), user.getId(), model, null);
            case EVENT_CLOSED -> "screens/closed";
            case NOT_FOUND -> "screens/not-found";
        };
    }

    @PostMapping("/app/ui/events/{id}/draw")
    public String draw(@RequestAttribute(InitDataInterceptor.ATTRIBUTE) TelegramInitData me,
                       @PathVariable String id, Model model) {
        final DrawResult result = eventsService.draw(id, me.userId());
        if (result.status() == DrawResult.Status.DONE) {
            final List<UserModel> notDelivered = chatLog.drawn(result);
            final int delivered = result.pairs().size() - notDelivered.size();
            final Banner banner = notDelivered.isEmpty()
                    ? Banner.success("✅ Жеребкування проведено! Усі " + delivered + " отримали повідомлення")
                    : Banner.warning("✅ Жеребкування проведено. Надіслано " + delivered + " з " + result.pairs().size()
                    + ". Не вдалося написати: " + String.join(", ", notDelivered.stream().map(Texts::plainName).toList())
                    + " — вони побачать результат тут, у застосунку");
            return eventScreen(result.event(), me.userId(), model, banner);
        }
        final Optional<SecretSantaEventModel> event = eventsService.getEvent(id);
        if (event.isEmpty() || !event.get().hasParticipant(me.userId())) {
            return "screens/not-found";
        }
        final Banner banner = switch (result.status()) {
            case NOT_ADMIN -> Banner.error("Провести жеребкування може лише організатор 👑");
            case ALREADY_CLOSED -> Banner.info("Жеребкування вже проведено 🔒");
            case TOO_FEW_PARTICIPANTS -> Banner.error("Потрібно щонайменше " + EventsService.MIN_PARTICIPANTS
                    + " учасники — запросіть друзів");
            default -> null;
        };
        return eventScreen(event.get(), me.userId(), model, banner);
    }

    @GetMapping("/app/ui/events/{id}/receiver")
    public String receiver(@RequestAttribute(InitDataInterceptor.ATTRIBUTE) TelegramInitData me,
                           @PathVariable String id, Model model) {
        final Optional<SecretSantaEventModel> event = eventsService.getEvent(id).filter(e -> e.hasParticipant(me.userId()));
        if (event.isEmpty()) {
            return "screens/not-found";
        }
        final Optional<UserModel> receiver = event.get().receiverOf(me.userId());
        if (receiver.isEmpty()) {
            return eventScreen(event.get(), me.userId(), model, Banner.info("Жеребкування ще не проведено"));
        }
        model.addAttribute("event", event.get());
        model.addAttribute("receiver", receiver.get());
        return "screens/receiver";
    }

    // ------------------------------------------------------------------ helpers

    private String eventScreen(SecretSantaEventModel event, long viewerId, Model model, Banner banner) {
        final String invite = links.invite(event.getId());
        model.addAttribute("event", event);
        model.addAttribute("isAdmin", event.isAdmin(viewerId));
        model.addAttribute("canDraw", event.isOpen() && event.isAdmin(viewerId)
                && event.participantCount() >= EventsService.MIN_PARTICIPANTS);
        model.addAttribute("inviteLink", invite);
        model.addAttribute("shareUrl", AppLinks.share(invite, Texts.shareText(event)));
        model.addAttribute("banner", banner);
        // Telegram's main button at the bottom: the one next step for this viewer
        if (event.isOpen() && event.isAdmin(viewerId) && event.participantCount() >= EventsService.MIN_PARTICIPANTS) {
            model.addAttribute("mainText", "🎲 Провести жеребкування");
            model.addAttribute("mainAction", "post:/app/ui/events/" + event.getId() + "/draw");
            model.addAttribute("mainConfirm", "Провести жеребкування для " + Texts.participants(event.participantCount())
                    + "? Після цього реєстрацію буде закрито, а кожен отримає ім'я свого підопічного.");
        } else if (!event.isOpen()) {
            model.addAttribute("mainText", "🎁 Кому я дарую?");
            model.addAttribute("mainAction", "get:/app/ui/events/" + event.getId() + "/receiver");
        }
        return "screens/event";
    }

    @ExceptionHandler(RuntimeException.class)
    @ResponseStatus(HttpStatus.INTERNAL_SERVER_ERROR)
    public String onError(RuntimeException e) {
        log.error("Mini App request failed", e);
        return "screens/error";
    }

    /** A message shown on top of a screen. {@code kind} is a CSS modifier and Telegram haptic type. */
    public record Banner(String kind, String text, String haptic) {
        static Banner success(String text) {
            return new Banner("success", text, "success");
        }

        static Banner warning(String text) {
            return new Banner("warning", text, "warning");
        }

        static Banner error(String text) {
            return new Banner("error", text, "error");
        }

        static Banner info(String text) {
            return new Banner("info", text, null);
        }
    }
}
