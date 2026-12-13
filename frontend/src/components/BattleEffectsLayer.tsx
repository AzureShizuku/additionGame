import { AnimatePresence, motion } from 'motion/react';
import { useEffect, useRef, useState } from 'react';
import { EventType, type Event } from '../../bindings/additiongame/internal/game/models';
import { digitAssetUrl, effectArt } from '../assets/registry';
import { useGameStore } from '../stores/gameStore';
import { useSettingsStore } from '../stores/settingsStore';

interface CollisionFX {
  id: string;
  digit: number;
  srcX: number;
  srcY: number;
  dstX: number;
  dstY: number;
  dx: number;
  dy: number;
  angle: number;
}

interface SwapFX {
  id: string;
  digitA: number;
  digitB: number;
  aX: number;
  aY: number;
  bX: number;
  bY: number;
}

interface AttackBeamFX {
  id: string;
  srcX: number;
  srcY: number;
  dstX: number;
  dstY: number;
  ignoreShield: boolean;
}

interface FloatingTextFX {
  id: string;
  x: number;
  y: number;
  text: string;
  color: string;
}

interface EffectBannerFX {
  id: string;
  effectId: string;
  name: string;
}

function centerOfSelector(selector: string): { x: number; y: number } | null {
  const el = document.querySelector(selector);
  if (!el) return null;
  const r = el.getBoundingClientRect();
  return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
}

