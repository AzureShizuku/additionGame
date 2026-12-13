package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"additiongame/internal/game"

	_ "modernc.org/sqlite"
)

const CurrentSchemaVersion = 1

// MatchSummary is a lightweight row returned by ListMatches for the History/Replay screen.
type MatchSummary struct {
	MatchID     string            `json:"matchId"`
	RuleVersion string            `json:"ruleVersion"`
	Mode        string            `json:"mode"`
	Status      string            `json:"status"`
	StartedAt   string            `json:"startedAt"`
	FinishedAt  string            `json:"finishedAt,omitempty"`
	Result      *game.MatchResult `json:"result,omitempty"`
	MaxVersion  uint64            `json:"maxVersion"`
}

// StoredCommand represents a persisted accepted command with its resulting canonical state hash.
type StoredCommand struct {
	Version   uint64        `json:"version"`
	ActorID   game.PlayerID `json:"actorId"`
	CommandID string        `json:"commandId"`
	Command   game.Command  `json:"command"`
	StateHash string        `json:"stateHash"`
}

// MatchArchive bundles all persisted artifacts needed for deterministic replay & hash verification.
type MatchArchive struct {
	SchemaVersion int             `json:"schemaVersion"`
	MatchID       string          `json:"matchId"`
	RuleVersion   string          `json:"ruleVersion"`
	RuleConfig    game.RuleConfig `json:"ruleConfig"`
	SeedText      string          `json:"seedText"`
	Mode          string          `json:"mode"`
	InitialState  game.GameState  `json:"initialState"`
	Commands      []StoredCommand `json:"commands"`
	Events        []game.Event    `json:"events"`
}

// Store wraps a single-writer SQLite database for local match persistence and replay (Section 11.2).
type Store struct {
	db *sql.DB
}

// DefaultDBPath returns the platform user data path for game.db (Section 11.1).
func DefaultDBPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "AdditionGame", "game.db"), nil
}

