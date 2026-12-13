package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const settingsSchemaVersion = 1

// Settings holds user-configurable desktop preferences (Section 7.2, 11.1).
type Settings struct {
	SchemaVersion  int     `json:"schemaVersion"`
	MasterVolume   float64 `json:"masterVolume"`
	SFXVolume      float64 `json:"sfxVolume"`
	Muted          bool    `json:"muted"`
	AnimationSpeed string  `json:"animationSpeed"` // "normal" | "fast" | "off"
	ReducedMotion  bool    `json:"reducedMotion"`
	QuickConfirm   bool    `json:"quickConfirm"`
}

func DefaultSettings() Settings {
	return Settings{
		SchemaVersion:  settingsSchemaVersion,
		MasterVolume:   0.8,
		SFXVolume:      0.8,
		Muted:          false,
		AnimationSpeed: "normal",
		ReducedMotion:  false,
		QuickConfirm:   false,
	}
}

func settingsFilePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "AdditionGame", "settings.json"), nil
}

func loadSettingsFromDisk() (Settings, error) {
	p, err := settingsFilePath()
	if err != nil {
		return DefaultSettings(), nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultSettings(), nil
		}
		return DefaultSettings(), err
	}
	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		// Backup corrupted settings file and restore defaults (Section 11.1).
		_ = os.Rename(p, p+".corrupt.bak")
		return DefaultSettings(), nil
	}
	if s.SchemaVersion == 0 {
		s.SchemaVersion = settingsSchemaVersion
	}
	if s.AnimationSpeed == "" {
		s.AnimationSpeed = "normal"
	}
	return s, nil
}

func saveSettingsToDisk(s Settings) error {
	p, err := settingsFilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	s.SchemaVersion = settingsSchemaVersion
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	// Write to temp file in same directory, then replace target.
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		// On Windows, Rename fails if destination exists on older filesystems; remove and retry.
		_ = os.Remove(p)
		return os.Rename(tmp, p)
	}
	return nil
}