export function BattleEffectsLayer() {
  const latestBatchEvents = useGameStore((s) => s.latestBatchEvents);
  const fxSeq = useGameStore((s) => s.fxSeq);
  const { settings } = useSettingsStore();

  const [collisions, setCollisions] = useState<CollisionFX[]>([]);
  const [swaps, setSwaps] = useState<SwapFX[]>([]);
  const [beams, setBeams] = useState<AttackBeamFX[]>([]);
  const [floats, setFloats] = useState<FloatingTextFX[]>([]);
  const [banner, setBanner] = useState<EffectBannerFX | null>(null);

  const activeTimersRef = useRef<Set<number>>(new Set());

  useEffect(() => {
    const timers = activeTimersRef.current;
    return () => {
      timers.forEach((id) => window.clearTimeout(id));
      timers.clear();
    };
  }, []);

  const scheduleCleanup = (fn: () => void, ms: number) => {
    const id = window.setTimeout(() => {
      activeTimersRef.current.delete(id);
      fn();
    }, ms);
    activeTimersRef.current.add(id);
  };

  const speedScale =
    settings.reducedMotion || settings.animationSpeed === 'off'
      ? 0
      : settings.animationSpeed === 'fast'
        ? 0.6
        : 1;

  useEffect(() => {
    if (fxSeq === 0 || latestBatchEvents.length === 0 || speedScale === 0) {
      return;
    }

    const newCollisions: CollisionFX[] = [];
    const newSwaps: SwapFX[] = [];
    const newBeams: AttackBeamFX[] = [];
    const newFloats: FloatingTextFX[] = [];
    let newBanner: EffectBannerFX | null = null;

    for (let idx = 0; idx < latestBatchEvents.length; idx++) {
      const ev: Event = latestBatchEvents[idx];
      const p = (ev.payload ?? {}) as Record<string, any>;
      const uid = `${fxSeq}-${ev.seq}-${idx}`;

      if (ev.type === EventType.EventTouchPerformed) {
        const src = p.source as { playerId: string; index: number } | undefined;
        const dst = p.target as { playerId: string; index: number } | undefined;
        if (src && dst) {
          const srcPos = centerOfSelector(`[data-testid="counter-${src.playerId}-${src.index}"]`);
          const dstPos = centerOfSelector(`[data-testid="counter-${dst.playerId}-${dst.index}"]`);
          if (srcPos && dstPos) {
            const dx = dstPos.x - srcPos.x;
            const dy = dstPos.y - srcPos.y;
            const angle = Math.atan2(dy, dx) * (180 / Math.PI);
            newCollisions.push({
              id: uid,
              digit: Number(p.before ?? 0),
              srcX: srcPos.x,
              srcY: srcPos.y,
              dstX: dstPos.x,
              dstY: dstPos.y,
              dx,
              dy,
              angle: Math.max(-22, Math.min(22, angle * 0.18)),
            });
          }
        }
      } else if (ev.type === EventType.EventCountersSwapped) {
        const src = p.source as { playerId: string; index: number } | undefined;
        const dst = p.target as { playerId: string; index: number } | undefined;
        if (src && dst) {
          const posA = centerOfSelector(`[data-testid="counter-${src.playerId}-${src.index}"]`);
          const posB = centerOfSelector(`[data-testid="counter-${dst.playerId}-${dst.index}"]`);
          if (posA && posB) {
            newSwaps.push({
              id: uid,
              digitA: Number(p.sourceBefore ?? 0),
              digitB: Number(p.targetBefore ?? 0),
              aX: posA.x,
              aY: posA.y,
              bX: posB.x,
              bY: posB.y,
            });
          }
        }
      } else if (ev.type === EventType.EventDamageResolved) {
        const srcId = String(p.sourceActorId ?? ev.actorId ?? '');
        const dstId = String(p.target?.playerId ?? '');
        if (srcId && dstId) {
          const srcPos = centerOfSelector(`[data-testid="seat-${srcId}"]`);
          const dstPos = centerOfSelector(`[data-testid="seat-${dstId}"]`);
          if (srcPos && dstPos) {
            newBeams.push({
              id: uid,
              srcX: srcPos.x,
              srcY: srcPos.y,
              dstX: dstPos.x,
              dstY: dstPos.y,
              ignoreShield: Boolean(p.ignoreShield),
            });
          }
        }
      } else if (ev.type === EventType.EventEffectTriggered) {
        newBanner = {
          id: uid,
          effectId: String(p.effectId ?? ''),
          name: String(p.effectName ?? ''),
        };
      } else if (ev.type === EventType.EventHPChanged) {
        const pos = centerOfSelector(`[data-testid="seat-${p.playerId}"]`);
        if (pos) {
          const delta = Number(p.delta ?? 0);
          newFloats.push({
            id: uid,
            x: pos.x + (idx % 2 === 0 ? -18 : 18),
            y: pos.y - 10,
            text: delta > 0 ? `+${delta} HP` : `${delta} HP`,
            color: delta > 0 ? '#4ade80' : '#f87171',
          });
        }
      } else if (ev.type === EventType.EventShieldGranted) {
        const pos = centerOfSelector(`[data-testid="seat-${ev.actorId}"]`);
        if (pos) {
          newFloats.push({ id: uid, x: pos.x, y: pos.y - 16, text: '+普通盾', color: '#60a5fa' });
        }
      } else if (ev.type === EventType.EventShieldConsumed || ev.type === EventType.EventShieldDestroyed) {
        const pid = p.counter?.playerId ?? ev.actorId;
        const pos = centerOfSelector(`[data-testid="seat-${pid}"]`);
        if (pos) {
          newFloats.push({ id: uid, x: pos.x + 12, y: pos.y - 14, text: '护盾破碎!', color: '#93c5fd' });
        }
      } else if (ev.type === EventType.EventExtraShieldChanged && Number(p.delta ?? 0) !== 0) {
        const pos = centerOfSelector(`[data-testid="seat-${p.playerId}"]`);
        if (pos) {
          const delta = Number(p.delta);
          newFloats.push({
            id: uid,
            x: pos.x,
            y: pos.y - 24,
            text: delta > 0 ? `+${delta} 额外盾` : `${delta} 额外盾`,
            color: '#fcd34d',
          });
        }
      } else if (ev.type === EventType.EventWineGranted) {
        const pos = centerOfSelector(`[data-testid="seat-${ev.actorId}"]`);
        if (pos) {
          newFloats.push({ id: uid, x: pos.x, y: pos.y - 16, text: '+储存酒', color: '#4ade80' });
        }
      } else if (ev.type === EventType.EventWineDestroyed) {
        const pid = p.counter?.playerId ?? ev.actorId;
        const pos = centerOfSelector(`[data-testid="seat-${pid}"]`);
        if (pos) {
          newFloats.push({ id: uid, x: pos.x - 10, y: pos.y - 14, text: '酒被摧毁!', color: '#fca5a5' });
        }
      }
    }

    if (newCollisions.length > 0) {
      const ids = new Set(newCollisions.map((c) => c.id));
      setCollisions((prev) => [...prev, ...newCollisions]);
      scheduleCleanup(() => {
        setCollisions((prev) => prev.filter((c) => !ids.has(c.id)));
      }, Math.round(560 * speedScale));
    }

    if (newSwaps.length > 0) {
      const ids = new Set(newSwaps.map((s) => s.id));
      setSwaps((prev) => [...prev, ...newSwaps]);
      scheduleCleanup(() => {
        setSwaps((prev) => prev.filter((s) => !ids.has(s.id)));
      }, Math.round(580 * speedScale));
    }

    if (newBeams.length > 0) {
      const ids = new Set(newBeams.map((b) => b.id));
      setBeams((prev) => [...prev, ...newBeams]);
      scheduleCleanup(() => {
        setBeams((prev) => prev.filter((b) => !ids.has(b.id)));
      }, Math.round(460 * speedScale));
    }

    if (newFloats.length > 0) {
      const ids = new Set(newFloats.map((f) => f.id));
      setFloats((prev) => [...prev, ...newFloats]);
      scheduleCleanup(() => {
        setFloats((prev) => prev.filter((f) => !ids.has(f.id)));
      }, Math.round(960 * speedScale));
    }

    if (newBanner) {
      const b = newBanner;
      setBanner(b);
      scheduleCleanup(() => {
        setBanner((cur) => (cur?.id === b.id ? null : cur));
      }, Math.round(1150 * speedScale));
    }
  }, [fxSeq, latestBatchEvents, speedScale]);

  if (speedScale === 0) return null;

  return (
    <div
      aria-hidden="true"
      style={{
        position: 'fixed',
        inset: 0,
        zIndex: 85,
        pointerEvents: 'none',
        overflow: 'hidden',
      }}
    >
      {/* Card-to-Card Touch Collision FX (works for both player and opponent/AI) */}
      <AnimatePresence>
        {collisions.map((c) => {
          const dUrl = digitAssetUrl(c.digit);
          const dur = 0.48 * speedScale;
          return (
            <div key={c.id}>
              <motion.div
                initial={{ x: c.srcX - 32, y: c.srcY - 44, scale: 1, rotate: 0, opacity: 0.96 }}
                animate={{
                  x: [c.srcX - 32, c.dstX - 32 - c.dx * 0.08, c.srcX - 32],
                  y: [c.srcY - 44, c.dstY - 44 - c.dy * 0.08, c.srcY - 44],
                  scale: [1, 1.24, 0.95],
                  rotate: [0, c.angle, 0],
                  opacity: [0.95, 1, 0],
                }}
                transition={{ duration: dur, times: [0, 0.48, 1], ease: 'easeInOut' }}
                style={{
                  position: 'fixed',
                  top: 0,
                  left: 0,
                  width: 64,
                  height: 88,
                  borderRadius: 10,
                  background: '#0d1729',
                  border: '2px solid #f5d68e',
                  boxShadow: '0 0 26px rgba(245, 214, 142, 0.9)',
                  padding: 2,
                }}
              >
                {dUrl ? (
                  <img src={dUrl} alt="" style={{ width: '100%', height: '100%', objectFit: 'contain', borderRadius: 7 }} />
                ) : (
                  <div style={{ width: '100%', height: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: 28, fontWeight: 800, color: '#f5d68e' }}>
                    {c.digit}
                  </div>
                )}
              </motion.div>

              <motion.div
                initial={{ x: c.dstX - 40, y: c.dstY - 40, scale: 0.25, opacity: 0 }}
                animate={{ scale: [0.25, 1.45, 1.85], opacity: [0, 0.95, 0] }}
                transition={{ duration: 0.36 * speedScale, delay: 0.16 * speedScale, ease: 'easeOut' }}
                style={{
                  position: 'fixed',
                  top: 0,
                  left: 0,
                  width: 80,
                  height: 80,
                  borderRadius: '50%',
                  border: '3px solid #f5d68e',
                  boxShadow: '0 0 24px rgba(245, 214, 142, 0.85), inset 0 0 14px rgba(245, 214, 142, 0.5)',
                }}
              />
            </div>
          );
        })}
      </AnimatePresence>

      {/* Attack Projectile & Impact Ring (Player & Opponent/AI attacks) */}
      <AnimatePresence>
        {beams.map((b) => {
          const color = b.ignoreShield ? '#c084fc' : '#f87171';
          const dur = 0.34 * speedScale;
          return (
            <div key={b.id}>
              <motion.div
                initial={{ x: b.srcX - 10, y: b.srcY - 10, scale: 0.8, opacity: 1 }}
                animate={{ x: b.dstX - 10, y: b.dstY - 10, scale: [0.8, 1.35, 0.5], opacity: [1, 1, 0] }}
                transition={{ duration: dur, ease: 'easeIn' }}
                style={{
                  position: 'fixed',
                  top: 0,
                  left: 0,
                  width: 20,
                  height: 20,
                  borderRadius: '50%',
                  background: color,
                  boxShadow: `0 0 20px ${color}, 0 0 36px ${color}`,
                }}
              />
              <motion.div
                initial={{ x: b.dstX - 36, y: b.dstY - 36, scale: 0.3, opacity: 0 }}
                animate={{ scale: [0.3, 1.4, 1.7], opacity: [0, 0.95, 0] }}
                transition={{ duration: 0.3 * speedScale, delay: 0.18 * speedScale, ease: 'easeOut' }}
                style={{
                  position: 'fixed',
                  top: 0,
                  left: 0,
                  width: 72,
                  height: 72,
                  borderRadius: '50%',
                  border: `3px solid ${color}`,
                  boxShadow: `0 0 22px ${color}`,
                }}
              />
            </div>
          );
        })}
      </AnimatePresence>

      {/* Hook Counter Swap Arc FX */}
      <AnimatePresence>
        {swaps.map((s) => {
          const urlA = digitAssetUrl(s.digitA);
          const urlB = digitAssetUrl(s.digitB);
          const dur = 0.48 * speedScale;
          return (
            <div key={s.id}>
              <motion.div
                initial={{ x: s.aX - 28, y: s.aY - 38, scale: 1, opacity: 1 }}
                animate={{ x: s.bX - 28, y: s.bY - 38, scale: [1, 1.15, 0.95], opacity: [1, 1, 0] }}
                transition={{ duration: dur, ease: 'easeInOut' }}
                style={{
                  position: 'fixed',
                  top: 0,
                  left: 0,
                  width: 56,
                  height: 76,
                  borderRadius: 8,
                  border: '2px solid #60a5fa',
                  boxShadow: '0 0 18px rgba(96, 165, 250, 0.85)',
                  background: '#0d1729',
                }}
              >
                {urlA && <img src={urlA} alt="" style={{ width: '100%', height: '100%', objectFit: 'contain' }} />}
              </motion.div>
              <motion.div
                initial={{ x: s.bX - 28, y: s.bY - 38, scale: 1, opacity: 1 }}
                animate={{ x: s.aX - 28, y: s.aY - 38, scale: [1, 1.15, 0.95], opacity: [1, 1, 0] }}
                transition={{ duration: dur, ease: 'easeInOut' }}
                style={{
                  position: 'fixed',
                  top: 0,
                  left: 0,
                  width: 56,
                  height: 76,
                  borderRadius: 8,
                  border: '2px solid #f5d68e',
                  boxShadow: '0 0 18px rgba(245, 214, 142, 0.85)',
                  background: '#0d1729',
                }}
              >
                {urlB && <img src={urlB} alt="" style={{ width: '100%', height: '100%', objectFit: 'contain' }} />}
              </motion.div>
            </div>
          );
        })}
      </AnimatePresence>

      {/* Floating Damage / Heal / Shield Callouts */}
      <AnimatePresence>
        {floats.map((f) => (
          <motion.div
            key={f.id}
            initial={{ x: f.x - 40, y: f.y, opacity: 0, scale: 0.7 }}
            animate={{ y: f.y - 52, opacity: [0, 1, 1, 0], scale: [0.7, 1.15, 1] }}
            transition={{ duration: 0.85 * speedScale, ease: 'easeOut' }}
            style={{
              position: 'fixed',
              top: 0,
              left: 0,
              minWidth: 80,
              textAlign: 'center',
              fontWeight: 900,
              fontSize: 20,
              color: f.color,
              textShadow: '0 2px 10px rgba(0, 0, 0, 0.95), 0 0 14px rgba(0, 0, 0, 0.7)',
            }}
          >
            {f.text}
          </motion.div>
        ))}
      </AnimatePresence>

      {/* Triggered Effect Center Banner */}
      <AnimatePresence>
        {banner && (
          <motion.div
            key={banner.id}
            initial={{ opacity: 0, y: -18, scale: 0.88 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, y: -12, scale: 0.94 }}
            transition={{ duration: 0.22 * speedScale }}
            style={{
              position: 'fixed',
              top: 68,
              left: '50%',
              transform: 'translateX(-50%)',
              display: 'inline-flex',
              alignItems: 'center',
              gap: 10,
              padding: '8px 20px',
              borderRadius: 999,
              background: 'linear-gradient(180deg, rgba(30, 48, 74, 0.95) 0%, rgba(11, 19, 34, 0.96) 100%)',
              border: '2px solid #f5d68e',
              boxShadow: '0 0 28px rgba(229, 190, 120, 0.55)',
            }}
          >
            {effectArt(banner.effectId).url && (
              <img
                src={effectArt(banner.effectId).url}
                alt=""
                style={{ width: 30, height: 30, objectFit: 'contain', borderRadius: 6 }}
              />
            )}
            <span style={{ fontSize: 17, fontWeight: 800, color: '#f5d68e', letterSpacing: '0.06em' }}>
              触发效果：【{banner.name}】
            </span>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}
