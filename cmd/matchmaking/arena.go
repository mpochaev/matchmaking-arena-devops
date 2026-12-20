package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"arena/internal/broker"
	"arena/internal/events"
)

const playersPerMatch = 5

var errNotFound = errors.New("не найдено")

type player struct {
	ID       string `json:"id"`
	Nickname string `json:"nickname"`
	Rating   int    `json:"rating"`
	Region   string `json:"region"`
}

type lobby struct {
	ID        string   `json:"id"`
	Mode      string   `json:"mode"`
	Region    string   `json:"region"`
	Status    string   `json:"status"` // WAITING или FORMED
	PlayerIDs []string `json:"playerIds"`
	MatchID   string   `json:"matchId,omitempty"`
}

type match struct {
	ID        string    `json:"id"`
	LobbyID   string    `json:"lobbyId"`
	Mode      string    `json:"mode"`
	Region    string    `json:"region"`
	Status    string    `json:"status"` // IN_PROGRESS или FINISHED
	PlayerIDs []string  `json:"playerIds"`
	Winner    string    `json:"winner,omitempty"`
	Log       []string  `json:"log"`
	CreatedAt time.Time `json:"createdAt"`
}

// arena хранит всё в памяти, как и исходный проект: базы данных нет намеренно.
type arena struct {
	mu                       sync.RWMutex
	players                  map[string]*player
	lobbies                  []*lobby
	matches                  []*match
	publish                  func(ctx context.Context, eventType string, payload any)
	minDuration, maxDuration time.Duration
}

func newArena(publish func(context.Context, string, any), minDuration, maxDuration time.Duration) *arena {
	return &arena{players: map[string]*player{}, publish: publish, minDuration: minDuration, maxDuration: max(minDuration, maxDuration)}
}

func (a *arena) createPlayer(ctx context.Context, nickname string, rating int, region string) player {
	p := player{ID: broker.NewID(), Nickname: nickname, Rating: rating, Region: region}
	a.mu.Lock()
	stored := p
	a.players[p.ID] = &stored
	a.mu.Unlock()
	a.publish(ctx, events.PlayerCreated, events.Info{Summary: fmt.Sprintf("%s создан, рейтинг %d, регион %s", nickname, rating, region)})
	return p
}

// join ставит игрока в ожидающее лобби; пятый игрок запускает матч.
func (a *arena) join(ctx context.Context, playerID, mode, region string) (lobby, error) {
	a.mu.Lock()
	p, ok := a.players[playerID]
	if !ok {
		a.mu.Unlock()
		return lobby{}, fmt.Errorf("игрок %s: %w", playerID, errNotFound)
	}
	var target *lobby
	for _, l := range a.lobbies {
		if l.Status != "WAITING" {
			continue
		}
		if slices.Contains(l.PlayerIDs, playerID) {
			a.mu.Unlock()
			return lobby{}, fmt.Errorf("игрок %s уже ждёт в лобби", p.Nickname)
		}
		if target == nil && l.Mode == mode && l.Region == region {
			target = l
		}
	}
	created := target == nil
	if created {
		target = &lobby{ID: broker.NewID(), Mode: mode, Region: region, Status: "WAITING"}
		a.lobbies = append(a.lobbies, target)
	}
	target.PlayerIDs = append(target.PlayerIDs, playerID)
	nickname, count := p.Nickname, len(target.PlayerIDs)

	var started *match
	if count == playersPerMatch {
		started = &match{ID: broker.NewID(), LobbyID: target.ID, Mode: mode, Region: region,
			Status: "IN_PROGRESS", PlayerIDs: slices.Clone(target.PlayerIDs), CreatedAt: time.Now()}
		target.Status, target.MatchID = "FORMED", started.ID
		a.matches = append(a.matches, started)
	}
	result := *target
	result.PlayerIDs = slices.Clone(target.PlayerIDs)
	a.mu.Unlock()

	if created {
		a.publish(ctx, events.LobbyCreated, events.Info{Summary: fmt.Sprintf("Лобби %s/%s создано", mode, region)})
	}
	a.publish(ctx, events.LobbyPlayerJoined, events.Info{Summary: fmt.Sprintf("%s вошел в лобби (%d/%d)", nickname, count, playersPerMatch)})
	if started != nil {
		a.publish(ctx, events.LobbyFormed, events.Info{Summary: fmt.Sprintf("Лобби %s/%s собрано, матч %s начался", mode, region, started.ID)})
		go a.play(started.ID)
	}
	return result, nil
}

