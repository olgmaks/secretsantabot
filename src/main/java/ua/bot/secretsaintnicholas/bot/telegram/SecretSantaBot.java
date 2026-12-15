package ua.bot.secretsaintnicholas.bot.telegram;

import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;
import org.telegram.telegrambots.longpolling.util.LongPollingSingleThreadUpdateConsumer;
import org.telegram.telegrambots.meta.api.objects.CallbackQuery;
import org.telegram.telegrambots.meta.api.objects.Update;
import org.telegram.telegrambots.meta.api.objects.User;
import org.telegram.telegrambots.meta.api.objects.message.Message;
import ua.bot.secretsaintnicholas.models.DrawResult;
import ua.bot.secretsaintnicholas.models.JoinResult;
import ua.bot.secretsaintnicholas.models.SecretSantaEventModel;
import ua.bot.secretsaintnicholas.models.UserModel;
import ua.bot.secretsaintnicholas.service.EventsService;
import ua.bot.secretsaintnicholas.service.UserService;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.concurrent.ConcurrentHashMap;

import static ua.bot.secretsaintnicholas.bot.telegram.Keyboards.*;

/**
 * Handles commands, typed text and inline button taps.
 * <p>
 * Navigation edits the message the user tapped instead of sending new ones, so the chat stays tidy.
 * Joining happens through invite links: {@code t.me/<bot>?start=join_<code>}.
 */
@Slf4j
@Component
public class SecretSantaBot implements LongPollingSingleThreadUpdateConsumer {

    static final String JOIN_PREFIX = "join_";

    private final BotSender sender;
    private final UserService userService;
    private final EventsService eventsService;
    private final String botUsername;
    private final long creatorId;

    /** Users we asked to type an event title -> id of the prompt message (to tidy it up afterwards). */
    private final Map<Long, Integer> awaitingTitle = new ConcurrentHashMap<>();

    public SecretSantaBot(BotSender sender, UserService userService, EventsService eventsService,
                          @Value("${telegram.bot.api.username}") String botUsername,
                          @Value("${telegram.bot.creator-id:0}") long creatorId) {
        this.sender = sender;
        this.userService = userService;
        this.eventsService = eventsService;
        this.botUsername = botUsername;
        this.creatorId = creatorId;
    }

    @Override
    public void consume(Update update) {
        try {
            if (update.hasCallbackQuery()) {
                onButton(update.getCallbackQuery());
            } else if (update.hasMessage() && update.getMessage().hasText()) {
                onText(update.getMessage());
            }
        } catch (RuntimeException e) {
            onError(update, e);
        }
    }

    // ---------------------------------------------------------------- text & commands

    private void onText(Message message) {
        final long chatId = message.getChatId();
        final String text = message.getText().strip();

        if (!message.isUserMessage()) {
            // Group chats: only react to commands, and point people to the private chat
            if (text.startsWith("/")) {
                sender.send(chatId, Screen.of(Texts.privateOnly(), openBot(botUsername)));
            }
            return;
        }

        final User from = message.getFrom();
        if (text.startsWith("/")) {
            clearAwaitingTitle(from.getId());
            final String[] parts = text.split("\\s+", 2);
            final String command = parts[0].toLowerCase().replaceFirst("@.*$", "");
            final String payload = parts.length > 1 ? parts[1] : "";
            switch (command) {
                case "/start" -> {
                    if (payload.startsWith(JOIN_PREFIX)) {
                        join(from, payload.substring(JOIN_PREFIX.length()));
                    } else {
                        sender.send(chatId, homeScreen());
                    }
                }
                case "/new" -> askTitle(from.getId(), chatId, null);
                case "/events" -> sender.send(chatId, myEventsScreen(from.getId()));
                case "/help" -> sender.send(chatId, Screen.of(Texts.help(), Keyboards.help()));
                default -> sender.send(chatId, Screen.of(Texts.unknownInput(), Keyboards.home()));
            }
            return;
        }

        if (awaitingTitle.containsKey(from.getId())) {
            createEvent(from, chatId, text);
        } else {
            sender.send(chatId, Screen.of(Texts.unknownInput(), Keyboards.home()));
        }
    }

    private void askTitle(long userId, long chatId, Integer editMessageId) {
        final Screen screen = Screen.of(Texts.askTitle(), Keyboards.cancel());
        Integer promptId = editMessageId;
        if (editMessageId == null || !sender.edit(chatId, editMessageId, screen)) {
            promptId = sender.send(chatId, screen).map(Message::getMessageId).orElse(null);
        }
        awaitingTitle.put(userId, promptId == null ? -1 : promptId);
    }

