import { create } from 'zustand';
import type { Settings } from '../../bindings/additiongame/internal/desktop/models';
import { wailsGameApi, type GameAPI } from '../services/gameApi';

const DEFAULT_SETTINGS: Settings = {
  schemaVersion: 1,
  masterVolume: 0.8,
  sfxVolume: 0.8,
  muted: false,
  animationSpeed: 'normal',
  reducedMotion: false,
  quickConfirm: false,
};

interface SettingsState {
  settings: Settings;
  loaded: boolean;
  loadSettings: (api?: GameAPI) => Promise<void>;
  updateSettings: (patch: Partial<Settings>, api?: GameAPI) => Promise<void>;
}

export const useSettingsStore = create<SettingsState>((set, get) => ({
  settings: DEFAULT_SETTINGS,
  loaded: false,

  loadSettings: async (api = wailsGameApi) => {
    try {
      const s = await api.getSettings();
      set({ settings: s ?? DEFAULT_SETTINGS, loaded: true });
    } catch {
      set({ settings: DEFAULT_SETTINGS, loaded: true });
    }
  },

  updateSettings: async (patch, api = wailsGameApi) => {
    const next: Settings = { ...get().settings, ...patch };
    set({ settings: next });
    try {
      await api.saveSettings(next);
    } catch {
      // Keep UI responsive; settings persistence errors are non-fatal.
    }
  },
}));
