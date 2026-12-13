package main

import (
	"flag"
	"fmt"
	"sort"

	"additiongame/internal/bot"
	"additiongame/internal/game"
)

func main() {
	matches := flag.Int("matches", 100, "number of simulated matches")
	players := flag.Int("players", 2, "players per match (2-4)")
	maxRounds := flag.Uint64("max-rounds", 60, "statistical truncation round limit (not a real draw)")
	baseSeed := flag.Uint64("seed", 1000, "starting seed")
	diffFlag := flag.String("difficulty", "normal", "bot difficulty: easy|normal")
	flag.Parse()

	diff := bot.Difficulty(*diffFlag)
	seatWins := make([]int, *players)
	draws := 0
	truncated := 0
	totalRounds := uint64(0)
	dyingCount := 0
	effectCounts := make(map[string]int)

	for m := 0; m < *matches; m++ {
		seed := *baseSeed + uint64(m)
		pcfg := make([]game.PlayerConfig, *players)
		for i := 0; i < *players; i++ {
			pcfg[i] = game.PlayerConfig{
				ID:   game.PlayerID(fmt.Sprintf("p%d", i+1)),
				Name: fmt.Sprintf("AI-%d", i+1),
			}
		}
		eng, err := game.NewMatch(game.MatchConfig{
			MatchID:       fmt.Sprintf("sim-%d", m),
			Players:       pcfg,
			KeepSeatOrder: true,
		}, seed)
		if err != nil {
			panic(err)
		}

		rng := game.RNGState{Seed: seed ^ 0xabc123, State: seed ^ 0xabc123, Algorithm: "splitmix64-v1"}
		step := 0
		for {
			snap := eng.Snapshot()
			if snap.Status == game.MatchFinished {
				totalRounds += snap.RoundNumber
				if snap.Result.IsDraw {
					draws++
				} else {
					for i, pl := range snap.Players {
						if pl.ID == snap.Result.WinnerID {
							seatWins[i]++
							break
						}
					}
				}
				break
			}
			if snap.RoundNumber > *maxRounds {
				truncated++
				totalRounds += snap.RoundNumber
				break
			}

			actor := snap.Players[snap.TurnIndex].ID
			if snap.Pending != nil {
				actor = snap.Pending.ActorID
			}
			view := eng.ViewFor(actor)
			cmd, err := bot.ChooseAction(view, actor, diff, &rng, fmt.Sprintf("sim-%d-%d", m, step))
			if err != nil {
				panic(err)
			}
			upd, err := eng.Apply(actor, cmd)
			if err != nil {
				panic(err)
			}
			for _, ev := range upd.Events {
				if ev.Type == game.EventPlayerDying {
					dyingCount++
				}
				if ev.Type == game.EventEffectTriggered {
					if p, ok := ev.Payload.(game.EffectTriggeredPayload); ok {
						effectCounts[p.EffectID]++
					}
				}
			}
			step++
		}
	}

	fmt.Printf("=== AdditionGame Balance Simulation ===\n")
	fmt.Printf("Matches: %d | Players: %d | Difficulty: %s | Truncated(>%d rounds): %d | Draws: %d\n",
		*matches, *players, diff, *maxRounds, truncated, draws)
	fmt.Printf("Avg Rounds: %.2f | Dying Events: %d\n", float64(totalRounds)/float64(*matches), dyingCount)
	for i, w := range seatWins {
		fmt.Printf("Seat %d wins: %d (%.1f%%)\n", i+1, w, 100.0*float64(w)/float64(*matches))
	}
	keys := make([]string, 0, len(effectCounts))
	for k := range effectCounts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Printf("Top Effect Triggers:\n")
	for _, k := range keys {
		fmt.Printf("  %-12s: %d\n", k, effectCounts[k])
	}
}
