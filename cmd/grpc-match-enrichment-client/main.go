// Мост между RabbitMQ и gRPC: получает match.finished, вызывает расчёт рейтинга, публикует match.enriched.
package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"arena/internal/broker"
	"arena/internal/events"
	"arena/internal/platform"
	"arena/proto"
)

func main() {
	platform.InitTracing("grpc-match-enrichment-client")

	conn, err := grpc.NewClient(platform.Env("GRPC_ADDRESS", "localhost:9090"),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		log.Fatal(err)
	}
	analytics := proto.NewMatchRankEnrichmentClient(conn)

	rabbit := broker.Connect("grpc-match-enrichment-client")
	rabbit.Consume("q.matchmaking.enrichment.match-finished", events.MatchFinished,
		func(ctx context.Context, envelope events.Envelope) error {
			var finished events.Finished
			if err := json.Unmarshal(envelope.Payload, &finished); err != nil {
				return err
			}
			request := &proto.CalculateRankChangesRequest{
				MatchId: finished.MatchID, Mode: finished.Mode, Region: finished.Region,
				WinnerPlayerId: finished.WinnerID, WinnerNickname: finished.WinnerNickname,
			}
			for _, player := range finished.Players {
				request.Players = append(request.Players, &proto.MatchPlayer{
					PlayerId: player.ID, Nickname: player.Nickname, Rating: int32(player.Rating),
					Rank: player.Rank, Winner: player.ID == finished.WinnerID,
				})
			}
			callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			response, err := analytics.CalculateRankChanges(callCtx, request)
			if err != nil {
				return err
			}
			enriched := events.Enriched{MatchID: response.MatchId, Summary: "Рейтинг пересчитан: " + response.Summary}
			for _, change := range response.Changes {
				enriched.Changes = append(enriched.Changes, events.RankChange{
					PlayerID: change.PlayerId, Nickname: change.Nickname,
					NewRating: int(change.NewRating), NewRank: change.NewRank,
				})
			}
			rabbit.Publish(ctx, events.MatchEnriched, enriched)
			log.Printf("матч %s: рейтинг пересчитан", response.MatchId)
			return nil
		})

	platform.Run("8082", http.NewServeMux())
}
