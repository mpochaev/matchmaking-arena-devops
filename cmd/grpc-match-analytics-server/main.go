// gRPC-сервер расчёта рейтинга: победителю +25, остальным -10.
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"

	"github.com/grpc-ecosystem/go-grpc-middleware/providers/prometheus"
	prom "github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"

	"arena/internal/platform"
	"arena/proto"
)

type server struct {
	proto.UnimplementedMatchRankEnrichmentServer
}

func (server) CalculateRankChanges(_ context.Context, request *proto.CalculateRankChangesRequest) (*proto.RankChangesResponse, error) {
	response := &proto.RankChangesResponse{MatchId: request.MatchId, WinnerNickname: request.WinnerNickname}
	var summary []string
	for _, player := range request.Players {
		delta, rating := newRating(int(player.Rating), player.Winner)
		response.Changes = append(response.Changes, &proto.PlayerRankChange{
			PlayerId: player.PlayerId, Nickname: player.Nickname,
			OldRating: player.Rating, Delta: int32(delta), NewRating: int32(rating),
			OldRank: player.Rank, NewRank: rankByRating(rating),
		})
		summary = append(summary, fmt.Sprintf("%s %+d до %d (%s)", player.Nickname, delta, rating, rankByRating(rating)))
	}
	response.Summary = strings.Join(summary, "; ")
	log.Printf("рейтинг посчитан: матч %s, %s", request.MatchId, response.Summary)
	return response, nil
}

func newRating(rating int, winner bool) (delta, result int) {
	delta = -10
	if winner {
		delta = 25
	}
	return delta, max(0, rating+delta)
}

func rankByRating(rating int) string {
	switch {
	case rating < 1000:
		return "BRONZE"
	case rating < 1500:
		return "SILVER"
	case rating < 2000:
		return "GOLD"
	case rating < 2500:
		return "PLATINUM"
	}
	return "DIAMOND"
}

func main() {
	platform.InitTracing("grpc-match-analytics-server")

	metrics := prometheus.NewServerMetrics(prometheus.WithServerHandlingTimeHistogram())
	prom.MustRegister(metrics)

	listener, err := net.Listen("tcp", ":9090")
	if err != nil {
		log.Fatal(err)
	}
	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),          // трассировка
		grpc.UnaryInterceptor(metrics.UnaryServerInterceptor()), // метрики
	)
	proto.RegisterMatchRankEnrichmentServer(grpcServer, server{})
	go func() { log.Fatal(grpcServer.Serve(listener)) }()
	log.Print("gRPC-сервер слушает порт 9090")

	platform.Run("8083", http.NewServeMux())
}
