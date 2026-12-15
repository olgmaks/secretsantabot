package ua.bot.secretsaintnicholas.bot.telegram;

import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Component;
import ua.bot.secretsaintnicholas.models.DrawResult;
import ua.bot.secretsaintnicholas.models.SecretSantaEventModel;
import ua.bot.secretsaintnicholas.models.UserModel;

import java.util.ArrayList;
import java.util.List;

/**
 * Posts what happened in the Mini App into the users' chats with the bot: a compact log without
 * buttons. The event name links back into the app where possible (see {@link AppLinks#eventLink}),
 * and the chat's menu button always opens it.
 */
@Component
@RequiredArgsConstructor
public class ChatLog {

    private final BotSender sender;
    private final AppLinks links;

    public void eventCreated(SecretSantaEventModel event) {
        sender.send(event.getAdmin().getId(),
                Screen.of(Texts.eventCreated(event, link(event), links.invite(event.getId()))));
    }

    public void joined(SecretSantaEventModel event, UserModel participant) {
        final String link = link(event);
        sender.send(participant.getId(), Screen.of(Texts.youJoined(event, link)));
        if (!event.isAdmin(participant.getId())) {
            sender.send(event.getAdmin().getId(), Screen.of(Texts.newParticipant(event, link, participant)));
        }
    }

    /**
     * Sends everyone their receiver and the organiser a summary.
     *
     * @return participants who could not be messaged (e.g. never allowed the bot to write)
     */
    public List<UserModel> drawn(DrawResult result) {
        final SecretSantaEventModel event = result.event();
        final String link = link(event);
        final List<UserModel> notDelivered = new ArrayList<>();
        result.pairs().forEach((giver, receiver) -> {
            if (sender.send(giver.getId(), Screen.of(Texts.yourReceiver(event, link, giver, receiver))).isEmpty()) {
                notDelivered.add(giver);
            }
        });
        final int delivered = result.pairs().size() - notDelivered.size();
        sender.send(event.getAdmin().getId(), Screen.of(Texts.drawSummary(event, link, delivered, notDelivered)));
        return notDelivered;
    }

    private String link(SecretSantaEventModel event) {
        return links.eventLink(event.getId());
    }
}