    private void createEvent(User from, long chatId, String rawTitle) {
        final Optional<String> title = EventsService.normalizeTitle(rawTitle);
        if (title.isEmpty()) {
            sender.send(chatId, Screen.of(Texts.invalidTitle(), Keyboards.cancel()));
            return;
        }
        // Remove the "Cancel" button from the prompt and show the accepted title instead
        final Integer promptId = awaitingTitle.remove(from.getId());
        if (promptId != null && promptId > 0) {
            sender.edit(chatId, promptId, Screen.of(Texts.titleAccepted(title.get())));
        }
        final UserModel admin = userService.welcomeUser(from);
        final SecretSantaEventModel event = eventsService.createEvent(title.get(), admin);
        sender.send(chatId, eventScreen(event, admin.getId(), Texts.created()));
    }

    private void join(User from, String code) {
        final long chatId = from.getId();
        final UserModel user = userService.welcomeUser(from);
        final JoinResult result = eventsService.joinUser(code, user);
        final Optional<SecretSantaEventModel> event = eventsService.getEvent(code);

        if (result == JoinResult.NOT_FOUND || event.isEmpty()) {
            sender.send(chatId, Screen.of(Texts.inviteNotFound(), Keyboards.home()));
            return;
        }
        switch (result) {
            case EVENT_CLOSED -> sender.send(chatId,
                    Screen.of(Texts.registrationClosed(event.get()), Keyboards.backHome()));
            case ALREADY_PARTICIPANT -> sender.send(chatId,
                    eventScreen(event.get(), user.getId(), Texts.alreadyJoined()));
            case JOINED -> {
                sender.send(chatId, eventScreen(event.get(), user.getId(), Texts.joined(event.get())));
                final UserModel admin = event.get().getAdmin();
                if (!admin.getId().equals(user.getId())) {
                    sender.send(admin.getId(), Screen.of(
                            Texts.newParticipant(event.get(), user, event.get().participantCount()),
                            Keyboards.openEvent(event.get())));
                }
            }
            default -> throw new IllegalStateException("Unexpected join result " + result);
        }
    }

    // ---------------------------------------------------------------- buttons

    private void onButton(CallbackQuery query) {
        final String data = query.getData() == null ? "" : query.getData();
        final long userId = query.getFrom().getId();
        final long chatId = query.getMessage() != null ? query.getMessage().getChatId() : userId;
        final Integer messageId = query.getMessage() != null ? query.getMessage().getMessageId() : null;

        String toast = null;
        boolean alert = false;

        if (data.equals(HOME)) {
            clearAwaitingTitle(userId);
            sender.show(chatId, messageId, homeScreen());
        } else if (data.equals(HELP)) {
            sender.show(chatId, messageId, Screen.of(Texts.help(), Keyboards.help()));
        } else if (data.equals(NEW)) {
            askTitle(userId, chatId, messageId);
        } else if (data.equals(CANCEL)) {
            clearAwaitingTitle(userId);
            sender.show(chatId, messageId, homeScreen());
        } else if (data.equals(MY_EVENTS)) {
            sender.show(chatId, messageId, myEventsScreen(userId));
        } else if (data.startsWith(EVENT)) {
            final Optional<SecretSantaEventModel> event = visibleEvent(data.substring(EVENT.length()), userId);
            if (event.isPresent()) {
                sender.show(chatId, messageId, eventScreen(event.get(), userId, null));
            } else {
                toast = Texts.TOAST_NOT_FOUND;
            }
        } else if (data.startsWith(DRAW_CONFIRM)) {
            toast = runDraw(query.getFrom(), chatId, messageId, data.substring(DRAW_CONFIRM.length()));
            alert = toast != null;
        } else if (data.startsWith(DRAW)) {
            toast = confirmDraw(userId, chatId, messageId, data.substring(DRAW.length()));
            alert = toast != null;
        } else if (data.startsWith(MY_RECEIVER)) {
            toast = showMyReceiver(userId, chatId, messageId, data.substring(MY_RECEIVER.length()));
        }
        sender.answer(query.getId(), toast, alert);
    }

    /** @return a popup text if the draw cannot be started, null if the confirmation was shown */
    private String confirmDraw(long userId, long chatId, Integer messageId, String code) {
        final Optional<SecretSantaEventModel> found = visibleEvent(code, userId);
        if (found.isEmpty()) {
            return Texts.TOAST_NOT_FOUND;
        }
        final SecretSantaEventModel event = found.get();
        if (!event.isAdmin(userId)) {
            return Texts.TOAST_ONLY_ADMIN;
        }
        if (!event.isOpen()) {
            sender.show(chatId, messageId, eventScreen(event, userId, null));
            return Texts.TOAST_ALREADY_DRAWN;
        }
        if (event.participantCount() < EventsService.MIN_PARTICIPANTS) {
            return Texts.TOAST_TOO_FEW;
        }
        sender.show(chatId, messageId, Screen.of(Texts.confirmDraw(event), Keyboards.confirmDraw(event)));
        return null;
    }

