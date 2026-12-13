package bot

import (
	"fmt"
	"testing"

	"additiongame/internal/game"
)

func TestBot_CompleteMatchesEasyAndNormal(t *testing.T) {
	for _, diff := range []Difficulty{DifficultyEasy, DifficultyNormal} {
		t.Run(string(diff), func(t *testing.T) {
			finished := 0
			for seed := uint64(1); seed <= 12; seed++ {
				playerCount := int(seed%3) + 2
				players := make([]game.PlayerConfig, playerCount)
				for i := 0; i < playerCount; i++ {
					players[i] = game.PlayerConfig{
						ID:   game.PlayerID(fmt.Sprintf("bot%d", i+1)),
						Name: fmt.Sprintf("Bot %d", i+1),
					}
				}
				eng, err := game.NewMatch(game.MatchConfig{
					MatchID: fmt.Sprintf("bot-%s-%d", diff, seed),
					Players: players,
				}, seed)
				if err != nil {
					t.Fatalf("NewMatch failed: %v", err)
				}

				rng := game.RNGState{Seed: seed ^ 0x9999, State: seed ^ 0x9999, Algorithm: "splitmix64-v1"}
				for step := 0; step < 600; step++ {
					snap := eng.Snapshot()
					if snap.Status == game.MatchFinished {
						finished++
						break
					}
					actor := snap.Players[snap.TurnIndex].ID
					if snap.Pending != nil {
						actor = snap.Pending.ActorID
					}
					view := eng.ViewFor(actor)
					cmd, err := ChooseAction(view, actor, diff, &rng, fmt.Sprintf("b-%d", step))
					if err != nil {
						t.Fatalf("ChooseAction failed (diff=%s seed=%d step=%d): %v", diff, seed, step, err)
					}
					if _, err := eng.Apply(actor, cmd); err != nil {
						t.Fatalf("Engine.Apply rejected bot action (diff=%s seed=%d step=%d kind=%s): %v", diff, seed, step, cmd.Kind, err)
					}
				}
			}
			if finished == 0 {
				t.Fatalf("expected at least some %s bot matches to finish within 600 steps", diff)
			}
		})
	}
}
