package session

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"

	"additiongame/internal/bot"
	"additiongame/internal/game"
)

// ErrCommandIDConflict is returned when the same (actorId, commandId) is reused with a different payload.
const ErrCommandIDConflict game.ErrorCode = "COMMAND_ID_CONFLICT"

// SessionUpdate is emitted to subscribers (such as Wails GameService) on every accepted command.
type SessionUpdate struct {
	SessionID    string           `json:"sessionId"`
	MatchID      string           `json:"matchId"`
	Version      uint64           `json:"version"`
	FromEventSeq uint64           `json:"fromEventSeq"`
	ToEventSeq   uint64           `json:"toEventSeq"`
	Events       []game.Event     `json:"events"`
	View         game.GameView    `json:"view"`
	ActiveActor  game.PlayerID    `json:"activeActorId"`
}

type idemKey struct {
	ActorID   game.PlayerID
	CommandID string
}

type idemRecord struct {
	PayloadHash string
	Update      game.Update
}

// LocalSession hosts a single in-process hotseat match backed by the authoritative Go Engine.
// TurnRecorder is an optional persistence hook invoked after each accepted command (Section 11.2).
type TurnRecorder func(actor game.PlayerID, cmd game.Command, events []game.Event, nextState game.GameState)

type LocalSession struct {
	mu          sync.Mutex
	sessionID   string
	engine      *game.Engine
	events      []game.Event
	idempotency map[idemKey]idemRecord
	nextSubID   int
	subscribers map[int]func(SessionUpdate)
	bots        map[game.PlayerID]bot.Difficulty
	botRNG      game.RNGState
	recorder    TurnRecorder
}

// NewLocalSession initializes a local hotseat session with the given MatchConfig and deterministic seed.
func NewLocalSession(sessionID string, cfg game.MatchConfig, seed uint64) (*LocalSession, error) {
	eng, err := game.NewMatch(cfg, seed)
	if err != nil {
		return nil, err
	}
	initEvents := eng.InitEvents()
	return &LocalSession{
		sessionID:   sessionID,
		engine:      eng,
		events:      initEvents,
		idempotency: make(map[idemKey]idemRecord),
		subscribers: make(map[int]func(SessionUpdate)),
		bots:        make(map[game.PlayerID]bot.Difficulty),
		botRNG:      game.RNGState{Seed: seed ^ 0x13579, State: seed ^ 0x13579, Algorithm: "splitmix64-v1"},
	}, nil
}

// SetRecorder attaches an optional persistence recorder invoked after every accepted command.
func (s *LocalSession) SetRecorder(rec TurnRecorder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recorder = rec
}

// ConfigureBots marks specific PlayerIDs as AI-controlled and immediately steps any opening bot turns.
func (s *LocalSession) ConfigureBots(bots map[game.PlayerID]bot.Difficulty) {
	s.mu.Lock()
	s.bots = make(map[game.PlayerID]bot.Difficulty, len(bots))
	for k, v := range bots {
		s.bots[k] = v
	}
	notifs := s.driveBotsLocked()
	subs := s.snapshotSubsLocked()
	s.mu.Unlock()

	for _, n := range notifs {
		for _, fn := range subs {
			fn(n)
		}
	}
}

func (s *LocalSession) snapshotSubsLocked() []func(SessionUpdate) {
	subs := make([]func(SessionUpdate), 0, len(s.subscribers))
	for _, fn := range s.subscribers {
		subs = append(subs, fn)
	}
	return subs
}

func (s *LocalSession) driveBotsLocked() []SessionUpdate {
	var notifs []SessionUpdate
	for steps := 0; steps < 64; steps++ {
		snap := s.engine.Snapshot()
		if snap.Status != game.MatchRunning {
			break
		}
		actor := s.activeActorLocked()
		diff, isBot := s.bots[actor]
		if !isBot {
			break
		}
		view := s.engine.ViewFor(actor)
		cmd, err := bot.ChooseAction(view, actor, diff, &s.botRNG, fmt.Sprintf("local-bot-%d-%d", snap.Version, steps))
		if err != nil {
			break
		}
		upd, err := s.engine.Apply(actor, cmd)
		if err != nil {
			break
		}
		nextActor := s.activeActorLocked()
		upd.View = s.engine.ViewFor(nextActor)
		s.events = append(s.events, upd.Events...)
		if s.recorder != nil {
			s.recorder(actor, cmd, upd.Events, s.engine.Snapshot())
		}
		notifs = append(notifs, SessionUpdate{
			SessionID:    s.sessionID,
			MatchID:      upd.MatchID,
			Version:      upd.Version,
			FromEventSeq: upd.FromEventSeq,
			ToEventSeq:   upd.ToEventSeq,
			Events:       append([]game.Event(nil), upd.Events...),
			View:         upd.View,
			ActiveActor:  nextActor,
		})
	}
	return notifs
}

func (s *LocalSession) SessionID() string {
	return s.sessionID
}

func (s *LocalSession) activeActorLocked() game.PlayerID {
	snap := s.engine.Snapshot()
	if snap.Pending != nil {
		return snap.Pending.ActorID
	}
	if snap.TurnIndex >= 0 && snap.TurnIndex < len(snap.Players) {
		return snap.Players[snap.TurnIndex].ID
	}
	return ""
}

