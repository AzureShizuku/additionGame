import {
  CommandKind,
  type GameView,
  type PendingAction,
} from '../../bindings/additiongame/internal/game/models';
import { assetUrl } from '../assets/registry';
import { CountdownBadge } from './CountdownBadge';

interface RescueModalProps {
  view: GameView;
  pending: PendingAction;
  deadlineUnixMs: number;
  submitting: boolean;
  onUseWine: (wineId: string) => void;
  onPass: () => void;
}

export function RescueModal({ view, pending, deadlineUnixMs, submitting, onUseWine, onPass }: RescueModalProps) {
  const dyingPlayer = view.players?.find((p) => p.id === pending.options.dyingPlayerId);
  const rescuer = view.players?.find((p) => p.id === pending.actorId);
  const wines = pending.options.availableWines ?? [];
  const dyingIcon = assetUrl('status_dying');
  const wineIcon = assetUrl('status_wine');

  return (
    <div
      className="modal-backdrop"
      style={{ zIndex: 110, background: 'rgba(18, 6, 10, 0.82)' }}
      role="dialog"
      aria-modal="true"
      aria-label="濒死救援"
    >
      <div
        className="modal-card"
        style={{
          maxWidth: 500,
          borderColor: 'var(--ag-damage)',
          boxShadow: '0 0 36px rgba(248, 113, 113, 0.35)',
        }}
      >
        <div className="modal-header" style={{ background: 'rgba(69, 10, 10, 0.72)' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
            {dyingIcon && (
              <img src={dyingIcon} alt="濒死" style={{ width: 32, height: 32, objectFit: 'contain' }} />
            )}
            <h2 className="modal-title" style={{ color: '#fca5a5' }}>
              濒死救援窗口
            </h2>
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            {deadlineUnixMs > 0 && (
              <CountdownBadge deadlineUnixMs={deadlineUnixMs} totalSeconds={15} label="救援" />
            )}
            <span
              style={{
                fontSize: 12,
                fontWeight: 700,
                color: '#fecaca',
                background: 'rgba(248, 113, 113, 0.22)',
                padding: '3px 8px',
                borderRadius: 999,
              }}
            >
              必须响应
            </span>
          </div>
        </div>

        <div className="modal-body" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div
            style={{
              padding: '12px 14px',
              borderRadius: 8,
              background: 'rgba(15, 23, 42, 0.75)',
              border: '1px solid rgba(248, 113, 113, 0.35)',
              fontSize: 14,
              lineHeight: 1.6,
            }}
          >
            <div>
              <strong style={{ color: '#f87171' }}>{dyingPlayer?.name ?? pending.options.dyingPlayerId}</strong>{' '}
              当前濒死（HP <strong>{dyingPlayer?.hp ?? 0}</strong>），还需回复{' '}
              <strong style={{ color: 'var(--ag-heal)' }}>{pending.options.neededHeal ?? 1}</strong> 点体力才能脱离濒死。
            </div>
            <div style={{ marginTop: 6, color: 'var(--ag-gold-bright)', fontWeight: 700 }}>
              当前请【{rescuer?.name ?? pending.actorId}】决定是否用酒救援：
            </div>
          </div>

          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            {wines.map((wineId, idx) => (
              <button
                key={wineId}
                className="btn-gold"
                disabled={submitting}
                onClick={() => onUseWine(wineId)}
                style={{ justifyContent: 'space-between', padding: '10px 16px' }}
              >
                <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                  {wineIcon && (
                    <img src={wineIcon} alt="酒" style={{ width: 22, height: 22, objectFit: 'contain' }} />
                  )}
                  使用酒 #{idx + 1}（{wineId}）回复 1 点体力
                </span>
                <span>救援 +1</span>
              </button>
            ))}
          </div>
        </div>

        <div className="modal-footer">
          <button className="btn-danger" disabled={submitting} onClick={onPass}>
            放弃救援（轮到下一座位）
          </button>
        </div>
      </div>
    </div>
  );
}

export { CommandKind };