// Open opens (or creates) the SQLite database at dbPath, enables pragmas, and runs migrations.
func Open(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1) // Single writer per Section 11.2.

	pragmas := []string{
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA journal_mode = WAL;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("sqlite pragma %q failed: %w", p, err)
		}
	}

	st := &Store{db: db}
	if err := st.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return st, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate() error {
	ddl := []string{
		`CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS matches (
			id TEXT PRIMARY KEY,
			rule_version TEXT NOT NULL,
			rule_config_json TEXT NOT NULL,
			seed_text TEXT NOT NULL,
			mode TEXT NOT NULL,
			status TEXT NOT NULL,
			started_at TEXT NOT NULL,
			finished_at TEXT,
			result_json TEXT
		);`,
		`CREATE TABLE IF NOT EXISTS match_commands (
			match_id TEXT NOT NULL,
			version INTEGER NOT NULL,
			actor_id TEXT NOT NULL,
			command_id TEXT NOT NULL,
			payload_json TEXT NOT NULL,
			state_hash TEXT NOT NULL,
			PRIMARY KEY (match_id, version),
			UNIQUE (match_id, actor_id, command_id),
			FOREIGN KEY (match_id) REFERENCES matches(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS match_events (
			match_id TEXT NOT NULL,
			event_seq INTEGER NOT NULL,
			version INTEGER NOT NULL,
			type TEXT NOT NULL,
			payload_json TEXT NOT NULL,
			PRIMARY KEY (match_id, event_seq),
			FOREIGN KEY (match_id) REFERENCES matches(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS match_snapshots (
			match_id TEXT NOT NULL,
			version INTEGER NOT NULL,
			state_json TEXT NOT NULL,
			schema_version INTEGER NOT NULL,
			state_hash TEXT NOT NULL,
			PRIMARY KEY (match_id, version),
			FOREIGN KEY (match_id) REFERENCES matches(id) ON DELETE CASCADE
		);`,
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin migration tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, stmt := range ddl {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("migration ddl failed: %w", err)
		}
	}
	if _, err := tx.Exec(
		`INSERT OR IGNORE INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
		CurrentSchemaVersion,
		time.Now().UTC().Format(time.RFC3339),
	); err != nil {
		return fmt.Errorf("record schema migration: %w", err)
	}
	return tx.Commit()
}

// CreateMatch saves the version-0 initial match metadata, snapshot, and init events in one transaction.
func (s *Store) CreateMatch(mode string, seed uint64, initialState game.GameState, initEvents []game.Event) error {
	cfgJSON, err := json.Marshal(initialState.RuleConfig)
	if err != nil {
		return err
	}
	stateJSON, err := json.Marshal(initialState)
	if err != nil {
		return err
	}
	stateHash, err := initialState.CanonicalHash()
	if err != nil {
		return err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(
		`INSERT INTO matches (id, rule_version, rule_config_json, seed_text, mode, status, started_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		initialState.MatchID,
		initialState.RuleVersion,
		string(cfgJSON),
		strconv.FormatUint(seed, 10),
		mode,
		string(initialState.Status),
		now,
	); err != nil {
		return fmt.Errorf("insert match: %w", err)
	}

	if _, err := tx.Exec(
		`INSERT INTO match_snapshots (match_id, version, state_json, schema_version, state_hash)
		 VALUES (?, ?, ?, ?, ?)`,
		initialState.MatchID,
		initialState.Version,
		string(stateJSON),
		CurrentSchemaVersion,
		stateHash,
	); err != nil {
		return fmt.Errorf("insert initial snapshot: %w", err)
	}

	for _, ev := range initEvents {
		evJSON, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(
			`INSERT INTO match_events (match_id, event_seq, version, type, payload_json)
			 VALUES (?, ?, ?, ?, ?)`,
			initialState.MatchID,
			ev.Seq,
			ev.Version,
			string(ev.Type),
			string(evJSON),
		); err != nil {
			return fmt.Errorf("insert init event %d: %w", ev.Seq, err)
		}
	}

	return tx.Commit()
}

// RecordTurn atomically persists an accepted command, its events, the resulting snapshot, and match status.
func (s *Store) RecordTurn(actor game.PlayerID, cmd game.Command, events []game.Event, nextState game.GameState) error {
	cmdJSON, err := json.Marshal(cmd)
	if err != nil {
		return err
	}
	stateJSON, err := json.Marshal(nextState)
	if err != nil {
		return err
	}
	stateHash, err := nextState.CanonicalHash()
	if err != nil {
		return err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(
		`INSERT INTO match_commands (match_id, version, actor_id, command_id, payload_json, state_hash)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		nextState.MatchID,
		nextState.Version,
		string(actor),
		cmd.CommandID,
		string(cmdJSON),
		stateHash,
	); err != nil {
		return fmt.Errorf("insert match_command v%d: %w", nextState.Version, err)
	}

	for _, ev := range events {
		evJSON, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(
			`INSERT INTO match_events (match_id, event_seq, version, type, payload_json)
			 VALUES (?, ?, ?, ?, ?)`,
			nextState.MatchID,
			ev.Seq,
			ev.Version,
			string(ev.Type),
			string(evJSON),
		); err != nil {
			return fmt.Errorf("insert match_event %d: %w", ev.Seq, err)
		}
	}

	if _, err := tx.Exec(
		`INSERT INTO match_snapshots (match_id, version, state_json, schema_version, state_hash)
		 VALUES (?, ?, ?, ?, ?)`,
		nextState.MatchID,
		nextState.Version,
		string(stateJSON),
		CurrentSchemaVersion,
		stateHash,
	); err != nil {
		return fmt.Errorf("insert match_snapshot v%d: %w", nextState.Version, err)
	}

	if nextState.Status == game.MatchFinished {
		resJSON, _ := json.Marshal(nextState.Result)
		now := time.Now().UTC().Format(time.RFC3339)
		if _, err := tx.Exec(
			`UPDATE matches SET status = ?, finished_at = ?, result_json = ? WHERE id = ?`,
			string(nextState.Status),
			now,
			string(resJSON),
			nextState.MatchID,
		); err != nil {
			return fmt.Errorf("update finished match: %w", err)
		}
	}

	return tx.Commit()
}

// ListMatches returns up to limit recent matches ordered newest first.
func (s *Store) ListMatches(limit int) ([]MatchSummary, error) {
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.db.Query(`
		SELECT m.id, m.rule_version, m.mode, m.status, m.started_at, COALESCE(m.finished_at, ''), COALESCE(m.result_json, ''),
		       COALESCE((SELECT MAX(version) FROM match_snapshots WHERE match_id = m.id), 0)
		FROM matches m
		ORDER BY m.started_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []MatchSummary
	for rows.Next() {
		var item MatchSummary
		var resJSON string
		if err := rows.Scan(
			&item.MatchID,
			&item.RuleVersion,
			&item.Mode,
			&item.Status,
			&item.StartedAt,
			&item.FinishedAt,
			&resJSON,
			&item.MaxVersion,
		); err != nil {
			return nil, err
		}
		if resJSON != "" {
			var mr game.MatchResult
			if err := json.Unmarshal([]byte(resJSON), &mr); err == nil {
				item.Result = &mr
			}
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// LoadLatestSnapshot loads and verifies the latest snapshot hash & invariants for a match (I09).
func (s *Store) LoadLatestSnapshot(matchID string) (game.GameState, error) {
	var stateJSON, expectedHash string
	err := s.db.QueryRow(`
		SELECT state_json, state_hash
		FROM match_snapshots
		WHERE match_id = ?
		ORDER BY version DESC
		LIMIT 1`, matchID).Scan(&stateJSON, &expectedHash)
	if err != nil {
		return game.GameState{}, fmt.Errorf("load latest snapshot for %s: %w", matchID, err)
	}
	var st game.GameState
	if err := json.Unmarshal([]byte(stateJSON), &st); err != nil {
		return game.GameState{}, fmt.Errorf("corrupted snapshot JSON for %s: %w", matchID, err)
	}
	actualHash, err := st.CanonicalHash()
	if err != nil {
		return game.GameState{}, err
	}
	if actualHash != expectedHash {
		return game.GameState{}, fmt.Errorf("snapshot hash mismatch for %s: got %s, want %s", matchID, actualHash, expectedHash)
	}
	if err := st.ValidateInvariants(); err != nil {
		return game.GameState{}, fmt.Errorf("snapshot invariant violation: %w", err)
	}
	return st, nil
}

// LoadMatchArchive loads the initial state, all commands, and all events for deterministic replay.
func (s *Store) LoadMatchArchive(matchID string) (MatchArchive, error) {
	var arch MatchArchive
	arch.SchemaVersion = CurrentSchemaVersion
	arch.MatchID = matchID

	var cfgJSON string
	err := s.db.QueryRow(`
		SELECT rule_version, rule_config_json, seed_text, mode
		FROM matches WHERE id = ?`, matchID).Scan(&arch.RuleVersion, &cfgJSON, &arch.SeedText, &arch.Mode)
	if err != nil {
		return MatchArchive{}, fmt.Errorf("load match %s: %w", matchID, err)
	}
	if err := json.Unmarshal([]byte(cfgJSON), &arch.RuleConfig); err != nil {
		return MatchArchive{}, fmt.Errorf("corrupted rule_config_json: %w", err)
	}

	var initJSON, initHash string
	err = s.db.QueryRow(`
		SELECT state_json, state_hash
		FROM match_snapshots WHERE match_id = ? AND version = 0`, matchID).Scan(&initJSON, &initHash)
	if err != nil {
		return MatchArchive{}, fmt.Errorf("load initial snapshot: %w", err)
	}
	if err := json.Unmarshal([]byte(initJSON), &arch.InitialState); err != nil {
		return MatchArchive{}, fmt.Errorf("corrupted initial snapshot JSON: %w", err)
	}

	cmdRows, err := s.db.Query(`
		SELECT version, actor_id, command_id, payload_json, state_hash
		FROM match_commands WHERE match_id = ? ORDER BY version ASC`, matchID)
	if err != nil {
		return MatchArchive{}, err
	}
	defer cmdRows.Close()
	for cmdRows.Next() {
		var sc StoredCommand
		var actorStr, payloadJSON string
		if err := cmdRows.Scan(&sc.Version, &actorStr, &sc.CommandID, &payloadJSON, &sc.StateHash); err != nil {
			return MatchArchive{}, err
		}
		sc.ActorID = game.PlayerID(actorStr)
		if err := json.Unmarshal([]byte(payloadJSON), &sc.Command); err != nil {
			return MatchArchive{}, fmt.Errorf("corrupted command JSON v%d: %w", sc.Version, err)
		}
		arch.Commands = append(arch.Commands, sc)
	}
	if err := cmdRows.Err(); err != nil {
		return MatchArchive{}, err
	}

	evRows, err := s.db.Query(`
		SELECT payload_json FROM match_events WHERE match_id = ? ORDER BY event_seq ASC`, matchID)
	if err != nil {
		return MatchArchive{}, err
	}
	defer evRows.Close()
	for evRows.Next() {
		var raw string
		if err := evRows.Scan(&raw); err != nil {
			return MatchArchive{}, err
		}
		var ev game.Event
		if err := json.Unmarshal([]byte(raw), &ev); err != nil {
			return MatchArchive{}, fmt.Errorf("corrupted event JSON: %w", err)
		}
		arch.Events = append(arch.Events, ev)
	}
	return arch, evRows.Err()
}
