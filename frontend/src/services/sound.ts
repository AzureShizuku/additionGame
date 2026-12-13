import { EventType, type Event } from '../../bindings/additiongame/internal/game/models';
import { useSettingsStore } from '../stores/settingsStore';

type SfxKind = 'touch' | 'damage' | 'shield' | 'wine' | 'dying' | 'victory';

let audioCtx: AudioContext | null = null;

function getAudioContext(): AudioContext | null {
  if (typeof window === 'undefined') return null;
  const Ctx = window.AudioContext || (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
  if (!Ctx) return null;
  if (!audioCtx) {
    audioCtx = new Ctx();
  }
  if (audioCtx.state === 'suspended') {
    void audioCtx.resume().catch(() => {});
  }
  return audioCtx;
}

export function playSfx(kind: SfxKind): void {
  const { settings } = useSettingsStore.getState();
  if (settings.muted || settings.masterVolume <= 0 || settings.sfxVolume <= 0) {
    return;
  }
  const ctx = getAudioContext();
  if (!ctx) return;

  const gainVal = Math.min(0.35, settings.masterVolume * settings.sfxVolume * 0.25);
  const now = ctx.currentTime;
  const osc = ctx.createOscillator();
  const gain = ctx.createGain();
  osc.connect(gain);
  gain.connect(ctx.destination);

  switch (kind) {
    case 'touch':
      osc.type = 'triangle';
      osc.frequency.setValueAtTime(420, now);
      osc.frequency.exponentialRampToValueAtTime(640, now + 0.08);
      gain.gain.setValueAtTime(gainVal, now);
      gain.gain.exponentialRampToValueAtTime(0.001, now + 0.11);
      osc.start(now);
      osc.stop(now + 0.12);
      break;
    case 'damage':
      osc.type = 'sawtooth';
      osc.frequency.setValueAtTime(190, now);
      osc.frequency.exponentialRampToValueAtTime(75, now + 0.14);
      gain.gain.setValueAtTime(gainVal, now);
      gain.gain.exponentialRampToValueAtTime(0.001, now + 0.16);
      osc.start(now);
      osc.stop(now + 0.17);
      break;
    case 'shield':
      osc.type = 'sine';
      osc.frequency.setValueAtTime(520, now);
      osc.frequency.exponentialRampToValueAtTime(880, now + 0.14);
      gain.gain.setValueAtTime(gainVal, now);
      gain.gain.exponentialRampToValueAtTime(0.001, now + 0.18);
      osc.start(now);
      osc.stop(now + 0.19);
      break;
    case 'wine':
      osc.type = 'sine';
      osc.frequency.setValueAtTime(360, now);
      osc.frequency.exponentialRampToValueAtTime(540, now + 0.12);
      gain.gain.setValueAtTime(gainVal, now);
      gain.gain.exponentialRampToValueAtTime(0.001, now + 0.16);
      osc.start(now);
      osc.stop(now + 0.17);
      break;
    case 'dying':
      osc.type = 'square';
      osc.frequency.setValueAtTime(280, now);
      osc.frequency.linearRampToValueAtTime(160, now + 0.25);
      gain.gain.setValueAtTime(gainVal * 0.8, now);
      gain.gain.exponentialRampToValueAtTime(0.001, now + 0.28);
      osc.start(now);
      osc.stop(now + 0.3);
      break;
    case 'victory':
      osc.type = 'triangle';
      osc.frequency.setValueAtTime(523.25, now);
      osc.frequency.setValueAtTime(659.25, now + 0.1);
      osc.frequency.setValueAtTime(783.99, now + 0.2);
      gain.gain.setValueAtTime(gainVal, now);
      gain.gain.exponentialRampToValueAtTime(0.001, now + 0.38);
      osc.start(now);
      osc.stop(now + 0.4);
      break;
  }
}

export function playSfxForEvents(events: Event[]): void {
  if (events.length === 0) return;
  if (events.some((e) => e.type === EventType.EventMatchFinished)) {
    playSfx('victory');
  } else if (events.some((e) => e.type === EventType.EventPlayerDying)) {
    playSfx('dying');
  } else if (events.some((e) => e.type === EventType.EventDamageResolved)) {
    playSfx('damage');
  } else if (events.some((e) => e.type === EventType.EventWineUsed || e.type === EventType.EventWineGranted)) {
    playSfx('wine');
  } else if (events.some((e) => e.type === EventType.EventShieldGranted || e.type === EventType.EventExtraShieldChanged)) {
    playSfx('shield');
  } else if (events.some((e) => e.type === EventType.EventTouchPerformed)) {
    playSfx('touch');
  }
}