    private String runDraw(User admin, long chatId, Integer messageId, String code) {
        final DrawResult result = eventsService.draw(code, admin.getId());
        switch (result.status()) {
            case NOT_FOUND -> {
                return Texts.TOAST_NOT_FOUND;
            }
            case NOT_ADMIN -> {
                return Texts.TOAST_ONLY_ADMIN;
            }
            case TOO_FEW_PARTICIPANTS -> {
                return Texts.TOAST_TOO_FEW;
            }
            case ALREADY_CLOSED -> {
                eventsService.getEvent(code).ifPresent(e ->
                        sender.show(chatId, messageId, eventScreen(e, admin.getId(), null)));
                return Texts.TOAST_ALREADY_DRAWN;
            }
            case DONE -> {
                final SecretSantaEventModel event = result.event();
                final List<UserModel> notDelivered = new ArrayList<>();
                result.pairs().forEach((giver, receiver) -> {
                    final Screen secret = Screen.of(Texts.yourReceiver(event, giver, receiver),
                            Keyboards.openEvent(event));
                    if (sender.send(giver.getId(), secret).isEmpty()) {
                        notDelivered.add(giver);
                    }
                });
                final int delivered = result.pairs().size() - notDelivered.size();
                sender.show(chatId, messageId, Screen.of(
                        Texts.drawDone(event, delivered, notDelivered), Keyboards.backToEvent(event)));
                return null;
            }
            default -> throw new IllegalStateException("Unexpected draw status " + result.status());
        }
    }

    private String showMyReceiver(long userId, long chatId, Integer messageId, String code) {
        final Optional<SecretSantaEventModel> event = visibleEvent(code, userId);
        if (event.isEmpty()) {
            return Texts.TOAST_NOT_FOUND;
        }
        final Optional<UserModel> giver = event.get().getParticipants().stream()
                .filter(p -> p.getId().equals(userId)).findFirst();
        final Optional<UserModel> receiver = event.get().receiverOf(userId);
        if (giver.isEmpty() || receiver.isEmpty()) {
            return Texts.TOAST_NO_RECEIVER;
        }
        sender.show(chatId, messageId, Screen.of(
                Texts.yourReceiver(event.get(), giver.get(), receiver.get()), Keyboards.backToEvent(event.get())));
        return null;
    }

    // ---------------------------------------------------------------- screens

    private Screen homeScreen() {
        return Screen.of(Texts.home(), Keyboards.home());
    }

    private Screen myEventsScreen(long userId) {
        final List<SecretSantaEventModel> events = eventsService.eventsOf(userId);
        return Screen.of(Texts.myEvents(events), Keyboards.myEvents(events, userId));
    }

    private Screen eventScreen(SecretSantaEventModel event, long viewerId, String banner) {
        final String link = inviteLink(event);
        return Screen.of(Texts.eventCard(event, viewerId, link, banner), Keyboards.eventCard(event, viewerId, link));
    }

    String inviteLink(SecretSantaEventModel event) {
        return "https://t.me/" + botUsername + "?start=" + JOIN_PREFIX + event.getId();
    }

    /** Only participants can open an event card. */
    private Optional<SecretSantaEventModel> visibleEvent(String code, long userId) {
        return eventsService.getEvent(code).filter(e -> e.hasParticipant(userId));
    }

    private void clearAwaitingTitle(long userId) {
        awaitingTitle.remove(userId);
    }

    // ---------------------------------------------------------------- errors

    private void onError(Update update, RuntimeException e) {
        final Long chatId = update.hasCallbackQuery() ? update.getCallbackQuery().getFrom().getId()
                : update.hasMessage() ? update.getMessage().getChatId() : null;
        log.error("Failed to handle update {} from chat {}", update.getUpdateId(), chatId, e);
        if (update.hasCallbackQuery()) {
            sender.answer(update.getCallbackQuery().getId(), Texts.somethingWentWrong(), true);
        } else if (chatId != null) {
            sender.send(chatId, Screen.of(Texts.somethingWentWrong(), Keyboards.home()));
        }
        if (creatorId != 0) {
            sender.send(creatorId, Screen.of("⚠️ <b>Bot error</b>\n<code>" + Texts.esc(String.valueOf(e)) + "</code>"));
        }
    }
}
