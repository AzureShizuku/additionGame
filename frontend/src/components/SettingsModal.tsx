import { useSettingsStore } from '../stores/settingsStore';

interface SettingsModalProps {
  onClose: () => void;
}

export function SettingsModal({ onClose }: SettingsModalProps) {
  const { settings, updateSettings } = useSettingsStore();

  return (
    <div className="modal-backdrop" role="dialog" aria-modal="true" aria-label="设置">
      <div className="modal-card" style={{ maxWidth: 480 }}>
        <div className="modal-header">
          <h2 className="modal-title">游戏设置</h2>
          <button className="btn-navy" onClick={onClose}>
            关闭
          </button>
        </div>
        <div className="modal-body" style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
          <label style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: 14 }}>
            <span>动画速度</span>
            <select
              value={settings.animationSpeed}
              onChange={(e) => void updateSettings({ animationSpeed: e.target.value })}
              style={{
                background: '#0f172a',
                color: 'var(--ag-text)',
                border: '1px solid var(--ag-border-gold)',
                borderRadius: 6,
                padding: '6px 10px',
              }}
            >
              <option value="normal">标准</option>
              <option value="fast">快速</option>
              <option value="off">关闭</option>
            </select>
          </label>

          <label style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: 14 }}>
            <span>减少动态效果（无障碍）</span>
            <input
              type="checkbox"
              checked={settings.reducedMotion}
              onChange={(e) => void updateSettings({ reducedMotion: e.target.checked })}
            />
          </label>

          <label style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: 14 }}>
            <span>静音（Web Audio 合成音效）</span>
            <input
              type="checkbox"
              checked={settings.muted}
              onChange={(e) => void updateSettings({ muted: e.target.checked })}
            />
          </label>

          <label style={{ display: 'flex', flexDirection: 'column', gap: 6, fontSize: 14 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between' }}>
              <span>主音量</span>
              <span>{Math.round(settings.masterVolume * 100)}%</span>
            </div>
            <input
              type="range"
              min={0}
              max={1}
              step={0.05}
              value={settings.masterVolume}
              onChange={(e) => void updateSettings({ masterVolume: Number(e.target.value) })}
            />
          </label>
        </div>
        <div className="modal-footer">
          <button className="btn-gold" onClick={onClose}>
            保存并关闭
          </button>
        </div>
      </div>
    </div>
  );
}
