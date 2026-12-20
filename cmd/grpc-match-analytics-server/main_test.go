package main

import "testing"

func TestNewRating(t *testing.T) {
	cases := []struct {
		name   string
		rating int
		winner bool
		want   int
	}{
		{"победитель получает 25", 1490, true, 1515},
		{"проигравший теряет 10", 1200, false, 1190},
		{"рейтинг не бывает меньше нуля", 5, false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, got := newRating(c.rating, c.winner); got != c.want {
				t.Fatalf("получили %d, ожидали %d", got, c.want)
			}
		})
	}
}

func TestRankByRating(t *testing.T) {
	for rating, want := range map[int]string{999: "BRONZE", 1000: "SILVER", 1515: "GOLD", 2100: "PLATINUM", 2500: "DIAMOND"} {
		if got := rankByRating(rating); got != want {
			t.Errorf("рейтинг %d: получили %s, ожидали %s", rating, got, want)
		}
	}
}
