package ua.bot.secretsaintnicholas.bot.telegram;

import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Component;
import ua.bot.secretsaintnicholas.models.DrawResult;
import ua.bot.secretsaintnicholas.models.SecretSantaEventModel;
import ua.bot.secretsaintnicholas.models.UserModel;

import java.util.ArrayList;
import java.util.List;

/**
 * Posts what happened in the Mini App into the users' chats with the bot. Each message has
 * an "open" button that brings the user back to the event in the Mini App.
 */
@Component
@RequiredArgsConstructor
public class ChatLog {

    private final BotSender sender;
    private final AppLinks links;

    public void eventCreated(SecretSantaEventModel event) {
        sender.send(event.getAdmin().getId(),
                Screen.of(Texts.eventCreated(event, links.invite(event.getId())), open(event)));
    }

    public void joined(SecretSantaEventModel event, UserModel participant) {
        sender.send(participant.getId(), Screen.of(Texts.youJoined(event), open(event)));
        if (!event.isAdmin(participant.getId())) {
            sender.send(event.getAdmin().getId(), Screen.of(Texts.newParticipant(event, participant), open(event)));
        }
    }

    /**
     * Sends everyone their receiver and the organiser a summary.
     *
     * @return participants who could not be messaged (e.g. never allowed the bot to write)
     */
    public List<UserModel> drawn(DrawResult result) {
        final SecretSantaEventModel event = result.event();
        final List<UserModel> notDelivered = new ArrayList<>();
        result.pairs().forEach((giver, receiver) -> {
            if (sender.send(giver.getId(), Screen.of(Texts.yourReceiver(event, giver, receiver), open(event))).isEmpty()) {
                notDelivered.add(giver);
            }
        });
        final int delivered = result.pairs().size() - notDelivered.size();
        sender.send(event.getAdmin().getId(),
                Screen.of(Texts.drawSummary(event, delivered, notDelivered), open(event)));
        return notDelivered;
    }

    private org.telegram.telegrambots.meta.api.objects.replykeyboard.InlineKeyboardMarkup open(SecretSantaEventModel event) {
        return links.miniAppEnabled() ? Keyboards.openApp("🎄 Відкрити подію", links.appEvent(event.getId())) : null;
    }
}
