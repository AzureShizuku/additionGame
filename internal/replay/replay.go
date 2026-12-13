package replay

import (
	"fmt"

	"additiongame/internal/game"
	"additiongame/internal/storage"
)

// ReplayFrame represents a single verified step in a replay timeline.
type ReplayFrame struct {
	Version   uint64        `json:"version"`
	StateHash string        `json:"stateHash"`
	View      game.GameView `json:"view"`
	Events    []game.Event  `json:"events"`
}

// ReplayTimeline is the verified playback sequence returned to the UI.
type ReplayTimeline struct {
	MatchID      string        `json:"matchId"`
	RuleVersion  string        `json:"ruleVersion"`
	Verified     bool          `json:"verified"`
	Warning      string        `json:"warning,omitempty"`
	Frames       []ReplayFrame `json:"frames"`
	SavedEvents  []game.Event  `json:"savedEvents,omitempty"`
}

// VerifyAndReplay deterministically re-executes all recorded commands from InitialState
// and verifies the canonical state hash at every version (Section 11.3).
func VerifyAndReplay(arch storage.MatchArchive) (ReplayTimeline, error) {
	tl := ReplayTimeline{
		MatchID:     arch.MatchID,
		RuleVersion: arch.RuleVersion,
		SavedEvents: arch.Events,
	}

	// Section 11.3: rule version mismatch allows reading saved events only, never wrong re-execution.
	if arch.RuleVersion != game.RuleVersion {
		tl.Verified = false
		tl.Warning = fmt.Sprintf("规则版本不匹配（归档 %s，当前 %s），仅展示已保存事件日志", arch.RuleVersion, game.RuleVersion)
		return tl, nil
	}

	eng, err := game.RestoreMatch(arch.InitialState, nil)
	if err != nil {
		return ReplayTimeline{}, fmt.Errorf("restore initial state: %w", err)
	}
	initHash, err := eng.Snapshot().CanonicalHash()
	if err != nil {
		return ReplayTimeline{}, err
	}

	var initEvents []game.Event
	for _, ev := range arch.Events {
		if ev.Version == 0 {
			initEvents = append(initEvents, ev)
		}
	}

	tl.Frames = append(tl.Frames, ReplayFrame{
		Version:   0,
		StateHash: initHash,
		View:      eng.ViewFor(""),
		Events:    initEvents,
	})

	for _, sc := range arch.Commands {
		upd, err := eng.Apply(sc.ActorID, sc.Command)
		if err != nil {
			return ReplayTimeline{}, fmt.Errorf("replay failed at v%d (%s): %w", sc.Version, sc.Command.Kind, err)
		}
		actualHash, err := eng.Snapshot().CanonicalHash()
		if err != nil {
			return ReplayTimeline{}, err
		}
		if sc.StateHash != "" && actualHash != sc.StateHash {
			return ReplayTimeline{}, fmt.Errorf("replay hash mismatch at v%d: got %s, want %s", sc.Version, actualHash, sc.StateHash)
		}
		tl.Frames = append(tl.Frames, ReplayFrame{
			Version:   upd.Version,
			StateHash: actualHash,
			View:      eng.ViewFor(""),
			Events:    upd.Events,
		})
	}

	tl.Verified = true
	return tl, nil
}
