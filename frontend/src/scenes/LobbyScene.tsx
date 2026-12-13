import { useState } from 'react';
import { assetUrl } from '../assets/registry';
import { useGameStore } from '../stores/gameStore';
import { useUIStore } from '../stores/uiStore';

export function LobbyScene() {
  const { setScene } = useUIStore();
  const {
    lobby,
    myPlayerId,
    connection,
    submitting,
    errorBanner,
    createRoom,
    joinRoom,
    setReady,
    startOnlineMatch,
    leaveSession,
  } = useGameStore();

  const [serverUrl, setServerUrl] = useState('http://127.0.0.1:8080');
  const [nickname, setNickname] = useState('玩家');
  const [roomCodeInput, setRoomCodeInput] = useState('');
  const [maxPlayers, setMaxPlayers] = useState(4);

  const boardUrl = assetUrl('board');
  const me = lobby?.members?.find((m) => m.playerId === myPlayerId);
  const isHost = lobby?.hostId === myPlayerId;
  const members = lobby?.members ?? [];
  const allReady = members.length >= 2 && members.every((m) => m.isBot || m.ready);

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

      <div className="modal-card" style={{ position: 'relative', zIndex: 2, maxWidth: 640 }}>
        <div className="modal-header">
          <h2 className="modal-title">
            {lobby ? `联机房间 · ${lobby.roomCode}` : '好友联机大厅'}
          </h2>
          <button
            type="button"
            className="btn-navy"
            onClick={() => (lobby ? void leaveSession() : setScene('home'))}
          >
            {lobby ? '离开房间' : '返回主界面'}
          </button>
        </div>

        <div className="modal-body" style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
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

          {!lobby ? (
            <>
              <div style={{ display: 'grid', gridTemplateColumns: '2fr 1fr', gap: 10 }}>
                <label style={{ display: 'flex', flexDirection: 'column', gap: 4, fontSize: 13 }}>
                  <span style={{ color: 'var(--ag-muted)' }}>服务器地址（先运行 addition-server.exe）</span>
                  <input
                    value={serverUrl}
                    onChange={(e) => setServerUrl(e.target.value)}
                    placeholder="http://127.0.0.1:8080"
                    style={{
                      padding: '8px 10px',
                      borderRadius: 6,
                      background: '#0b1322',
                      border: '1px solid var(--ag-border)',
                      color: 'var(--ag-text)',
                    }}
                  />
                </label>
                <label style={{ display: 'flex', flexDirection: 'column', gap: 4, fontSize: 13 }}>
                  <span style={{ color: 'var(--ag-muted)' }}>你的昵称</span>
                  <input
                    value={nickname}
                    maxLength={24}
                    onChange={(e) => setNickname(e.target.value)}
                    style={{
                      padding: '8px 10px',
                      borderRadius: 6,
                      background: '#0b1322',
                      border: '1px solid var(--ag-border)',
                      color: 'var(--ag-text)',
                    }}
                  />
                </label>
              </div>

              <div
                style={{
                  padding: 14,
                  borderRadius: 10,
                  background: 'rgba(15, 23, 42, 0.72)',
                  border: '1px solid rgba(229, 190, 120, 0.25)',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  gap: 12,
                }}
              >
                <div style={{ display: 'flex', alignItems: 'center', gap: 10, fontSize: 13 }}>
                  <span>房间人数上限：</span>
                  <select
                    value={maxPlayers}
                    onChange={(e) => setMaxPlayers(Number(e.target.value))}
                    style={{
                      padding: '5px 8px',
                      borderRadius: 6,
                      background: '#0b1322',
                      color: 'var(--ag-text)',
                      border: '1px solid var(--ag-border-gold)',
                    }}
                  >
                    <option value={2}>2 人</option>
                    <option value={3}>3 人</option>
                    <option value={4}>4 人</option>
                  </select>
                </div>
                <button
                  type="button"
                  className="btn-gold"
                  disabled={submitting}
                  onClick={() =>
                    void createRoom({
                      serverUrl,
                      nickname,
                      avatarKey: 'avatar_1',
                      maxPlayers,
                    })
                  }
                >
                  创建房间
                </button>
              </div>

              <div
                style={{
                  padding: 14,
                  borderRadius: 10,
                  background: 'rgba(15, 23, 42, 0.72)',
                  border: '1px solid rgba(148, 163, 184, 0.22)',
                  display: 'flex',
                  alignItems: 'center',
                  gap: 10,
                }}
              >
                <input
                  value={roomCodeInput}
                  onChange={(e) => setRoomCodeInput(e.target.value.toUpperCase())}
                  placeholder="输入 8 位房间码"
                  maxLength={12}
                  style={{
                    flex: 1,
                    padding: '9px 12px',
                    borderRadius: 6,
                    background: '#0b1322',
                    border: '1px solid var(--ag-border)',
                    color: 'var(--ag-gold-bright)',
                    fontFamily: 'var(--ag-font-mono)',
                    letterSpacing: '0.1em',
                  }}
                />
                <button
                  type="button"
                  className="btn-navy"
                  disabled={submitting || !roomCodeInput.trim()}
                  onClick={() =>
                    void joinRoom({
                      serverUrl,
                      roomCode: roomCodeInput.trim(),
                      nickname,
                      avatarKey: 'avatar_2',
                    })
                  }
                >
                  加入房间
                </button>
              </div>
            </>
          ) : (
            <>
              <div
                style={{
                  display: 'flex',
                  justifyContent: 'space-between',
                  alignItems: 'center',
                  padding: '10px 14px',
                  borderRadius: 8,
                  background: 'rgba(229, 190, 120, 0.1)',
                  border: '1px solid var(--ag-border-gold)',
                }}
              >
                <div>
                  <div style={{ fontSize: 12, color: 'var(--ag-muted)' }}>分享房间码给好友</div>
                  <div style={{ fontFamily: 'var(--ag-font-mono)', fontSize: 22, fontWeight: 800, color: 'var(--ag-gold-bright)', letterSpacing: '0.12em' }}>
                    {lobby.roomCode}
                  </div>
                </div>
                <span
                  style={{
                    fontSize: 12,
                    padding: '4px 10px',
                    borderRadius: 999,
                    background: connection?.status === 'connected' ? 'rgba(74,222,128,0.18)' : 'rgba(248,113,113,0.18)',
                    color: connection?.status === 'connected' ? 'var(--ag-heal)' : 'var(--ag-damage)',
                  }}
                >
                  {connection?.status === 'connected' ? '已连接' : connection?.status ?? '连接中...'}
                </span>
              </div>

              <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                {members.map((m) => (
                  <div
                    key={m.playerId}
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'space-between',
                      padding: '10px 12px',
                      borderRadius: 8,
                      background: 'rgba(15, 23, 42, 0.72)',
                      border: `1px solid ${m.ready ? 'var(--ag-heal)' : 'rgba(148,163,184,0.22)'}`,
                    }}
                  >
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                      <strong>{m.name}</strong>
                      {m.isHost && (
                        <span style={{ fontSize: 11, color: '#1c1305', background: 'var(--ag-gold-bright)', padding: '1px 6px', borderRadius: 4, fontWeight: 700 }}>
                          房主
                        </span>
                      )}
                      {m.playerId === myPlayerId && (
                        <span style={{ fontSize: 11, color: '#93c5fd' }}>（你）</span>
                      )}
                    </div>
                    <span style={{ fontSize: 13, fontWeight: 700, color: m.ready ? 'var(--ag-heal)' : 'var(--ag-muted)' }}>
                      {m.ready ? '✓ 已准备' : '未准备'}
                    </span>
                  </div>
                ))}
              </div>
            </>
          )}
        </div>

        {lobby && (
          <div className="modal-footer">
            <button
              type="button"
              className="btn-navy"
              onClick={() => void setReady(!me?.ready)}
            >
              {me?.ready ? '取消准备' : '准备就绪'}
            </button>
            {isHost && (
              <button
                type="button"
                className="btn-gold"
                disabled={!allReady}
                title={allReady ? '开始联机对局' : '需 2—4 人且全部玩家准备就绪'}
                onClick={() => void startOnlineMatch()}
              >
                开始对局
              </button>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
