// Package events описывает события, которыми сервисы обмениваются через RabbitMQ.
package events

import (
	"encoding/json"
	"time"
)

// Exchange: общий topic exchange, ключ маршрутизации совпадает с типом события.
const Exchange = "matchmaking.events"

// Типы событий.
const (
	PlayerCreated     = "player.created"
	LobbyCreated      = "lobby.created"
	LobbyPlayerJoined = "lobby.player-joined"
	LobbyFormed       = "lobby.formed"
	MatchProgress     = "match.progress"
	MatchFinished     = "match.finished"
	MatchEnriched     = "match.enriched"
)

// Envelope: конверт события. Metadata нужна инфраструктуре, Payload это бизнес-данные.
type Envelope struct {
	Metadata Metadata        `json:"metadata"`
	Payload  json.RawMessage `json:"payload"`
}

type Metadata struct {
	EventID   string    `json:"eventId"`
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"`
	EventType string    `json:"eventType"`
}

// Player: игрок внутри события match.finished.
type Player struct {
	ID       string `json:"playerId"`
	Nickname string `json:"nickname"`
	Rating   int    `json:"rating"`
	Rank     string `json:"rank"`
}

// Finished: матч закончился, рейтинг ещё не пересчитан.
type Finished struct {
	MatchID        string   `json:"matchId"`
	Mode           string   `json:"mode"`
	Region         string   `json:"region"`
	Players        []Player `json:"players"`
	WinnerID       string   `json:"winnerPlayerId"`
	WinnerNickname string   `json:"winnerNickname"`
	Summary        string   `json:"summary"`
}

// RankChange: новый рейтинг игрока, посчитанный gRPC-сервером.
type RankChange struct {
	PlayerID  string `json:"playerId"`
	Nickname  string `json:"nickname"`
	NewRating int    `json:"newRating"`
	NewRank   string `json:"newRank"`
}

// Enriched: рейтинг после матча пересчитан.
type Enriched struct {
	MatchID string       `json:"matchId"`
	Changes []RankChange `json:"changes"`
	Summary string       `json:"summary"`
}

// Info: события, для которых достаточно текста (игрок создан, лобби собрано и так далее).
type Info struct {
	Summary string `json:"summary"`
}