// ActiveActorID returns the player currently expected to act (Pending.ActorID if pending, else CurrentPlayerID).
func (s *LocalSession) ActiveActorID() game.PlayerID {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeActorLocked()
}

// View returns the authoritative GameView projected for the current hotseat active actor.
func (s *LocalSession) View() game.GameView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.engine.ViewFor(s.activeActorLocked())
}

// Events returns a copy of all emitted events from match start (version 0) to the latest version.
func (s *LocalSession) Events() []game.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]game.Event, len(s.events))
	copy(out, s.events)
	return out
}

// Snapshot returns a deep copy of the authoritative GameState.
func (s *LocalSession) Snapshot() game.GameState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.engine.Snapshot()
}

// PreviewTouch computes a read-only touch preview for the current active actor.
func (s *LocalSession) PreviewTouch(src, dst game.CounterRef) (game.TouchPreview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.engine.PreviewTouch(s.activeActorLocked(), src, dst)
}

// Subscribe registers a listener invoked whenever a new command is accepted.
// Returns an unsubscribe function.
func (s *LocalSession) Subscribe(fn func(SessionUpdate)) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextSubID++
	id := s.nextSubID
	s.subscribers[id] = fn
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.subscribers, id)
	}
}

func hashCommandPayload(cmd game.Command) (string, error) {
	// Exclude ExpectedVersion so idempotent retries with the same commandId/kind/payload match cleanly.
	normalized := struct {
		MatchID        string                      `json:"matchId"`
		Kind           game.CommandKind            `json:"kind"`
		Touch          *game.TouchPayload          `json:"touch,omitempty"`
		UseWine        *game.UseWinePayload        `json:"useWine,omitempty"`
		SelectTargets  *game.SelectTargetsPayload  `json:"selectTargets,omitempty"`
		AllocateDamage *game.AllocateDamagePayload `json:"allocateDamage,omitempty"`
		SelectCounter  *game.SelectCounterPayload  `json:"selectCounter,omitempty"`
		RescueWine     *game.RescueWinePayload     `json:"rescueWine,omitempty"`
		PassRescue     *game.PassRescuePayload     `json:"passRescue,omitempty"`
	}{
		MatchID:        cmd.MatchID,
		Kind:           cmd.Kind,
		Touch:          cmd.Touch,
		UseWine:        cmd.UseWine,
		SelectTargets:  cmd.SelectTargets,
		AllocateDamage: cmd.AllocateDamage,
		SelectCounter:  cmd.SelectCounter,
		RescueWine:     cmd.RescueWine,
		PassRescue:     cmd.PassRescue,
	}
	b, err := json.Marshal(normalized)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// SubmitCommand applies a command on behalf of the current hotseat active actor,
// enforcing per-(actorId, commandId) idempotency and notifying subscribers on fresh commits.
func (s *LocalSession) SubmitCommand(cmd game.Command) (game.Update, bool, error) {
	s.mu.Lock()
	actor := s.activeActorLocked()
	payloadHash, err := hashCommandPayload(cmd)
	if err != nil {
		s.mu.Unlock()
		return game.Update{}, false, err
	}

	if cmd.CommandID != "" {
		// Check idempotency across any previously accepted actor for this commandId.
		key := idemKey{ActorID: actor, CommandID: cmd.CommandID}
		if rec, ok := s.idempotency[key]; ok {
			s.mu.Unlock()
			if rec.PayloadHash != payloadHash {
				return game.Update{}, false, &game.GameError{
					Code:    ErrCommandIDConflict,
					Message: fmt.Sprintf("commandId %q reused with different payload", cmd.CommandID),
				}
			}
			return rec.Update, true, nil
		}
	}

	upd, err := s.engine.Apply(actor, cmd)
	if err != nil {
		s.mu.Unlock()
		return game.Update{}, false, err
	}

	// Project view for the NEW active actor after the command (important for hotseat handoff!).
	nextActor := s.activeActorLocked()
	upd.View = s.engine.ViewFor(nextActor)
	upd.Pending = upd.View.Pending
	upd.LegalActions = upd.View.LegalActions

	s.events = append(s.events, upd.Events...)
	if s.recorder != nil {
		s.recorder(actor, cmd, upd.Events, s.engine.Snapshot())
	}
	if cmd.CommandID != "" {
		s.idempotency[idemKey{ActorID: actor, CommandID: cmd.CommandID}] = idemRecord{
			PayloadHash: payloadHash,
			Update:      upd,
		}
	}

	notif := SessionUpdate{
		SessionID:    s.sessionID,
		MatchID:      upd.MatchID,
		Version:      upd.Version,
		FromEventSeq: upd.FromEventSeq,
		ToEventSeq:   upd.ToEventSeq,
		Events:       append([]game.Event(nil), upd.Events...),
		View:         upd.View,
		ActiveActor:  nextActor,
	}
	subs := s.snapshotSubsLocked()
	botNotifs := s.driveBotsLocked()
	s.mu.Unlock()

	for _, fn := range subs {
		fn(notif)
	}
	for _, bn := range botNotifs {
		for _, fn := range subs {
			fn(bn)
		}
	}
	return upd, false, nil
}
