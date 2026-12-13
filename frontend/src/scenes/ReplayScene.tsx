import { useEffect, useState } from 'react';
import * as ReplayService from '../../bindings/additiongame/internal/desktop/replayservice';
import type { ReplayTimeline } from '../../bindings/additiongame/internal/replay/models';
import type { MatchSummary } from '../../bindings/additiongame/internal/storage/models';
import { assetUrl, digitAssetUrl } from '../assets/registry';
import { formatEventLog } from '../game/rulesCatalog';
import { useUIStore } from '../stores/uiStore';

export function ReplayScene() {
  const { setScene } = useUIStore();
  const [matches, setMatches] = useState<MatchSummary[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [timeline, setTimeline] = useState<ReplayTimeline | null>(null);
  const [frameIdx, setFrameIdx] = useState(0);
  const [playing, setPlaying] = useState(false);

  const boardUrl = assetUrl('board');

  useEffect(() => {
    setLoading(true);
    ReplayService.ListMatches(30)
      .then((list) => {
        setMatches(list ?? []);
        setLoading(false);
      })
      .catch((err) => {
        setError(err instanceof Error ? err.message : '加载对局历史失败');
        setLoading(false);
      });
  }, []);

  useEffect(() => {
    if (!playing || !timeline || !timeline.frames) return;
    if (frameIdx >= timeline.frames.length - 1) {
      setPlaying(false);
      return;
    }
    const timer = setTimeout(() => {
      setFrameIdx((prev) => Math.min(prev + 1, (timeline.frames?.length ?? 1) - 1));
    }, 900);
    return () => clearTimeout(timer);
  }, [playing, frameIdx, timeline]);

  const handleOpenReplay = async (matchId: string) => {
    setError(null);
    setPlaying(false);
    try {
      const tl = await ReplayService.LoadReplay(matchId);
      setTimeline(tl);
      setFrameIdx(0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载或校验回放失败');
    }
  };

  const frames = timeline?.frames ?? [];
  const currentFrame = frames[frameIdx] ?? null;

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

      <div className="modal-card" style={{ position: 'relative', zIndex: 2, maxWidth: 860, height: '86vh' }}>
        <div className="modal-header">
          <h2 className="modal-title">
            {timeline ? `回放 · ${timeline.matchId}` : '历史对局与回放'}
          </h2>
          <div style={{ display: 'flex', gap: 8 }}>
            {timeline && (
              <button
                type="button"
                className="btn-navy"
                onClick={() => {
                  setPlaying(false);
                  setTimeline(null);
                }}
              >
                返回列表
              </button>
            )}
            <button type="button" className="btn-navy" onClick={() => setScene('home')}>
              返回主界面
            </button>
          </div>
        </div>

        <div className="modal-body" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          {error && (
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
              {error}
            </div>
          )}

          {!timeline ? (
            loading ? (
              <div style={{ textAlign: 'center', color: 'var(--ag-muted)', padding: 40 }}>正在读取本地对局记录...</div>
            ) : matches.length === 0 ? (
              <div style={{ textAlign: 'center', color: 'var(--ag-muted)', padding: 40 }}>
                暂无历史对局。完成或进行一场本地对局后将自动保存至本地 SQLite 数据库。
              </div>
            ) : (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                {matches.map((m) => (
                  <div
                    key={m.matchId}
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'space-between',
                      padding: '10px 14px',
                      borderRadius: 8,
                      background: 'rgba(15, 23, 42, 0.72)',
                      border: '1px solid rgba(229, 190, 120, 0.22)',
                    }}
                  >
                    <div>
                      <div style={{ fontWeight: 700, fontSize: 14, color: 'var(--ag-gold-bright)' }}>
                        {m.matchId} · {m.mode === 'local' ? '本地对局' : m.mode}
                      </div>
                      <div style={{ fontSize: 12, color: 'var(--ag-muted)' }}>
                        状态：{m.status} · 步数：{m.maxVersion} · 规则 {m.ruleVersion} · {m.startedAt}
                      </div>
                    </div>
                    <button
                      type="button"
                      className="btn-gold"
                      style={{ padding: '7px 14px' }}
                      onClick={() => void handleOpenReplay(m.matchId)}
                    >
                      校验并回放
                    </button>
                  </div>
                ))}
              </div>
            )
          ) : (
            <>
              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  padding: '8px 12px',
                  borderRadius: 8,
                  background: timeline.verified ? 'rgba(74, 222, 128, 0.12)' : 'rgba(248, 113, 113, 0.14)',
                  border: `1px solid ${timeline.verified ? 'var(--ag-heal)' : 'var(--ag-damage)'}`,
                  fontSize: 13,
                }}
              >
                <span>
                  {timeline.verified
                    ? `✓ 确定性重演与状态哈希校验通过（共 ${frames.length} 帧）`
                    : timeline.warning || '仅只读事件模式'}
                </span>
                {currentFrame && (
                  <span style={{ fontFamily: 'var(--ag-font-mono)', fontSize: 11, color: 'var(--ag-muted)' }}>
                    v{currentFrame.version} · hash {currentFrame.stateHash.slice(0, 12)}
                  </span>
                )}
              </div>

              {currentFrame && (
                <>
                  {/* Player states at current replay frame */}
                  <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: 10 }}>
                    {(currentFrame.view.players ?? []).map((p) => (
                      <div
                        key={p.id}
                        style={{
                          padding: '10px 12px',
                          borderRadius: 10,
                          background: 'rgba(15, 23, 42, 0.8)',
                          border: `1px solid ${
                            currentFrame.view.currentPlayerId === p.id
                              ? 'var(--ag-accent)'
                              : 'rgba(148, 163, 184, 0.2)'
                          }`,
                          opacity: p.life === 'DEAD' ? 0.55 : 1,
                        }}
                      >
                        <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 8 }}>
                          <strong>{p.name}</strong>
                          <span style={{ color: p.life === 'DEAD' ? 'var(--ag-muted)' : 'var(--ag-heal)', fontWeight: 700 }}>
                            {p.life === 'DEAD' ? '阵亡' : `HP ${p.hp}/${p.maxHp}`}
                          </span>
                        </div>
                        <div style={{ display: 'flex', gap: 10, alignItems: 'center' }}>
                          {p.counters.map((c) => {
                            const url = digitAssetUrl(c.value);
                            return (
                              <div key={c.index} style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 2 }}>
                                <div style={{ width: 42, height: 56, borderRadius: 6, background: '#0b1322', border: '1px solid var(--ag-border-gold)', padding: 2 }}>
                                  {url && <img src={url} alt={`${c.value}`} style={{ width: '100%', height: '100%', objectFit: 'contain' }} />}
                                </div>
                                <span style={{ fontSize: 10, color: 'var(--ag-muted)' }}>
                                  {c.shield ? '盾 ' : ''}
                                  {(c.wines?.length ?? 0) > 0 ? `酒×${c.wines?.length}` : ''}
                                </span>
                              </div>
                            );
                          })}
                          {p.extraShields > 0 && (
                            <span style={{ fontSize: 11, color: '#fcd34d' }}>额外盾×{p.extraShields}</span>
                          )}
                        </div>
                      </div>
                    ))}
                  </div>

                  {/* Frame events */}
                  <div
                    style={{
                      flex: 1,
                      minHeight: 100,
                      overflowY: 'auto',
                      padding: 10,
                      borderRadius: 8,
                      background: 'rgba(11, 19, 34, 0.78)',
                      border: '1px solid rgba(148, 163, 184, 0.16)',
                      display: 'flex',
                      flexDirection: 'column',
                      gap: 4,
                    }}
                  >
                    <div style={{ fontSize: 12, color: 'var(--ag-muted)', marginBottom: 4 }}>
                      当前步骤事件（第 {currentFrame.view.roundNumber} 轮 / 回合 {currentFrame.view.turnNumber}）：
                    </div>
                    {(currentFrame.events ?? []).map((ev) => {
                      const text = formatEventLog(ev, currentFrame.view.players ?? []);
                      return text ? (
                        <div key={ev.seq} style={{ fontSize: 13, color: '#e2e8f0' }}>
                          • {text}
                        </div>
                      ) : null;
                    })}
                  </div>

                  {/* Playback controls */}
                  <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                    <button
                      type="button"
                      className="btn-navy"
                      disabled={frameIdx <= 0}
                      onClick={() => {
                        setPlaying(false);
                        setFrameIdx((i) => Math.max(0, i - 1));
                      }}
                    >
                      上一步
                    </button>
                    <button
                      type="button"
                      className="btn-gold"
                      onClick={() => setPlaying((p) => !p)}
                    >
                      {playing ? '暂停' : '自动播放'}
                    </button>
                    <button
                      type="button"
                      className="btn-navy"
                      disabled={frameIdx >= frames.length - 1}
                      onClick={() => {
                        setPlaying(false);
                        setFrameIdx((i) => Math.min(frames.length - 1, i + 1));
                      }}
                    >
                      下一步
                    </button>
                    <input
                      type="range"
                      min={0}
                      max={Math.max(0, frames.length - 1)}
                      value={frameIdx}
                      onChange={(e) => {
                        setPlaying(false);
                        setFrameIdx(Number(e.target.value));
                      }}
                      style={{ flex: 1 }}
                    />
                    <span style={{ fontSize: 12, fontFamily: 'var(--ag-font-mono)' }}>
                      {frameIdx + 1}/{frames.length}
                    </span>
                  </div>
                </>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  );
}
