import type { GameView } from '../../bindings/additiongame/internal/game/models';
import { assetUrl } from '../assets/registry';

interface ResultModalProps {
  view: GameView;
  avatarMap: Record<string, string>;
  onRematch: () => void;
  onBackHome: () => void;
}

export function ResultModal({ view, avatarMap, onRematch, onBackHome }: ResultModalProps) {
  const result = view.result;
  if (!result) return null;

  const winner = view.players?.find((p) => p.id === result.winnerId);

  return (
    <div className="modal-backdrop" role="dialog" aria-modal="true" aria-label="对局结算">
      <div className="modal-card" style={{ maxWidth: 560 }}>
        <div className="modal-header">
          <h2 className="modal-title">{result.isDraw ? '对局结束 · 平局' : '胜利结算'}</h2>
        </div>
        <div className="modal-body" style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
          <div
            style={{
              textAlign: 'center',
              padding: '16px 12px',
              borderRadius: 10,
              background: 'linear-gradient(135deg, rgba(229,190,120,0.2), rgba(19,47,59,0.5))',
              border: '1px solid var(--ag-border-gold)',
            }}
          >
            {result.isDraw ? (
              <div style={{ fontSize: 22, fontWeight: 800, color: 'var(--ag-gold-bright)' }}>
                所有玩家同时阵亡 · 平局
              </div>
            ) : (
              <>
                <div style={{ fontSize: 13, color: 'var(--ag-muted)', marginBottom: 4 }}>
                  最终胜者 · 第 {view.roundNumber} 轮 / 第 {view.turnNumber} 回合
                </div>
                <div style={{ fontSize: 26, fontWeight: 800, color: 'var(--ag-gold-bright)' }}>
                  {winner?.name ?? result.winnerId}
                </div>
              </>
            )}
          </div>

          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            {(view.players ?? []).map((p, idx) => {
              const avUrl = assetUrl(avatarMap[p.id] ?? `avatar_${(idx % 4) + 1}`);
              const isWinner = !result.isDraw && p.id === result.winnerId;
              return (
                <div
                  key={p.id}
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    padding: '8px 12px',
                    borderRadius: 8,
                    background: isWinner ? 'rgba(229,190,120,0.14)' : 'rgba(15,23,42,0.65)',
                    border: `1px solid ${isWinner ? 'var(--ag-accent)' : 'rgba(148,163,184,0.2)'}`,
                  }}
                >
                  <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                    {avUrl && (
                      <img
                        src={avUrl}
                        alt={p.name}
                        style={{
                          width: 34,
                          height: 34,
                          borderRadius: 6,
                          objectFit: 'cover',
                          filter: p.life === 'DEAD' ? 'grayscale(100%) opacity(0.6)' : 'none',
                        }}
                      />
                    )}
                    <div>
                      <div style={{ fontWeight: 700, fontSize: 14 }}>
                        {p.name} {isWinner && <span style={{ color: 'var(--ag-gold-bright)' }}>★ 胜者</span>}
                      </div>
                      <div style={{ fontSize: 12, color: 'var(--ag-muted)' }}>
                        数字 [{p.counters[0].value}, {p.counters[1].value}] · 额外盾 ×{p.extraShields}
                      </div>
                    </div>
                  </div>
                  <div
                    style={{
                      fontWeight: 700,
                      color: p.life === 'DEAD' ? 'var(--ag-muted)' : 'var(--ag-heal)',
                    }}
                  >
                    {p.life === 'DEAD' ? '阵亡' : `HP ${p.hp}/${p.maxHp}`}
                  </div>
                </div>
              );
            })}
          </div>
        </div>
        <div className="modal-footer">
          <button className="btn-navy" onClick={onBackHome}>
            返回主界面
          </button>
          <button className="btn-gold" onClick={onRematch}>
            再来一局
          </button>
        </div>
      </div>
    </div>
  );
}
