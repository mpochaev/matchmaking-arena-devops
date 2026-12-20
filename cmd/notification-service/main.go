// Уведомления: пересылает события из RabbitMQ в браузер через Server-Sent Events.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"arena/internal/broker"
	"arena/internal/events"
	"arena/internal/platform"
)

//go:embed index.html
var page []byte

var titles = map[string]string{
	events.PlayerCreated:     "Игрок создан",
	events.LobbyCreated:      "Лобби создано",
	events.LobbyPlayerJoined: "Игрок вошел в лобби",
	events.LobbyFormed:       "Лобби сформировано",
	events.MatchProgress:     "Событие матча",
	events.MatchFinished:     "Матч завершен",
	events.MatchEnriched:     "Рейтинг пересчитан",
}

// hub хранит открытые вкладки браузера.
type hub struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
}

func (h *hub) broadcast(message []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for client := range h.clients {
		select {
		case client <- message:
		default: // вкладка не успевает читать: пропускаем, чтобы не задерживать остальных
		}
	}
}

func (h *hub) stream(w http.ResponseWriter, r *http.Request) {
	client := make(chan []byte, 32)
	h.mu.Lock()
	h.clients[client] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, client)
		h.mu.Unlock()
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	controller := http.NewResponseController(w)
	fmt.Fprint(w, ": connected\n\n")
	_ = controller.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case message := <-client:
			fmt.Fprintf(w, "data: %s\n\n", message)
			_ = controller.Flush()
		}
	}
}

func main() {
	platform.InitTracing("notification-service")
	h := &hub{clients: map[chan []byte]struct{}{}}

	rabbit := broker.Connect("notification-service")
	rabbit.Consume("q.matchmaking.notifications.all", "#", func(_ context.Context, envelope events.Envelope) error {
		var info events.Info
		if err := json.Unmarshal(envelope.Payload, &info); err != nil {
			return err
		}
		message, err := json.Marshal(map[string]any{
			"title": titles[envelope.Metadata.EventType], "description": info.Summary,
			"eventType": envelope.Metadata.EventType, "receivedAt": time.Now(),
		})
		if err != nil {
			return err
		}
		h.broadcast(message)
		return nil
	})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /events", h.stream)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	platform.Run("8084", mux)
}
