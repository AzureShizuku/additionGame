import { useEffect, useMemo, useRef, useState } from 'react';
import {
  CommandKind,
  MatchStatus,
  PendingKind,
  Phase,
  type CounterRef,
  type PlayerView,
} from '../../bindings/additiongame/internal/game/models';
import { assetUrl, digitAssetUrl, effectArt } from '../assets/registry';
import { BattleEffectsLayer } from '../components/BattleEffectsLayer';
import { CountdownBadge } from '../components/CountdownBadge';
import { PlayerSeat } from '../components/PlayerSeat';
import { RescueModal } from '../components/RescueModal';
import { ResultModal } from '../components/ResultModal';
import { COMBO_RULES, EFFECT_NAME_BY_ID, formatEventLog } from '../game/rulesCatalog';
import { useGameStore } from '../stores/gameStore';
import { useUIStore } from '../stores/uiStore';

function rotateSeatsForActive(players: PlayerView[], activeId: string): PlayerView[] {
  const idx = players.findIndex((p) => p.id === activeId);
  if (idx < 0) return players;
  return [...players.slice(idx), ...players.slice(0, idx)];
}

export function BattleScene() {
  const {
    mode,
    myPlayerId,
    view,
    activeActorId,
    events,
    deadlineUnixMs,
    avatarMap,
    botPlayerIds,
    submitting,
    errorBanner,
    previewTouch,
    submitCommand,
    startLocal,
    leaveSession,
    clearError,
  } = useGameStore();

  const {
    selectedSource,
    selectedTarget,
    touchPreview,
    selectedAttackTargets,
    splitAllocations,
    selectedSwapCounter,
    setSelectedSource,
    setSelectedTarget,
    toggleAttackTarget,
    adjustSplitAllocation,
    setSelectedSwapCounter,
    clearSelections,
    setShowRules,
    setShowSettings,
  } = useUIStore();

  const [sideTab, setSideTab] = useState<'log' | 'quick'>('log');
  const logEndRef = useRef<HTMLDivElement | null>(null);

  const players = view?.players ?? [];
  const logLines = useMemo(() => {
    const out: { seq: number; text: string }[] = [];
    for (const ev of events) {
      const text = formatEventLog(ev, players);
      if (text) out.push({ seq: ev.seq, text });
    }
    return out;
  }, [events, players]);

  useEffect(() => {
    if (sideTab === 'log' && logEndRef.current) {
      logEndRef.current.scrollIntoView({ behavior: 'smooth' });
    }
  }, [logLines.length, sideTab]);

  // Keyboard Escape clears local unconfirmed selections.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        clearSelections();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [clearSelections]);

  if (!view) return null;

  const responderId = activeActorId || view.currentPlayerId;
  const isBotActing = botPlayerIds.includes(responderId);
  const isRemoteOpponentActing = mode === 'remote' && myPlayerId !== null && responderId !== myPlayerId;
  const canLocalUserAct = !isBotActing && !isRemoteOpponentActing;

  // Keep human perspective anchored at bottom in online or 1-human-vs-AI matches so opponent cards visibly fly down!
  let perspectiveId = responderId;
  if (mode === 'remote' && myPlayerId) {
    perspectiveId = myPlayerId;
  } else if (mode === 'local' && botPlayerIds.length > 0) {
    const humans = players.filter((p) => !botPlayerIds.includes(p.id));
    if (humans.length === 1) {
      perspectiveId = humans[0].id;
    }
  }

  const ordered = rotateSeatsForActive(players, perspectiveId);
  const bottomPlayer = ordered[0];
  const opponents = ordered.slice(1);

  const pending = view.pending ?? null;
  const boardUrl = assetUrl('board');
  const wineIcon = assetUrl('status_wine');
  const activePlayerObj = players.find((p) => p.id === responderId);
  const usableWines = view.legalActions.usableWines ?? [];
  const totalStoredWines = (bottomPlayer?.counters ?? []).reduce(
    (sum, c) => sum + (c.wines?.length ?? 0),
    0,
  );

  const avatarFor = (pid: string) => {
    const idx = players.findIndex((p) => p.id === pid);
    return avatarMap[pid] ?? `avatar_${((idx >= 0 ? idx : 0) % 4) + 1}`;
  };

  const handleSelectSource = (ref: CounterRef) => {
    if (selectedSource?.playerId === ref.playerId && selectedSource?.index === ref.index) {
      setSelectedSource(null);
      return;
    }
    setSelectedSource(ref);
  };

  const handleSelectTouchTarget = async (ref: CounterRef) => {
    if (!selectedSource) return;
    const prev = await previewTouch(selectedSource, ref);
    setSelectedTarget(ref, prev);
  };

  const handleConfirmTouch = async () => {
    if (!selectedSource || !selectedTarget) return;
    await submitCommand({
      kind: CommandKind.CmdTouch,
      touch: { source: selectedSource, target: selectedTarget },
    });
  };

  const handleUseWineActive = async (wineId: string) => {
    await submitCommand({
      kind: CommandKind.CmdUseWine,
      useWine: { wineId },
    });
  };

  const handleEndAction = async () => {
    await submitCommand({ kind: CommandKind.CmdEndAction });
  };

  const handleConfirmAttackTargets = async () => {
    if (!pending) return;
    await submitCommand({
      kind: CommandKind.CmdSelectTargets,
      selectTargets: {
        requestId: pending.requestId,
        targets: selectedAttackTargets,
      },
    });
  };

  const handleConfirmSplitDamage = async () => {
    if (!pending) return;
    await submitCommand({
      kind: CommandKind.CmdAllocateDamage,
      allocateDamage: {
        requestId: pending.requestId,
        allocations: splitAllocations,
      },
    });
  };

  const handleConfirmSwapCounter = async () => {
    if (!pending || !selectedSwapCounter) return;
    await submitCommand({
      kind: CommandKind.CmdSelectCounter,
      selectCounter: {
        requestId: pending.requestId,
        counter: selectedSwapCounter,
      },
    });
  };

  const handleRematch = async () => {
    await startLocal({
      players: players.map((p) => ({
        name: p.name,
        avatarKey: avatarFor(p.id),
        isBot: false,
      })),
      seed: 0,
      keepSeatOrder: false,
    });
  };

  const totalSplitAllocated = splitAllocations.reduce((s, a) => s + a.amount, 0);
  const splitTotalRequired = pending?.options.totalDamage ?? 2;
  const minTargets = pending?.options.minTargets ?? 1;
  const maxTargets = pending?.options.maxTargets ?? 1;

  const renderSeat = (p: PlayerView, isBottom: boolean) => (
    <PlayerSeat
      key={p.id}
      player={p}
      avatarKey={avatarFor(p.id)}
      view={view}
      isActiveActor={canLocalUserAct && p.id === responderId}
      isBottomSeat={isBottom}
      selectedSource={selectedSource}
      selectedTarget={selectedTarget}
      selectedAttackTargets={selectedAttackTargets}
      splitAllocations={splitAllocations}
      selectedSwapCounter={selectedSwapCounter}
      onSelectSourceCounter={handleSelectSource}
      onSelectTouchTargetCounter={(r) => void handleSelectTouchTarget(r)}
      onSelectSwapCounter={setSelectedSwapCounter}
      onClickAttackTarget={(t) => toggleAttackTarget(t, maxTargets)}
      onAdjustSplit={(t, d) => adjustSplitAllocation(t, d, splitTotalRequired, maxTargets)}
      onUseWineActive={(wid) => void handleUseWineActive(wid)}
    />
  );

  const endActionDisabledReason = pending
    ? '请先完成当前强制选择'
    : !view.legalActions.canEndAction
      ? '本回合必须先完成 1 次碰触'
      : '';

  return (
    <div
      style={{
        position: 'relative',
        width: '100%',
        height: '100%',
        display: 'grid',
        gridTemplateRows: '52px 1fr 62px',
        background: 'var(--ag-bg)',
        overflow: 'hidden',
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
            opacity: 0.36,
            pointerEvents: 'none',
          }}
        />
      )}

      {/* TOP BAR */}
      <header
        style={{
          position: 'relative',
          zIndex: 5,
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          padding: '0 16px',
          background: 'rgba(11, 19, 34, 0.92)',
          borderBottom: '1px solid var(--ag-border-gold)',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 14 }}>
          <span style={{ fontWeight: 800, fontSize: 16, color: 'var(--ag-gold-bright)', letterSpacing: '0.05em' }}>
            加法游戏
          </span>
          <span style={{ fontSize: 13, color: 'var(--ag-text)' }}>
            第 <strong>{view.roundNumber}</strong> 轮 · 回合 {view.turnNumber} · 当前操作：
            <strong style={{ color: 'var(--ag-gold-bright)' }}>{activePlayerObj?.name ?? responderId}</strong>
          </span>
        </div>

        {/* Phase indicator */}
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: 4,
            padding: '3px 6px',
            borderRadius: 999,
            background: 'rgba(15, 23, 42, 0.85)',
            border: '1px solid rgba(229, 190, 120, 0.3)',
            fontSize: 12,
          }}
        >
          {[
            { key: Phase.PhasePrepare, label: '准备阶段' },
            { key: Phase.PhaseAction, label: '行动阶段' },
            { key: Phase.PhaseEnd, label: '结束阶段' },
          ].map((ph) => {
            const active = view.phase === ph.key;
            return (
              <span
                key={ph.key}
                style={{
                  padding: '3px 10px',
                  borderRadius: 999,
                  fontWeight: active ? 700 : 500,
                  background: active ? 'var(--ag-accent)' : 'transparent',
                  color: active ? '#1c1305' : 'var(--ag-muted)',
                }}
              >
                {ph.label}
              </span>
            );
          })}
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
          {view.status === MatchStatus.MatchRunning && deadlineUnixMs > 0 && (
            <CountdownBadge
              deadlineUnixMs={deadlineUnixMs}
              totalSeconds={pending?.kind === PendingKind.PendingRescue ? 15 : 30}
            />
          )}
          <button type="button" className="btn-navy" style={{ padding: '6px 12px' }} onClick={() => setShowRules(true)}>
            规则手册
          </button>
          <button type="button" className="btn-navy" style={{ padding: '6px 12px' }} onClick={() => setShowSettings(true)}>
            设置
          </button>
          <button type="button" className="btn-navy" style={{ padding: '6px 12px' }} onClick={() => void leaveSession()}>
            退出对局
          </button>
        </div>
      </header>

      {/* MAIN AREA: Tabletop + Right Sidebar */}
      <div
        style={{
          position: 'relative',
          zIndex: 2,
          display: 'grid',
          gridTemplateColumns: '1fr 270px',
          minHeight: 0,
          overflow: 'hidden',
        }}
      >
        {/* TABLETOP ARENA */}
        <div
          style={{
            display: 'grid',
            gridTemplateRows: 'auto 1fr auto',
            padding: '12px 16px',
            gap: 10,
            minHeight: 0,
            overflow: 'hidden',
          }}
        >
          {/* Top opponent row (2p: 1 centered; 3p: 2 side-by-side; 4p: opponent[1] top) */}
          <div style={{ display: 'flex', justifyContent: 'center', gap: 16, flexWrap: 'wrap' }}>
            {opponents.length === 1 && renderSeat(opponents[0], false)}
            {opponents.length === 2 && (
              <>
                {renderSeat(opponents[0], false)}
                {renderSeat(opponents[1], false)}
              </>
            )}
            {opponents.length === 3 && renderSeat(opponents[1], false)}
          </div>

          {/* Middle row: (for 4p: left seat + center arena + right seat; else center arena) */}
          <div
            style={{
              display: 'grid',
              gridTemplateColumns: opponents.length === 3 ? 'auto 1fr auto' : '1fr',
              alignItems: 'center',
              justifyItems: 'center',
              gap: 14,
              minHeight: 0,
            }}
          >
            {opponents.length === 3 && renderSeat(opponents[0], false)}

            {/* CENTER ARENA: Touch preview / Pending prompt / Guidance */}
            <div
              style={{
                display: 'flex',
                flexDirection: 'column',
                alignItems: 'center',
                justifyContent: 'center',
                gap: 10,
                padding: '14px 22px',
                borderRadius: 14,
                background: 'rgba(11, 20, 36, 0.84)',
                border: '1px solid var(--ag-border-gold)',
                boxShadow: '0 8px 28px rgba(0, 0, 0, 0.5)',
                maxWidth: 500,
                width: '100%',
                textAlign: 'center',
              }}
            >
              {errorBanner && (
                <div
                  role="alert"
                  style={{
                    width: '100%',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    gap: 8,
                    padding: '6px 10px',
                    borderRadius: 6,
                    background: 'rgba(248, 113, 113, 0.2)',
                    border: '1px solid var(--ag-damage)',
                    color: '#fecaca',
                    fontSize: 12,
                  }}
                >
                  <span>{errorBanner}</span>
                  <button type="button" onClick={clearError} style={{ color: '#fecaca', fontWeight: 700 }}>
                    ✕
                  </button>
                </div>
              )}

              {/* Opponent / AI Acting Indicator */}
              {!canLocalUserAct && (
                <div style={{ fontSize: 15, fontWeight: 700, color: 'var(--ag-gold-bright)', lineHeight: 1.6 }}>
                  {isBotActing
                    ? `AI【${activePlayerObj?.name ?? responderId}】正在思考并执行操作...`
                    : `等待【${activePlayerObj?.name ?? responderId}】操作中...`}
                </div>
              )}

              {/* Pending: ATTACK_TARGETS */}
              {canLocalUserAct && pending?.kind === PendingKind.PendingAttackTargets && (
                <>
                  <div style={{ fontSize: 15, fontWeight: 800, color: 'var(--ag-gold-bright)' }}>
                    【{EFFECT_NAME_BY_ID[pending.options.effectId ?? ''] ?? pending.promptCode}】请选择攻击目标
                  </div>
                  <div style={{ fontSize: 13, color: '#cbd5e1' }}>
                    已选 <strong>{selectedAttackTargets.length}</strong> / {maxTargets}（伤害 {pending.options.totalDamage}）
                    · 点击棋盘上的【攻击本体】、【盾】或【酒】
                  </div>
                  <div style={{ display: 'flex', gap: 10 }}>
                    <button
                      type="button"
                      className="btn-navy"
                      disabled={selectedAttackTargets.length === 0 || submitting}
                      onClick={clearSelections}
                    >
                      清空选择
                    </button>
                    <button
                      type="button"
                      className="btn-gold"
                      disabled={selectedAttackTargets.length < minTargets || submitting}
                      onClick={() => void handleConfirmAttackTargets()}
                    >
                      确认攻击
                    </button>
                  </div>
                </>
              )}

              {/* Pending: SPLIT_DAMAGE (Twin Eagles 8,8) */}
              {canLocalUserAct && pending?.kind === PendingKind.PendingSplitDamage && (
                <>
                  <div style={{ fontSize: 15, fontWeight: 800, color: 'var(--ag-gold-bright)' }}>
                    【双枪沙鹰】分配 {splitTotalRequired} 点伤害
                  </div>
                  <div style={{ fontSize: 13, color: '#cbd5e1' }}>
                    已分配 <strong>{totalSplitAllocated}</strong> / {splitTotalRequired} · 可单目标集中 2 点或两不同目标各 1 点
                  </div>
                  <div style={{ display: 'flex', gap: 10 }}>
                    <button
                      type="button"
                      className="btn-navy"
                      disabled={totalSplitAllocated === 0 || submitting}
                      onClick={clearSelections}
                    >
                      重置分配
                    </button>
                    <button
                      type="button"
                      className="btn-gold"
                      disabled={totalSplitAllocated !== splitTotalRequired || submitting}
                      onClick={() => void handleConfirmSplitDamage()}
                    >
                      确认分配
                    </button>
                  </div>
                </>
              )}

              {/* Pending: SWAP_COUNTER (Hook 9) */}
              {canLocalUserAct && pending?.kind === PendingKind.PendingSwapCounter && (
                <>
                  <div style={{ fontSize: 15, fontWeight: 800, color: 'var(--ag-gold-bright)' }}>
                    【钩子】请选择一名他方玩家的计数器进行交换
                  </div>
                  <div style={{ fontSize: 13, color: '#cbd5e1' }}>
                    {selectedSwapCounter
                      ? `已选：${players.find((p) => p.id === selectedSwapCounter.playerId)?.name ?? selectedSwapCounter.playerId} 的计数器 ${selectedSwapCounter.index + 1}`
                      : '点击棋盘上高亮的他方数字牌'}
                  </div>
                  <div style={{ display: 'flex', gap: 10 }}>
                    <button
                      type="button"
                      className="btn-navy"
                      disabled={!selectedSwapCounter || submitting}
                      onClick={clearSelections}
                    >
                      取消
                    </button>
                    <button
                      type="button"
                      className="btn-gold"
                      disabled={!selectedSwapCounter || submitting}
                      onClick={() => void handleConfirmSwapCounter()}
                    >
                      确认交换
                    </button>
                  </div>
                </>
              )}

              {/* Touch Preview */}
              {canLocalUserAct && !pending && touchPreview && selectedSource && selectedTarget && (
                <>
                  <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
                    <MiniDigit digit={touchPreview.before} label="来源" />
                    <span style={{ fontSize: 22, fontWeight: 800, color: 'var(--ag-gold-bright)' }}>+</span>
                    <MiniDigit digit={touchPreview.targetValue} label="目标" />
                    <span style={{ fontSize: 22, fontWeight: 800, color: 'var(--ag-gold-bright)' }}>=</span>
                    <MiniDigit digit={touchPreview.after} label="结果" highlight />
                  </div>

                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, justifyContent: 'center' }}>
                    {(touchPreview.effects ?? []).length > 0 ? (
                      (touchPreview.effects ?? []).map((ef) => {
                        const art = effectArt(ef.id);
                        return (
                          <span
                            key={ef.id}
                            style={{
                              display: 'inline-flex',
                              alignItems: 'center',
                              gap: 6,
                              padding: '4px 10px',
                              borderRadius: 999,
                              background: 'rgba(229, 190, 120, 0.18)',
                              border: '1px solid var(--ag-accent)',
                              color: 'var(--ag-gold-bright)',
                              fontSize: 13,
                              fontWeight: 700,
                            }}
                          >
                            {art.url && (
                              <img src={art.url} alt={ef.name} style={{ width: 20, height: 20, objectFit: 'contain' }} />
                            )}
                            触发：{ef.name}
                          </span>
                        );
                      })
                    ) : (
                      <span style={{ fontSize: 12, color: 'var(--ag-muted)' }}>无数字效果触发</span>
                    )}
                  </div>

                  <div style={{ display: 'flex', gap: 10 }}>
                    <button type="button" className="btn-navy" onClick={clearSelections}>
                      取消 (Esc)
                    </button>
                    <button
                      type="button"
                      className="btn-gold"
                      disabled={submitting}
                      onClick={() => void handleConfirmTouch()}
                    >
                      确认碰触
                    </button>
                  </div>
                </>
              )}

              {/* Idle Guidance + Direct Wine / End Action CTAs */}
              {canLocalUserAct && !pending && !touchPreview && (
                <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 10 }}>
                  <div style={{ fontSize: 14, color: '#e2e8f0', lineHeight: 1.6 }}>
                    {view.legalActions.canTouch ? (
                      selectedSource ? (
                        <>
                          已选中己方数字{' '}
                          <strong style={{ color: 'var(--ag-gold-bright)' }}>
                            {bottomPlayer?.counters[selectedSource.index]?.value}
                          </strong>
                          ，请点击任意他方存活玩家的计数器进行碰触
                        </>
                      ) : (
                        <>
                          轮到 <strong style={{ color: 'var(--ag-gold-bright)' }}>{bottomPlayer?.name}</strong>：
                          请先点击下方己方的一个数字牌
                        </>
                      )
                    ) : usableWines.length > 0 ? (
                      <>
                        本回合碰触已完成，你可以直接点击下方按钮<strong style={{ color: 'var(--ag-heal)' }}>饮酒回复 1 点体力</strong>，或结束行动。
                      </>
                    ) : (
                      <>
                        本回合碰触已完成，点击 <strong style={{ color: 'var(--ag-gold-bright)' }}>结束行动</strong> 交接下一位玩家。
                      </>
                    )}
                  </div>

                  {(usableWines.length > 0 || view.legalActions.canEndAction) && (
                    <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10, justifyContent: 'center' }}>
                      {usableWines.length > 0 && (
                        <button
                          type="button"
                          className="btn-emerald wine-usable-pulse"
                          disabled={submitting}
                          onClick={() => void handleUseWineActive(usableWines[0])}
                        >
                          {wineIcon && (
                            <img src={wineIcon} alt="酒" style={{ width: 20, height: 20, objectFit: 'contain' }} />
                          )}
                          饮酒回血 +1 HP（剩余 {usableWines.length} 瓶）
                        </button>
                      )}
                      {view.legalActions.canEndAction && (
                        <button
                          type="button"
                          className="btn-gold"
                          disabled={submitting}
                          onClick={() => void handleEndAction()}
                        >
                          结束行动
                        </button>
                      )}
                    </div>
                  )}
                </div>
              )}
            </div>

            {opponents.length === 3 && renderSeat(opponents[2], false)}
          </div>

          {/* Bottom Seat: Current Active Responder */}
          <div style={{ display: 'flex', justifyContent: 'center' }}>
            {bottomPlayer && renderSeat(bottomPlayer, true)}
          </div>
        </div>

        {/* RIGHT SIDEBAR: Event Log & Quick Rules */}
        <aside
          style={{
            display: 'flex',
            flexDirection: 'column',
            background: 'rgba(11, 19, 34, 0.9)',
            borderLeft: '1px solid var(--ag-border-gold)',
            minHeight: 0,
            overflow: 'hidden',
          }}
        >
          <div
            style={{
              display: 'grid',
              gridTemplateColumns: '1fr 1fr',
              borderBottom: '1px solid rgba(229, 190, 120, 0.25)',
            }}
          >
            <button
              type="button"
              onClick={() => setSideTab('log')}
              style={{
                padding: '10px 0',
                fontSize: 13,
                fontWeight: 700,
                color: sideTab === 'log' ? 'var(--ag-gold-bright)' : 'var(--ag-muted)',
                borderBottom: sideTab === 'log' ? '2px solid var(--ag-accent)' : '2px solid transparent',
              }}
            >
              战斗日志 ({logLines.length})
            </button>
            <button
              type="button"
              onClick={() => setSideTab('quick')}
              style={{
                padding: '10px 0',
                fontSize: 13,
                fontWeight: 700,
                color: sideTab === 'quick' ? 'var(--ag-gold-bright)' : 'var(--ag-muted)',
                borderBottom: sideTab === 'quick' ? '2px solid var(--ag-accent)' : '2px solid transparent',
              }}
            >
              组合速查
            </button>
          </div>

          <div style={{ flex: 1, overflowY: 'auto', padding: '10px 12px', display: 'flex', flexDirection: 'column', gap: 6 }}>
            {sideTab === 'log' ? (
              <>
                {logLines.map((line) => (
                  <div
                    key={line.seq}
                    style={{
                      fontSize: 12,
                      lineHeight: 1.5,
                      color: line.text.startsWith('——') ? 'var(--ag-gold-bright)' : '#cbd5e1',
                      padding: '4px 6px',
                      borderRadius: 6,
                      background: line.text.startsWith('——') ? 'rgba(229, 190, 120, 0.1)' : 'rgba(15, 23, 42, 0.5)',
                    }}
                  >
                    {line.text}
                  </div>
                ))}
                <div ref={logEndRef} />
              </>
            ) : (
              COMBO_RULES.map((c) => (
                <div
                  key={c.id}
                  style={{
                    fontSize: 12,
                    padding: '6px 8px',
                    borderRadius: 6,
                    background: 'rgba(15, 23, 42, 0.65)',
                    border: '1px solid rgba(148, 163, 184, 0.14)',
                  }}
                >
                  <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 2 }}>
                    <strong style={{ color: 'var(--ag-gold-bright)' }}>{c.name}</strong>
                    <span style={{ fontFamily: 'var(--ag-font-mono)', color: '#93c5fd' }}>{c.digits}</span>
                  </div>
                  <div style={{ color: 'var(--ag-muted)', lineHeight: 1.35 }}>{c.summary}</div>
                </div>
              ))
            )}
          </div>
        </aside>
      </div>

      {/* BOTTOM ACTION BAR */}
      <footer
        style={{
          position: 'relative',
          zIndex: 5,
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          padding: '0 20px',
          background: 'rgba(11, 19, 34, 0.94)',
          borderTop: '1px solid var(--ag-border-gold)',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 16, fontSize: 13 }}>
          <span>
            已碰触：
            <strong style={{ color: view.touchUsed >= view.touchBudget ? 'var(--ag-heal)' : 'var(--ag-gold-bright)' }}>
              {view.touchUsed}/{view.touchBudget}
            </strong>
          </span>

          {canLocalUserAct && usableWines.length > 0 ? (
            <button
              type="button"
              className="btn-emerald"
              disabled={submitting}
              style={{ padding: '6px 14px', fontSize: 13 }}
              onClick={() => void handleUseWineActive(usableWines[0])}
            >
              {wineIcon && <img src={wineIcon} alt="酒" style={{ width: 18, height: 18, objectFit: 'contain' }} />}
              饮酒回血 +1 HP（可用 {usableWines.length} 瓶）
            </button>
          ) : totalStoredWines > 0 ? (
            <span
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                gap: 5,
                fontSize: 12,
                color: '#86efac',
                background: 'rgba(34, 197, 94, 0.12)',
                border: '1px solid rgba(74, 222, 128, 0.35)',
                padding: '4px 10px',
                borderRadius: 999,
              }}
            >
              {wineIcon && <img src={wineIcon} alt="酒" style={{ width: 14, height: 14, objectFit: 'contain' }} />}
              已储存酒 ×{totalStoredWines}（满血暂无需饮用）
            </span>
          ) : null}
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
          {endActionDisabledReason && !view.legalActions.canEndAction && (
            <span style={{ fontSize: 12, color: 'var(--ag-muted)' }}>{endActionDisabledReason}</span>
          )}
          <button
            type="button"
            className="btn-gold"
            disabled={!canLocalUserAct || !view.legalActions.canEndAction || submitting}
            title={endActionDisabledReason}
            onClick={() => void handleEndAction()}
          >
            结束行动
          </button>
        </div>
      </footer>

      {/* MANDATORY RESCUE MODAL (highest priority, only for human responder) */}
      {canLocalUserAct && pending?.kind === PendingKind.PendingRescue && (
        <RescueModal
          view={view}
          pending={pending}
          deadlineUnixMs={deadlineUnixMs}
          submitting={submitting}
          onUseWine={(wineId) =>
            void submitCommand({
              kind: CommandKind.CmdRescueWine,
              rescueWine: { requestId: pending.requestId, wineId },
            })
          }
          onPass={() =>
            void submitCommand({
              kind: CommandKind.CmdPassRescue,
              passRescue: { requestId: pending.requestId },
            })
          }
        />
      )}

      {/* RESULT OVERLAY */}
      {view.status === MatchStatus.MatchFinished && (
        <ResultModal
          view={view}
          avatarMap={avatarMap}
          onRematch={() => void handleRematch()}
          onBackHome={() => void leaveSession()}
        />
      )}

      {/* NON-BLOCKING CARD COLLISION & COMBAT FX OVERLAY */}
      <BattleEffectsLayer />
    </div>
  );
}

function MiniDigit({ digit, label, highlight = false }: { digit: number; label: string; highlight?: boolean }) {
  const url = digitAssetUrl(digit);
  return (
    <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 3 }}>
      <div
        style={{
          width: 48,
          height: 64,
          borderRadius: 8,
          padding: 2,
          background: '#0d1729',
          border: `2px solid ${highlight ? 'var(--ag-gold-bright)' : 'rgba(229, 190, 120, 0.4)'}`,
          boxShadow: highlight ? '0 0 14px rgba(229, 190, 120, 0.55)' : 'none',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
        }}
      >
        {url ? (
          <img src={url} alt={`数字 ${digit}`} style={{ width: '100%', height: '100%', objectFit: 'contain' }} />
        ) : (
          <span style={{ fontFamily: 'var(--ag-font-mono)', fontSize: 22, fontWeight: 800 }}>{digit}</span>
        )}
      </div>
      <span style={{ fontSize: 11, color: highlight ? 'var(--ag-gold-bright)' : 'var(--ag-muted)' }}>{label}</span>
    </div>
  );
}
