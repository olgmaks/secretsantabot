package ua.bot.secretsaintnicholas.service;

import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import ua.bot.secretsaintnicholas.models.UserModel;

import java.time.Duration;
import java.util.*;
import java.util.stream.Collectors;
import java.util.stream.LongStream;

import static org.junit.jupiter.api.Assertions.*;

class AssignPairsTest {

    private static List<UserModel> users(int n) {
        return LongStream.rangeClosed(1, n)
                .mapToObj(id -> UserModel.builder().id(id).firstName("U" + id).build())
                .collect(Collectors.toList());
    }

    @Test
    void lessThanTwoParticipantsGivesNoPairs() {
        assertTrue(EventsService.assignPairs(null).isEmpty());
        assertTrue(EventsService.assignPairs(List.of()).isEmpty());
        assertTrue(EventsService.assignPairs(users(1)).isEmpty());
    }

    @ParameterizedTest
    @ValueSource(ints = {2, 3, 4, 5, 10, 50})
    void everyoneGivesAndReceivesExactlyOnceNeverToThemselves(int n) {
        final List<UserModel> participants = users(n);
        assertTimeoutPreemptively(Duration.ofSeconds(5), () -> {
            for (int run = 0; run < 2_000; run++) {
                final Map<UserModel, UserModel> pairs = EventsService.assignPairs(participants);

                assertEquals(new HashSet<>(participants), pairs.keySet(), "everyone gives");
                assertEquals(new HashSet<>(participants), new HashSet<>(pairs.values()), "everyone receives once");
                pairs.forEach((g, r) -> assertNotEquals(g.getId(), r.getId(), "nobody draws themselves"));
                assertSingleCycle(pairs);
            }
        });
    }

    @Test
    void doesNotModifyInput() {
        final List<UserModel> participants = users(5);
        final List<UserModel> copy = new ArrayList<>(participants);
        EventsService.assignPairs(participants);
        assertEquals(copy, participants);
    }

    @Test
    void drawsAreRandom() {
        final List<UserModel> participants = users(5);
        final Set<Map<UserModel, UserModel>> distinct = new HashSet<>();
        for (int i = 0; i < 200; i++) {
            distinct.add(new HashMap<>(EventsService.assignPairs(participants)));
        }
        // 5 people form 4! = 24 possible single cycles
        assertTrue(distinct.size() > 10, "expected varied draws, got " + distinct.size());
    }

    private static void assertSingleCycle(Map<UserModel, UserModel> pairs) {
        final UserModel start = pairs.keySet().iterator().next();
        UserModel cur = start;
        int steps = 0;
        do {
            cur = pairs.get(cur);
            steps++;
        } while (!cur.equals(start) && steps <= pairs.size());
        assertEquals(pairs.size(), steps, "pairs form a single gift chain");
    }
}
