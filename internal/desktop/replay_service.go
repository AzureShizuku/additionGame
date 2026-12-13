package desktop

import (
	"fmt"
	"sync"

	"additiongame/internal/replay"
	"additiongame/internal/storage"
)

// ReplayService is a dedicated Wails v3 service for match history and verified replay playback (Section 7.1).
type ReplayService struct {
	mu    sync.Mutex
	store *storage.Store
}

func NewReplayService(store *storage.Store) *ReplayService {
	return &ReplayService{store: store}
}

func (s *ReplayService) ListMatches(limit int) ([]storage.MatchSummary, error) {
	s.mu.Lock()
	st := s.store
	s.mu.Unlock()
	if st == nil {
		return nil, fmt.Errorf("local storage is not initialized")
	}
	return st.ListMatches(limit)
}

func (s *ReplayService) LoadReplay(matchID string) (replay.ReplayTimeline, error) {
	s.mu.Lock()
	st := s.store
	s.mu.Unlock()
	if st == nil {
		return replay.ReplayTimeline{}, fmt.Errorf("local storage is not initialized")
	}
	arch, err := st.LoadMatchArchive(matchID)
	if err != nil {
		return replay.ReplayTimeline{}, err
	}
	return replay.VerifyAndReplay(arch)
}
