package edu.rutmiit.pochaev.config;

import edu.rutmiit.pochaev.matchmakingapicontract.enums.LobbyStatus;
import edu.rutmiit.pochaev.matchmakingapicontract.enums.MatchStatus;
import edu.rutmiit.pochaev.storage.MatchmakingStorage;
import io.micrometer.core.instrument.Gauge;
import io.micrometer.core.instrument.MeterRegistry;
import io.micrometer.core.instrument.binder.MeterBinder;
import org.springframework.stereotype.Component;

/** Бизнес-метрики для Grafana: игроки, ожидающие лобби, активные и завершённые матчи. */
@Component
public class MatchmakingMetrics implements MeterBinder {

    private final MatchmakingStorage storage;

    public MatchmakingMetrics(MatchmakingStorage storage) {
        this.storage = storage;
    }

    @Override
    public void bindTo(MeterRegistry registry) {
        Gauge.builder("matchmaking.players", () -> storage.players.size()).register(registry);
        Gauge.builder("matchmaking.lobbies.waiting", () -> storage.lobbies.values().stream()
                .filter(lobby -> lobby.getStatus() == LobbyStatus.WAITING).count()).register(registry);
        Gauge.builder("matchmaking.matches.active", () -> matches(MatchStatus.IN_PROGRESS)).register(registry);
        Gauge.builder("matchmaking.matches.finished", () -> matches(MatchStatus.FINISHED)).register(registry);
    }

    private long matches(MatchStatus status) {
        return storage.matches.values().stream().filter(match -> match.status() == status).count();
    }
}
