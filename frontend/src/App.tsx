import { useEffect } from 'react';
import { RulesModal } from './components/RulesModal';
import { SettingsModal } from './components/SettingsModal';
import { BattleScene } from './scenes/BattleScene';
import { HomeScene } from './scenes/HomeScene';
import { LobbyScene } from './scenes/LobbyScene';
import { LocalSetupScene } from './scenes/LocalSetupScene';
import { ReplayScene } from './scenes/ReplayScene';
import { useGameStore } from './stores/gameStore';
import { useSettingsStore } from './stores/settingsStore';
import { useUIStore } from './stores/uiStore';

export function App() {
  const scene = useUIStore((s) => s.scene);
  const showRules = useUIStore((s) => s.showRules);
  const showSettings = useUIStore((s) => s.showSettings);
  const setShowRules = useUIStore((s) => s.setShowRules);
  const setShowSettings = useUIStore((s) => s.setShowSettings);

  const subscribeUpdates = useGameStore((s) => s.subscribeUpdates);
  const loadSettings = useSettingsStore((s) => s.loadSettings);
  const reducedMotion = useSettingsStore((s) => s.settings.reducedMotion);

  // StrictMode-safe event subscription & settings load (Section 7.1, U05).
  useEffect(() => {
    const unsubscribe = subscribeUpdates();
    void loadSettings();
    return () => {
      unsubscribe();
    };
  }, [subscribeUpdates, loadSettings]);

  // Escape closes non-mandatory modals (Rules / Settings).
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        if (showRules) setShowRules(false);
        if (showSettings) setShowSettings(false);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [showRules, showSettings, setShowRules, setShowSettings]);

  return (
    <div className={reducedMotion ? 'reduced-motion' : undefined} style={{ width: '100%', height: '100%' }}>
      {scene === 'home' && <HomeScene />}
      {scene === 'localSetup' && <LocalSetupScene />}
      {scene === 'lobby' && <LobbyScene />}
      {scene === 'replay' && <ReplayScene />}
      {scene === 'battle' && <BattleScene />}

      {showRules && <RulesModal onClose={() => setShowRules(false)} />}
      {showSettings && <SettingsModal onClose={() => setShowSettings(false)} />}
    </div>
  );
}

export default App;
