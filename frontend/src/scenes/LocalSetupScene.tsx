import { useState } from 'react';
import { assetUrl } from '../assets/registry';
import { useGameStore } from '../stores/gameStore';
import { useUIStore } from '../stores/uiStore';

const AVATAR_KEYS = ['avatar_1', 'avatar_2', 'avatar_3', 'avatar_4'];
const DEFAULT_NAMES = ['玩家 A', '玩家 B', '玩家 C', '玩家 D'];

export function LocalSetupScene() {
  const { setScene } = useUIStore();
  const { startLocal, submitting, errorBanner } = useGameStore();

  const [playerCount, setPlayerCount] = useState<number>(2);
  const [names, setNames] = useState<string[]>([...DEFAULT_NAMES]);
  const [avatars, setAvatars] = useState<string[]>([...AVATAR_KEYS]);
  const [seatTypes, setSeatTypes] = useState<string[]>(['human', 'human', 'human', 'human']);
  const [seedText, setSeedText] = useState<string>('');
  const [keepSeatOrder, setKeepSeatOrder] = useState<boolean>(false);

  const boardUrl = assetUrl('board');

  const handleStart = async () => {
    const parsedSeed = seedText.trim() ? Number(seedText.trim()) : 0;
    const safeSeed = Number.isFinite(parsedSeed) && parsedSeed >= 0 ? Math.floor(parsedSeed) : 0;
    await startLocal({
      players: Array.from({ length: playerCount }, (_, i) => ({
        name: names[i]?.trim() || DEFAULT_NAMES[i],
        avatarKey: avatars[i] || AVATAR_KEYS[i % 4],
        isBot: seatTypes[i] !== 'human',
        botDifficulty: seatTypes[i] === 'easy' ? 'easy' : 'normal',
      })),
      seed: safeSeed,
      keepSeatOrder,
    });
  };

  return (
    <div
      style={{
        position: 'relative',
        width: '100%',
        height: '100%',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        background: 'var(--ag-bg)',
        padding: 20,
      }}
    >
      {boardUrl && (
        <img
          src={boardUrl}
          alt=""
          aria-hidden="true"
          style={{
            position: 'absolute',
            inset: 0,
            width: '100%',
            height: '100%',
            objectFit: 'cover',
            opacity: 0.28,
            pointerEvents: 'none',
          }}
        />
      )}

      <div className="modal-card" style={{ position: 'relative', zIndex: 2, maxWidth: 660 }}>
        <div className="modal-header">
          <h2 className="modal-title">本地热座对战配置</h2>
          <button type="button" className="btn-navy" onClick={() => setScene('home')}>
            返回主界面
          </button>
        </div>

        <div className="modal-body" style={{ display: 'flex', flexDirection: 'column', gap: 18 }}>
          {errorBanner && (
            <div
              style={{
                padding: '8px 12px',
                borderRadius: 8,
                background: 'rgba(248, 113, 113, 0.16)',
                border: '1px solid var(--ag-damage)',
                color: '#fecaca',
                fontSize: 13,
              }}
            >
              {errorBanner}
            </div>
          )}

          {/* Player Count */}
          <div>
            <div style={{ fontSize: 13, color: 'var(--ag-muted)', marginBottom: 8 }}>选择人数（2—4 人自由混战）</div>
            <div style={{ display: 'flex', gap: 10 }}>
              {[2, 3, 4].map((count) => (
                <button
                  key={count}
                  type="button"
                  className={playerCount === count ? 'btn-gold' : 'btn-navy'}
                  style={{ flex: 1 }}
                  onClick={() => setPlayerCount(count)}
                >
                  {count} 人对战
                </button>
              ))}
            </div>
          </div>

          {/* Player Seat Config */}
          <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            <div style={{ fontSize: 13, color: 'var(--ag-muted)' }}>
              玩家昵称与外观（所有座位均使用默认角色：体力 4/4、初始数字 1,1；头像仅为外观区分）
            </div>
            {Array.from({ length: playerCount }, (_, idx) => {
              const avUrl = assetUrl(avatars[idx]);
              return (
                <div
                  key={idx}
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    gap: 12,
                    padding: '10px 12px',
                    borderRadius: 10,
                    background: 'rgba(15, 23, 42, 0.72)',
                    border: '1px solid rgba(229, 190, 120, 0.24)',
                  }}
                >
                  <button
                    type="button"
                    title="点击切换外观头像"
                    onClick={() => {
                      const curIdx = AVATAR_KEYS.indexOf(avatars[idx]);
                      const nextKey = AVATAR_KEYS[(curIdx + 1) % AVATAR_KEYS.length];
                      setAvatars((prev) => prev.map((v, i) => (i === idx ? nextKey : v)));
                    }}
                    style={{
                      width: 44,
                      height: 44,
                      borderRadius: 8,
                      overflow: 'hidden',
                      border: '2px solid var(--ag-border-gold)',
                      padding: 0,
                      flexShrink: 0,
                    }}
                  >
                    {avUrl && (
                      <img src={avUrl} alt={`头像 ${idx + 1}`} style={{ width: '100%', height: '100%', objectFit: 'cover' }} />
                    )}
                  </button>

                  <input
                    aria-label={`玩家 ${idx + 1} 昵称`}
                    value={names[idx]}
                    maxLength={24}
                    onChange={(e) => {
                      const val = e.target.value;
                      setNames((prev) => prev.map((v, i) => (i === idx ? val : v)));
                    }}
                    style={{
                      flex: 1,
                      padding: '8px 12px',
                      borderRadius: 6,
                      background: '#0b1322',
                      border: '1px solid var(--ag-border)',
                      color: 'var(--ag-text)',
                      fontSize: 14,
                    }}
                  />

                  <select
                    aria-label={`玩家 ${idx + 1} 控制方式`}
                    value={seatTypes[idx]}
                    onChange={(e) => {
                      const val = e.target.value;
                      setSeatTypes((prev) => prev.map((v, i) => (i === idx ? val : v)));
                    }}
                    style={{
                      padding: '6px 8px',
                      borderRadius: 6,
                      background: '#0b1322',
                      border: '1px solid var(--ag-border-gold)',
                      color: 'var(--ag-text)',
                      fontSize: 12,
                    }}
                  >
                    <option value="human">真人</option>
                    <option value="easy">AI（简单）</option>
                    <option value="normal">AI（普通）</option>
                  </select>
                </div>
              );
            })}
          </div>

          {/* Optional Seed for deterministic testing */}
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: 12,
              padding: '10px 12px',
              borderRadius: 8,
              background: 'rgba(15, 23, 42, 0.5)',
              border: '1px solid rgba(148, 163, 184, 0.16)',
              fontSize: 13,
            }}
          >
            <label style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <span style={{ color: 'var(--ag-muted)' }}>随机种子（可选）：</span>
              <input
                type="text"
                inputMode="numeric"
                placeholder="留空随机"
                value={seedText}
                onChange={(e) => setSeedText(e.target.value)}
                style={{
                  width: 120,
                  padding: '5px 8px',
                  borderRadius: 6,
                  background: '#0b1322',
                  border: '1px solid var(--ag-border)',
                  color: 'var(--ag-text)',
                  fontSize: 13,
                }}
              />
            </label>

            <label style={{ display: 'flex', alignItems: 'center', gap: 6, color: 'var(--ag-muted)' }}>
              <input
                type="checkbox"
                checked={keepSeatOrder}
                onChange={(e) => setKeepSeatOrder(e.target.checked)}
              />
              按列表顺序固定座次
            </label>
          </div>
        </div>

        <div className="modal-footer">
          <button type="button" className="btn-navy" onClick={() => setScene('home')}>
            取消
          </button>
          <button type="button" className="btn-gold" disabled={submitting} onClick={() => void handleStart()}>
            {submitting ? '初始化对局中...' : '开始对局'}
          </button>
        </div>
      </div>
    </div>
  );
}
