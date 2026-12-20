package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"arena/internal/events"
)

// Пятый игрок запускает матч, матч заканчивается событием match.finished.
func TestFivePlayersStartAndFinishMatch(t *testing.T) {
	var mu sync.Mutex
	published := map[string]int{}
	finished := make(chan events.Finished, 1)
	a := newArena(func(_ context.Context, eventType string, payload any) {
		mu.Lock()
		published[eventType]++
		mu.Unlock()
		if f, ok := payload.(events.Finished); ok {
			finished <- f
		}
	}, 10*time.Millisecond, 10*time.Millisecond)

	ctx := context.Background()
	var last lobby
	for _, name := range []string{"Anna", "Boris", "Vera", "Gleb", "Dina"} {
		if last.MatchID != "" {
			t.Fatal("матч начался раньше пятого игрока")
		}
		p := a.createPlayer(ctx, name, 1200, "RU")
		var err error
		if last, err = a.join(ctx, p.ID, "SURVIVAL", "RU"); err != nil {
			t.Fatal(err)
		}
	}
	if last.Status != "FORMED" || last.MatchID == "" {
		t.Fatalf("матч не начался: %+v", last)
	}
	select {
	case f := <-finished:
		if len(f.Players) != 5 || f.WinnerID == "" {
			t.Fatalf("неверный итог матча: %+v", f)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("матч не закончился")
	}
	mu.Lock()
	defer mu.Unlock()
	if published[events.LobbyCreated] != 1 || published[events.LobbyPlayerJoined] != 5 {
		t.Fatalf("события: %v", published)
	}
}

func TestUnknownPlayerCannotJoin(t *testing.T) {
	a := newArena(func(context.Context, string, any) {}, 0, 0)
	if _, err := a.join(context.Background(), "нет такого", "SURVIVAL", "RU"); !errors.Is(err, errNotFound) {
		t.Fatalf("ожидали errNotFound, получили %v", err)
	}
}
