package edu.rutmiit.pochaev.grpcmatchanalytics.service;

import edu.rutmiit.pochaev.matchmakinggrpc.CalculateRankChangesRequest;
import edu.rutmiit.pochaev.matchmakinggrpc.MatchPlayer;
import edu.rutmiit.pochaev.matchmakinggrpc.RankChangesResponse;
import io.grpc.stub.StreamObserver;
import org.junit.jupiter.api.Test;

import java.util.ArrayList;
import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;

/** Быстрые тесты расчёта рейтинга: выполняются в пайплайне до сборки образов. */
class MatchAnalyticsServiceImplTest {

    @Test
    void winnerGets25AndLoserLoses10() {
        RankChangesResponse response = calculate(player("winner", 1490, true), player("loser", 1200, false));

        assertEquals(1515, response.getChanges(0).getNewRating());
        assertEquals("GOLD", response.getChanges(0).getNewRank());
        assertEquals(1190, response.getChanges(1).getNewRating());
    }

    @Test
    void ratingIsNeverNegative() {
        assertEquals(0, calculate(player("newbie", 5, false)).getChanges(0).getNewRating());
    }

    private static MatchPlayer player(String nickname, int rating, boolean winner) {
        return MatchPlayer.newBuilder().setNickname(nickname).setRating(rating).setWinner(winner).build();
    }

    private static RankChangesResponse calculate(MatchPlayer... players) {
        List<RankChangesResponse> responses = new ArrayList<>();
        var request = CalculateRankChangesRequest.newBuilder().setMatchId("m1").addAllPlayers(List.of(players)).build();
        new MatchAnalyticsServiceImpl().calculateRankChanges(request, new StreamObserver<>() {
            @Override public void onNext(RankChangesResponse value) { responses.add(value); }
            @Override public void onError(Throwable error) { throw new AssertionError(error); }
            @Override public void onCompleted() { }
        });
        return responses.get(0);
    }
}