// play имитирует ход матча: несколько событий, затем случайный победитель.
func (a *arena) play(matchID string) {
	duration := a.minDuration
	if spread := a.maxDuration - a.minDuration; spread > 0 {
		duration += rand.N(spread)
	}
	const steps = 5
	for range steps - 1 {
		time.Sleep(duration / steps)
		a.progress(matchID)
	}
	time.Sleep(duration / steps)
	a.finish(matchID)
}

func (a *arena) progress(matchID string) {
	actions := []string{"попал по сопернику", "увернулся от атаки", "нашел полезный предмет", "получил урон от зоны", "использовал аптечку"}
	a.mu.Lock()
	m := a.findMatch(matchID)
	line := a.players[m.PlayerIDs[rand.IntN(len(m.PlayerIDs))]].Nickname + " " + actions[rand.IntN(len(actions))]
	m.Log = append(m.Log, line)
	a.mu.Unlock()
	a.publish(context.Background(), events.MatchProgress, events.Info{Summary: "Матч " + matchID + ": " + line})
}

func (a *arena) finish(matchID string) {
	a.mu.Lock()
	m := a.findMatch(matchID)
	winner := a.players[m.PlayerIDs[rand.IntN(len(m.PlayerIDs))]]
	m.Status, m.Winner = "FINISHED", winner.Nickname
	finished := events.Finished{MatchID: m.ID, Mode: m.Mode, Region: m.Region, WinnerID: winner.ID, WinnerNickname: winner.Nickname,
		Summary: "Матч " + m.ID + " завершен, победитель " + winner.Nickname}
	for _, id := range m.PlayerIDs {
		p := a.players[id]
		finished.Players = append(finished.Players, events.Player{ID: p.ID, Nickname: p.Nickname, Rating: p.Rating})
	}
	a.mu.Unlock()
	a.publish(context.Background(), events.MatchFinished, finished)
}

func (a *arena) applyRatings(changes []events.RankChange) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, change := range changes {
		if p, ok := a.players[change.PlayerID]; ok {
			p.Rating = change.NewRating
		}
	}
	log.Printf("рейтинг обновлён у %d игроков", len(changes))
}

// findMatch вызывается только под блокировкой.
func (a *arena) findMatch(id string) *match {
	for i := len(a.matches) - 1; i >= 0; i-- {
		if a.matches[i].ID == id {
			return a.matches[i]
		}
	}
	return nil
}

func (a *arena) player(id string) (player, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if p, ok := a.players[id]; ok {
		return *p, nil
	}
	return player{}, fmt.Errorf("игрок %s: %w", id, errNotFound)
}

func (a *arena) match(id string) (match, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if m := a.findMatch(id); m != nil {
		return copyMatch(m), nil
	}
	return match{}, fmt.Errorf("матч %s: %w", id, errNotFound)
}

func copyMatch(m *match) match {
	result := *m
	result.Log = slices.Clone(m.Log)
	return result
}

type listPage struct {
	Content any            `json:"content"`
	Page    map[string]int `json:"page"`
}

func (a *arena) listPlayers(region string, size int) listPage {
	a.mu.RLock()
	defer a.mu.RUnlock()
	result, total := []player{}, 0
	for _, p := range a.players {
		if region != "" && p.Region != region {
			continue
		}
		total++
		if len(result) < size {
			result = append(result, *p)
		}
	}
	return listPage{result, map[string]int{"totalElements": total}}
}

func (a *arena) listLobbies(size int) listPage {
	a.mu.RLock()
	defer a.mu.RUnlock()
	result := []lobby{}
	for i := len(a.lobbies) - 1; i >= 0 && len(result) < size; i-- {
		l := *a.lobbies[i]
		l.PlayerIDs = slices.Clone(l.PlayerIDs)
		result = append(result, l)
	}
	return listPage{result, map[string]int{"totalElements": len(a.lobbies)}}
}

func (a *arena) listMatches(status string, size int) listPage {
	a.mu.RLock()
	defer a.mu.RUnlock()
	result, total := []match{}, 0
	for i := len(a.matches) - 1; i >= 0; i-- {
		if status != "" && a.matches[i].Status != status {
			continue
		}
		total++
		if len(result) < size {
			result = append(result, copyMatch(a.matches[i]))
		}
	}
	return listPage{result, map[string]int{"totalElements": total}}
}

type stats struct{ players, waiting, active, finished int }

func (a *arena) stats() stats {
	a.mu.RLock()
	defer a.mu.RUnlock()
	s := stats{players: len(a.players)}
	for _, l := range a.lobbies {
		if l.Status == "WAITING" {
			s.waiting++
		}
	}
	for _, m := range a.matches {
		if m.Status == "FINISHED" {
			s.finished++
		} else {
			s.active++
		}
	}
	return s
}
