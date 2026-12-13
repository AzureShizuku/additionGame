import { effectArt } from '../assets/registry';
import { COMBO_RULES, SINGLE_RULES, type RuleEntry } from '../game/rulesCatalog';

interface RulesModalProps {
  onClose: () => void;
}

function RuleRow({ entry }: { entry: RuleEntry }) {
  const art = effectArt(entry.id);
  return (
    <div
      style={{
        display: 'grid',
        gridTemplateColumns: '44px 72px 92px 1fr',
        alignItems: 'center',
        gap: 10,
        padding: '8px 10px',
        borderRadius: 8,
        background: 'rgba(15, 23, 42, 0.65)',
        border: '1px solid rgba(148, 163, 184, 0.16)',
      }}
    >
      <div
        style={{
          width: 40,
          height: 40,
          borderRadius: 6,
          overflow: 'hidden',
          background: '#0f172a',
          border: '1px solid rgba(229, 190, 120, 0.35)',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          position: 'relative',
        }}
      >
        {art.url ? (
          <img
            src={art.url}
            alt={entry.name}
            style={{ width: '100%', height: '100%', objectFit: 'contain' }}
          />
        ) : (
          <span style={{ fontSize: 12, color: 'var(--ag-accent)' }}>{entry.digits}</span>
        )}
      </div>
      <span
        style={{
          fontFamily: 'var(--ag-font-mono)',
          fontWeight: 700,
          color: 'var(--ag-gold-bright)',
          fontSize: 14,
        }}
      >
        {entry.digits}
      </span>
      <div>
        <div style={{ fontWeight: 700, fontSize: 14 }}>{entry.name}</div>
        {art.placeholder && (
          <span style={{ fontSize: 10, color: 'var(--ag-muted)' }}>临时图标</span>
        )}
      </div>
      <div style={{ fontSize: 13, color: '#d1d5db', lineHeight: 1.4 }}>
        {entry.summary}
        {entry.assumption && (
          <span
            style={{
              marginLeft: 6,
              fontSize: 11,
              color: 'var(--ag-accent)',
              background: 'rgba(229, 190, 120, 0.12)',
              padding: '1px 6px',
              borderRadius: 4,
            }}
          >
            {entry.assumption}
          </span>
        )}
      </div>
    </div>
  );
}

export function RulesModal({ onClose }: RulesModalProps) {
  return (
    <div className="modal-backdrop" role="dialog" aria-modal="true" aria-label="规则手册">
      <div className="modal-card" style={{ maxWidth: 840 }}>
        <div className="modal-header">
          <h2 className="modal-title">加法游戏 · 规则手册</h2>
          <button className="btn-navy" onClick={onClose}>
            关闭 (Esc)
          </button>
        </div>
        <div className="modal-body" style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
          <section
            style={{
              padding: '10px 14px',
              borderRadius: 8,
              background: 'rgba(229, 190, 120, 0.08)',
              border: '1px solid rgba(229, 190, 120, 0.28)',
              fontSize: 13,
              lineHeight: 1.6,
            }}
          >
            <strong>基础规则：</strong>
            每名玩家初始体力 4/4，两个公开计数器初始为 1、1（不自动触发回旋镖）。行动阶段必须执行 1 次碰触：选自己 1 个计数器碰触他方 1 个存活计数器，来源变为
            <code> (来源 + 目标) % 10</code>，目标不变。命中组合时默认抑制单点效果（狙击 5+8 当来源变为 5 时先获普通盾再狙击）。数字 1、2、3 无单点效果。
          </section>

          <div>
            <h3 style={{ margin: '0 0 8px', fontSize: 15, color: 'var(--ag-gold-bright)' }}>
              单点效果（仅判定本次碰触来源的新数字）
            </h3>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              {SINGLE_RULES.map((entry) => (
                <RuleRow key={entry.id} entry={entry} />
              ))}
            </div>
          </div>

          <div>
            <h3 style={{ margin: '0 0 8px', fontSize: 15, color: 'var(--ag-gold-bright)' }}>
              组合效果（14 种，顺序无关）
            </h3>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              {COMBO_RULES.map((entry) => (
                <RuleRow key={entry.id} entry={entry} />
              ))}
            </div>
          </div>
        </div>
        <div className="modal-footer">
          <button className="btn-gold" onClick={onClose}>
            我知道了
          </button>
        </div>
      </div>
    </div>
  );
}
