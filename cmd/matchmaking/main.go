// Основной сервис: REST API игроков, лобби и матчей, а также стартовая страница.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"arena/internal/broker"
	"arena/internal/events"
	"arena/internal/platform"
)

//go:embed index.html
var page []byte

func main() {
	platform.InitTracing("matchmaking")

	rabbit := broker.Connect("matchmaking")
	a := newArena(rabbit.Publish,
		time.Duration(platform.EnvInt("MATCH_MIN_SECONDS", 60))*time.Second,
		time.Duration(platform.EnvInt("MATCH_MAX_SECONDS", 120))*time.Second)
	registerMetrics(a)

	// после матча приходит новый рейтинг игроков
	rabbit.Consume("q.matchmaking.players.match-enriched", events.MatchEnriched,
		func(_ context.Context, envelope events.Envelope) error {
			var enriched events.Enriched
			if err := json.Unmarshal(envelope.Payload, &enriched); err != nil {
				return err
			}
			a.applyRatings(enriched.Changes)
			return nil
		})

	mux := http.NewServeMux()
	platform.Handle(mux, "GET", "/api/players", func(w http.ResponseWriter, r *http.Request) {
		platform.JSON(w, http.StatusOK, a.listPlayers(r.URL.Query().Get("region"), size(r)))
	})
	platform.Handle(mux, "POST", "/api/players", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Nickname string `json:"nickname"`
			Rating   int    `json:"rating"`
			Region   string `json:"region"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Nickname == "" {
			fail(w, http.StatusBadRequest, "нужны поля nickname, rating, region")
			return
		}
		platform.JSON(w, http.StatusCreated, a.createPlayer(r.Context(), request.Nickname, request.Rating, request.Region))
	})
	platform.Handle(mux, "GET", "/api/players/{id}", func(w http.ResponseWriter, r *http.Request) {
		player, err := a.player(r.PathValue("id"))
		respond(w, player, err)
	})
	platform.Handle(mux, "GET", "/api/lobbies", func(w http.ResponseWriter, r *http.Request) {
		platform.JSON(w, http.StatusOK, a.listLobbies(size(r)))
	})
	platform.Handle(mux, "POST", "/api/lobbies/join", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			PlayerID string `json:"playerId"`
			Mode     string `json:"mode"`
			Region   string `json:"region"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			fail(w, http.StatusBadRequest, "нужны поля playerId, mode, region")
			return
		}
		lobby, err := a.join(r.Context(), request.PlayerID, request.Mode, request.Region)
		respond(w, lobby, err)
	})
	platform.Handle(mux, "GET", "/api/matches", func(w http.ResponseWriter, r *http.Request) {
		platform.JSON(w, http.StatusOK, a.listMatches(r.URL.Query().Get("status"), size(r)))
	})
	platform.Handle(mux, "GET", "/api/matches/{id}", func(w http.ResponseWriter, r *http.Request) {
		match, err := a.match(r.PathValue("id"))
		respond(w, match, err)
	})

	mux.HandleFunc("GET /info", func(w http.ResponseWriter, _ *http.Request) {
		platform.JSON(w, http.StatusOK, map[string]any{
			"version":       platform.Env("APP_VERSION", "local"),
			"notifications": platform.EnvInt("NOTIFY_PORT", 8084),
			"grafana":       platform.EnvInt("GRAFANA_PORT", 3000),
			"jenkins":       platform.EnvInt("JENKINS_PORT", 8090),
			"rabbit":        platform.EnvInt("RABBIT_UI_PORT", 15672),
			"prometheus":    platform.EnvInt("PROMETHEUS_PORT", 9090),
		})
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	platform.Run("8080", mux)
}

// registerMetrics добавляет бизнес-метрики для Grafana.
func registerMetrics(a *arena) {
	gauge := func(name, help string, value func(stats) int) {
		promauto.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help},
			func() float64 { return float64(value(a.stats())) })
	}
	gauge("matchmaking_players", "Игроков всего.", func(s stats) int { return s.players })
	gauge("matchmaking_lobbies_waiting", "Лобби ждут игроков.", func(s stats) int { return s.waiting })
	gauge("matchmaking_matches_active", "Матчей идёт сейчас.", func(s stats) int { return s.active })
	gauge("matchmaking_matches_finished", "Матчей завершено.", func(s stats) int { return s.finished })
}

func size(r *http.Request) int {
	if n, err := strconv.Atoi(r.URL.Query().Get("size")); err == nil && n > 0 {
		return min(n, 100)
	}
	return 20
}

func respond(w http.ResponseWriter, body any, err error) {
	switch {
	case errors.Is(err, errNotFound):
		fail(w, http.StatusNotFound, err.Error())
	case err != nil:
		fail(w, http.StatusConflict, err.Error())
	default:
		platform.JSON(w, http.StatusOK, body)
	}
}

func fail(w http.ResponseWriter, status int, message string) {
	platform.JSON(w, status, map[string]string{"error": message})
}
