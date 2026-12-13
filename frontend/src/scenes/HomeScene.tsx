import { assetUrl } from '../assets/registry';
import { useUIStore } from '../stores/uiStore';

export function HomeScene() {
  const { setScene, setShowRules, setShowSettings } = useUIStore();
  const boardUrl = assetUrl('board');
  const logoUrl = assetUrl('logo');

  return (
    <div
      style={{
        position: 'relative',
        width: '100%',
        height: '100%',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        overflow: 'hidden',
        background: 'var(--ag-bg)',
      }}
    >
      {/* Non-interactive tabletop background */}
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
            opacity: 0.42,
            pointerEvents: 'none',
          }}
        />
      )}
      <div
        aria-hidden="true"
        style={{
          position: 'absolute',
          inset: 0,
          background:
            'radial-gradient(circle at 50% 40%, rgba(19, 47, 59, 0.35) 0%, rgba(11, 19, 34, 0.92) 78%)',
          pointerEvents: 'none',
        }}
      />

      <main
        style={{
          position: 'relative',
          zIndex: 2,
          display: 'flex',
          flexDirection: 'column',
          alignItems: 'center',
          gap: 24,
          padding: '36px 48px',
          borderRadius: 16,
          background: 'rgba(15, 25, 42, 0.82)',
          border: '1px solid var(--ag-border-gold)',
          boxShadow: 'var(--ag-shadow-lg)',
          backdropFilter: 'blur(10px)',
          maxWidth: 520,
          width: '90%',
        }}
      >
        {logoUrl ? (
          <img
            src={logoUrl}
            alt="加法游戏 Addition Game"
            style={{ width: 320, maxWidth: '100%', height: 'auto', objectFit: 'contain' }}
          />
        ) : (
          <h1 style={{ margin: 0, fontSize: 38, color: 'var(--ag-gold-bright)' }}>加法游戏</h1>
        )}

        <p style={{ margin: 0, textAlign: 'center', fontSize: 14, color: 'var(--ag-muted)', lineHeight: 1.6 }}>
          十进制个位数多人回合制策略桌游 · Go 权威规则引擎驱动
        </p>

        <div style={{ display: 'flex', flexDirection: 'column', gap: 12, width: '100%' }}>
          <button
            type="button"
            className="btn-gold"
            style={{ width: '100%', padding: '13px 20px', fontSize: 16 }}
            onClick={() => setScene('localSetup')}
          >
            本地热座对战（2—4 人）
          </button>

          <button
            type="button"
            className="btn-navy"
            style={{ width: '100%', padding: '11px 20px' }}
            onClick={() => setScene('lobby')}
          >
            好友联机房间（局域网 / 服务器）
          </button>

          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: 10 }}>
            <button type="button" className="btn-navy" onClick={() => setScene('replay')}>
              历史回放
            </button>
            <button type="button" className="btn-navy" onClick={() => setShowRules(true)}>
              规则手册
            </button>
            <button type="button" className="btn-navy" onClick={() => setShowSettings(true)}>
              游戏设置
            </button>
          </div>
        </div>

        <div style={{ fontSize: 12, color: 'var(--ag-muted)' }}>
          Wails v3.0.0 · 规则基线 v1.0 · 默认角色自由混战
        </div>
      </main>
    </div>
  );
}
