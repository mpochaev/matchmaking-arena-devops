// Журнал: записывает все события системы и считает их по типам.
package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"arena/internal/broker"
	"arena/internal/events"
	"arena/internal/platform"
)

const keepEntries = 200

type entry struct {
	events.Metadata
	Summary string `json:"summary"`
}

func main() {
	platform.InitTracing("match-log-service")

	counter := promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "matchmaking_events_total", Help: "События по типам.",
	}, []string{"type"})

	var mu sync.Mutex
	var entries []entry

	rabbit := broker.Connect("match-log-service")
	rabbit.Consume("q.matchmaking.match-log.events", "#", func(_ context.Context, envelope events.Envelope) error {
		var info events.Info // поле summary есть у всех событий
		if err := json.Unmarshal(envelope.Payload, &info); err != nil {
			return err
		}
		counter.WithLabelValues(envelope.Metadata.EventType).Inc()
		log.Printf("[ЖУРНАЛ] %s | %s", envelope.Metadata.EventType, info.Summary)

		mu.Lock()
		defer mu.Unlock()
		entries = append([]entry{{envelope.Metadata, info.Summary}}, entries...)
		entries = entries[:min(len(entries), keepEntries)]
		return nil
	})

	mux := http.NewServeMux()
	platform.Handle(mux, "GET", "/api/match-log", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		platform.JSON(w, http.StatusOK, map[string]any{"showing": len(entries), "entries": entries})
	})
	platform.Run("8081", mux)
}
