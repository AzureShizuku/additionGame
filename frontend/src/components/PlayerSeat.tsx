import {
  PendingKind,
  TargetKind,
  type CounterRef,
  type DamageAllocation,
  type GameView,
  type PlayerView,
  type TargetRef,
} from '../../bindings/additiongame/internal/game/models';
import { assetUrl, digitAssetUrl } from '../assets/registry';
import { sameTargetRef } from '../stores/uiStore';

interface PlayerSeatProps {
  player: PlayerView;
  avatarKey: string;
  view: GameView;
  isActiveActor: boolean;
  isBottomSeat: boolean;
  selectedSource: CounterRef | null;
  selectedTarget: CounterRef | null;
  selectedAttackTargets: TargetRef[];
  splitAllocations: DamageAllocation[];
  selectedSwapCounter: CounterRef | null;
  onSelectSourceCounter: (ref: CounterRef) => void;
  onSelectTouchTargetCounter: (ref: CounterRef) => void;
  onSelectSwapCounter: (ref: CounterRef) => void;
  onClickAttackTarget: (target: TargetRef) => void;
  onAdjustSplit: (target: TargetRef, delta: number) => void;
  onUseWineActive: (wineId: string) => void;
}

export function PlayerSeat({
  player,
  avatarKey,
  view,
  isActiveActor,
  isBottomSeat,
  selectedSource,
  selectedTarget,
  selectedAttackTargets,
  splitAllocations,
  selectedSwapCounter,
  onSelectSourceCounter,
  onSelectTouchTargetCounter,
  onSelectSwapCounter,
  onClickAttackTarget,
  onAdjustSplit,
  onUseWineActive,
}: PlayerSeatProps) {
  const pending = view.pending;
  const isDead = player.life === 'DEAD';
  const isDying = player.life === 'DYING';
  const isCurrentTurn = view.currentPlayerId === player.id;

  const validTargets = pending?.options.validTargets ?? [];
  const validSwapCounters = pending?.options.validCounters ?? [];
  const isAttackMode = pending?.kind === PendingKind.PendingAttackTargets;
  const isSplitMode = pending?.kind === PendingKind.PendingSplitDamage;
  const isSwapMode = pending?.kind === PendingKind.PendingSwapCounter;

  const isTargetValid = (t: TargetRef) => validTargets.some((v) => sameTargetRef(v, t));
  const isTargetSelected = (t: TargetRef) => selectedAttackTargets.some((s) => sameTargetRef(s, t));
  const splitAmountFor = (t: TargetRef) =>
    splitAllocations.find((a) => sameTargetRef(a.target, t))?.amount ?? 0;

  const bodyRef: TargetRef = { kind: TargetKind.TargetPlayer, playerId: player.id };
  const canTargetBody = (isAttackMode || isSplitMode) && isTargetValid(bodyRef);
  const bodySelected = isTargetSelected(bodyRef);
  const bodySplitAmt = splitAmountFor(bodyRef);

  const avUrl = assetUrl(avatarKey);
  const hpIcon = assetUrl('status_hp');
  const shieldIcon = assetUrl('status_shield');
  const extraShieldIcon = assetUrl('status_extra-shield');
  const wineIcon = assetUrl('status_wine');
  const deadIcon = assetUrl('status_dead');
  const dyingIcon = assetUrl('status_dying');

  const canTouchSource =
    !pending && isActiveActor && view.legalActions.canTouch && !isDead;

  return (
    <div
      data-testid={`seat-${player.id}`}
      style={{
        display: 'flex',
        flexDirection: 'column',
        gap: 8,
        padding: isBottomSeat ? '12px 18px' : '10px 14px',
        borderRadius: 12,
        background: isCurrentTurn
          ? 'linear-gradient(180deg, rgba(30, 48, 74, 0.94) 0%, rgba(16, 28, 46, 0.96) 100%)'
          : 'var(--ag-navy-glass)',
        border: `2px solid ${
          isDying
            ? 'var(--ag-damage)'
            : isCurrentTurn
              ? 'var(--ag-accent)'
              : 'rgba(148, 163, 184, 0.26)'
        }`,
        boxShadow: isCurrentTurn
          ? '0 0 22px rgba(229, 190, 120, 0.28), 0 8px 24px rgba(0, 0, 0, 0.45)'
          : '0 6px 18px rgba(0, 0, 0, 0.4)',
        opacity: isDead ? 0.52 : 1,
        minWidth: isBottomSeat ? 360 : 250,
        transition: 'border-color 0.18s ease, box-shadow 0.18s ease',
      }}
    >
      {/* Top Row: Avatar, Name, HP, Extra Shields, Separate Body Target Hit Area */}
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
          <div
            style={{
              position: 'relative',
              width: 44,
              height: 44,
              borderRadius: 8,
              overflow: 'hidden',
              border: `2px solid ${isCurrentTurn ? 'var(--ag-gold-bright)' : 'var(--ag-border-gold)'}`,
              background: '#0f172a',
              flexShrink: 0,
            }}
          >
            {avUrl && (
              <img
                src={avUrl}
                alt={player.name}
                style={{
                  width: '100%',
                  height: '100%',
                  objectFit: 'cover',
                  filter: isDead ? 'grayscale(100%)' : 'none',
                }}
              />
            )}
            {isDead && deadIcon && (
              <img
                src={deadIcon}
                alt="已阵亡"
                style={{
                  position: 'absolute',
                  inset: 4,
                  width: 32,
                  height: 32,
                  objectFit: 'contain',
                }}
              />
            )}
            {isDying && dyingIcon && (
              <img
                src={dyingIcon}
                alt="濒死"
                style={{
                  position: 'absolute',
                  inset: 4,
                  width: 32,
                  height: 32,
                  objectFit: 'contain',
                }}
              />
            )}
          </div>

          <div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
              <span style={{ fontWeight: 700, fontSize: 15, color: isCurrentTurn ? 'var(--ag-gold-bright)' : 'var(--ag-text)' }}>
                {player.name}
              </span>
              {isCurrentTurn && !isDead && (
                <span
                  style={{
                    fontSize: 11,
                    fontWeight: 700,
                    color: '#1c1305',
                    background: 'var(--ag-gold-bright)',
                    padding: '1px 6px',
                    borderRadius: 4,
                  }}
                >
                  当前行动
                </span>
              )}
              {isDead && (
                <span style={{ fontSize: 11, color: '#94a3b8', background: 'rgba(15,23,42,0.8)', padding: '1px 6px', borderRadius: 4 }}>
                  已阵亡
                </span>
              )}
            </div>

            <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginTop: 3 }}>
              <span
                aria-label={`体力 ${player.hp}/${player.maxHp}`}
                style={{
                  display: 'inline-flex',
                  alignItems: 'center',
                  gap: 4,
                  fontSize: 13,
                  fontWeight: 700,
                  color: player.hp <= 1 ? 'var(--ag-damage)' : 'var(--ag-text)',
                }}
              >
                {hpIcon && <img src={hpIcon} alt="HP" style={{ width: 16, height: 16, objectFit: 'contain' }} />}
                {player.hp}/{player.maxHp}
              </span>

              {/* Extra Shields: display-only, NEVER clickable as attack target */}
              {player.extraShields > 0 && (
                <span
                  title="额外护盾（不可直接指定攻击，抵挡本体伤害）"
                  style={{
                    display: 'inline-flex',
                    alignItems: 'center',
                    gap: 4,
                    fontSize: 12,
                    fontWeight: 700,
                    color: '#fcd34d',
                    background: 'rgba(229, 190, 120, 0.14)',
                    border: '1px solid rgba(229, 190, 120, 0.35)',
                    padding: '1px 6px',
                    borderRadius: 999,
                  }}
                >
                  {extraShieldIcon && (
                    <img src={extraShieldIcon} alt="额外护盾" style={{ width: 14, height: 14, objectFit: 'contain' }} />
                  )}
                  额外盾 ×{player.extraShields}
                </span>
              )}
            </div>
          </div>
        </div>

        {/* Dedicated Player Body Target Hit Area (isolated from counters & resources) */}
        {canTargetBody && isAttackMode && (
          <button
            type="button"
            data-testid={`target-body-${player.id}`}
            onClick={() => onClickAttackTarget(bodyRef)}
            style={{
              padding: '6px 12px',
              borderRadius: 8,
              fontSize: 12,
              fontWeight: 700,
              border: `2px solid ${bodySelected ? 'var(--ag-gold-bright)' : 'var(--ag-damage)'}`,
              background: bodySelected ? 'rgba(229, 190, 120, 0.28)' : 'rgba(248, 113, 113, 0.18)',
              color: bodySelected ? 'var(--ag-gold-bright)' : '#fecaca',
            }}
          >
            {bodySelected ? '✓ 已选本体' : '攻击本体'}
          </button>
        )}

        {canTargetBody && isSplitMode && (
          <div style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
            <button
              type="button"
              className="btn-navy"
              style={{ padding: '4px 8px', fontSize: 12 }}
              disabled={bodySplitAmt <= 0}
              onClick={() => onAdjustSplit(bodyRef, -1)}
            >
              -
            </button>
            <span
              style={{
                minWidth: 56,
                textAlign: 'center',
                fontSize: 12,
                fontWeight: 700,
                color: bodySplitAmt > 0 ? 'var(--ag-gold-bright)' : '#fecaca',
              }}
            >
              本体 {bodySplitAmt > 0 ? `×${bodySplitAmt}` : '0'}
            </span>
            <button
              type="button"
              className="btn-danger"
              style={{ padding: '4px 8px', fontSize: 12 }}
              onClick={() => onAdjustSplit(bodyRef, +1)}
            >
              +1
            </button>
          </div>
        )}
      </div>

      {/* Counter Digit Cards + Bound Independent Resources */}
      <div style={{ display: 'flex', gap: 14, justifyContent: 'center', alignItems: 'flex-start' }}>
        {player.counters.map((counter) => {
          const ref: CounterRef = { playerId: player.id, index: counter.index };
          const dUrl = digitAssetUrl(counter.value);

          const isSelectedSrc =
            selectedSource?.playerId === ref.playerId && selectedSource?.index === ref.index;
          const isSelectedDst =
            selectedTarget?.playerId === ref.playerId && selectedTarget?.index === ref.index;
          const isSelectedSwap =
            selectedSwapCounter?.playerId === ref.playerId && selectedSwapCounter?.index === ref.index;

          const canBeTouchDst =
            !pending &&
            selectedSource !== null &&
            selectedSource.playerId !== player.id &&
            !isDead &&
            (view.legalActions.touchOptions ?? []).some(
              (o) =>
                o.source.playerId === selectedSource.playerId &&
                o.source.index === selectedSource.index &&
                o.target.playerId === ref.playerId &&
                o.target.index === ref.index,
            );

          const canBeSwapDst =
            isSwapMode &&
            validSwapCounters.some((c) => c.playerId === ref.playerId && c.index === ref.index);

          const clickableCounter = canTouchSource || canBeTouchDst || canBeSwapDst;

          const handleCounterClick = () => {
            if (canBeSwapDst) {
              onSelectSwapCounter(ref);
            } else if (canBeTouchDst) {
              onSelectTouchTargetCounter(ref);
            } else if (canTouchSource) {
              onSelectSourceCounter(ref);
            }
          };

          const shieldRef: TargetRef | null = counter.shield
            ? { kind: TargetKind.TargetShield, playerId: player.id, resourceId: counter.shield.id }
            : null;
          const canTargetShield = shieldRef !== null && (isAttackMode || isSplitMode) && isTargetValid(shieldRef);

          return (
            <div
              key={counter.index}
              style={{
                display: 'flex',
                flexDirection: 'column',
                alignItems: 'center',
                gap: 6,
                minWidth: 82,
              }}
            >
              <button
                type="button"
                data-testid={`counter-${player.id}-${counter.index}`}
                aria-label={`${player.name} 计数器 ${counter.index}：数字 ${counter.value}`}
                disabled={!clickableCounter}
                onClick={handleCounterClick}
                style={{
                  position: 'relative',
                  width: isBottomSeat ? 72 : 60,
                  height: isBottomSeat ? 98 : 82,
                  minWidth: 48,
                  minHeight: 48,
                  padding: 2,
                  borderRadius: 10,
                  background: '#0d1729',
                  border: `2px solid ${
                    isSelectedSrc || isSelectedSwap
                      ? 'var(--ag-gold-bright)'
                      : isSelectedDst
                        ? '#60a5fa'
                        : canBeTouchDst || canBeSwapDst
                          ? 'var(--ag-accent)'
                          : 'rgba(229, 190, 120, 0.35)'
                  }`,
                  boxShadow:
                    isSelectedSrc || isSelectedDst || isSelectedSwap
                      ? '0 0 16px rgba(229, 190, 120, 0.65)'
                      : canBeTouchDst || canBeSwapDst
                        ? '0 0 10px rgba(96, 165, 250, 0.45)'
                        : '0 4px 10px rgba(0, 0, 0, 0.45)',
                  transform: isSelectedSrc || isSelectedDst || isSelectedSwap ? 'translateY(-4px)' : 'none',
                  transition: 'transform 0.14s ease, box-shadow 0.14s ease, border-color 0.14s ease',
                  opacity: 1,
                }}
              >
                <div
                  key={`${counter.index}-${counter.value}`}
                  className="card-digit-flip"
                  style={{ width: '100%', height: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}
                >
                  {dUrl ? (
                    <img
                      src={dUrl}
                      alt={`数字 ${counter.value}`}
                      style={{
                        width: '100%',
                        height: '100%',
                        objectFit: 'contain',
                        borderRadius: 7,
                        display: 'block',
                      }}
                    />
                  ) : (
                    <span
                      style={{
                        fontFamily: 'var(--ag-font-mono)',
                        fontSize: 30,
                        fontWeight: 800,
                        color: 'var(--ag-gold-bright)',
                      }}
                    >
                      {counter.value}
                    </span>
                  )}
                </div>
                {(canBeTouchDst || canBeSwapDst) && (
                  <span
                    style={{
                      position: 'absolute',
                      bottom: -8,
                      left: '50%',
                      transform: 'translateX(-50%)',
                      fontSize: 10,
                      fontWeight: 700,
                      padding: '1px 5px',
                      borderRadius: 4,
                      background: isSelectedDst || isSelectedSwap ? 'var(--ag-gold-bright)' : '#1e3a5f',
                      color: isSelectedDst || isSelectedSwap ? '#1c1305' : '#e0f2fe',
                      whiteSpace: 'nowrap',
                    }}
                  >
                    {canBeSwapDst ? (isSelectedSwap ? '已选交换' : '可交换') : isSelectedDst ? '已选目标' : '可碰触'}
                  </span>
                )}
              </button>

              {/* Bound Normal Shield & Wines (independent hit areas!) */}
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 4, justifyContent: 'center', minHeight: 26 }}>
                {counter.shield && shieldRef && (
                  isSplitMode && canTargetShield ? (
                    <div style={{ display: 'inline-flex', alignItems: 'center', gap: 2 }}>
                      <button
                        type="button"
                        className="btn-navy"
                        style={{ padding: '2px 5px', fontSize: 11 }}
                        disabled={splitAmountFor(shieldRef) <= 0}
                        onClick={() => onAdjustSplit(shieldRef, -1)}
                      >
                        -
                      </button>
                      <span style={{ fontSize: 11, color: '#93c5fd', fontWeight: 700 }}>
                        盾{splitAmountFor(shieldRef) > 0 ? `×${splitAmountFor(shieldRef)}` : ''}
                      </span>
                      <button
                        type="button"
                        className="btn-danger"
                        style={{ padding: '2px 5px', fontSize: 11 }}
                        onClick={() => onAdjustSplit(shieldRef, +1)}
                      >
                        +
                      </button>
                    </div>
                  ) : (
                    <button
                      type="button"
                      data-testid={`resource-shield-${counter.shield.id}`}
                      disabled={!canTargetShield}
                      onClick={() => canTargetShield && onClickAttackTarget(shieldRef)}
                      title={`普通护盾 (${counter.shield.id})`}
                      style={{
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: 4,
                        padding: '3px 7px',
                        borderRadius: 6,
                        fontSize: 11,
                        fontWeight: 700,
                        background: isTargetSelected(shieldRef)
                          ? 'rgba(229, 190, 120, 0.3)'
                          : 'rgba(59, 130, 246, 0.22)',
                        border: `1.5px solid ${
                          isTargetSelected(shieldRef)
                            ? 'var(--ag-gold-bright)'
                            : canTargetShield
                              ? 'var(--ag-damage)'
                              : 'var(--ag-shield)'
                        }`,
                        color: '#bfdbfe',
                        opacity: 1,
                      }}
                    >
                      {shieldIcon && (
                        <img src={shieldIcon} alt="普通盾" style={{ width: 14, height: 14, objectFit: 'contain' }} />
                      )}
                      {isTargetSelected(shieldRef) ? '✓ 盾' : canTargetShield ? '攻盾' : '盾'}
                    </button>
                  )
                )}

                {(counter.wines ?? []).map((w, wIdx) => {
                  const wineRef: TargetRef = {
                    kind: TargetKind.TargetWine,
                    playerId: player.id,
                    resourceId: w.id,
                  };
                  const canTargetWine = (isAttackMode || isSplitMode) && isTargetValid(wineRef);
                  const canDrinkNow = !pending && isActiveActor && w.usableNow;

                  if (isSplitMode && canTargetWine) {
                    const amt = splitAmountFor(wineRef);
                    return (
                      <div key={w.id} style={{ display: 'inline-flex', alignItems: 'center', gap: 2 }}>
                        <button
                          type="button"
                          className="btn-navy"
                          style={{ padding: '2px 5px', fontSize: 11 }}
                          disabled={amt <= 0}
                          onClick={() => onAdjustSplit(wineRef, -1)}
                        >
                          -
                        </button>
                        <span style={{ fontSize: 11, color: '#86efac', fontWeight: 700 }}>
                          酒{amt > 0 ? `×${amt}` : ''}
                        </span>
                        <button
                          type="button"
                          className="btn-danger"
                          style={{ padding: '2px 5px', fontSize: 11 }}
                          onClick={() => onAdjustSplit(wineRef, +1)}
                        >
                          +
                        </button>
                      </div>
                    );
                  }

                  return (
                    <button
                      key={w.id}
                      type="button"
                      className={canDrinkNow && !canTargetWine ? 'wine-usable-pulse' : undefined}
                      data-testid={`resource-wine-${w.id}`}
                      disabled={!canTargetWine && !canDrinkNow}
                      onClick={() => {
                        if (canTargetWine) {
                          onClickAttackTarget(wineRef);
                        } else if (canDrinkNow) {
                          onUseWineActive(w.id);
                        }
                      }}
                      title={
                        canTargetWine
                          ? `点击指定摧毁酒 (${w.id})`
                          : canDrinkNow
                            ? `点击立即饮酒回复 1 点体力，不消耗碰触次数 (${w.id})`
                            : `已储存的酒 #${wIdx + 1}（满血暂无需饮用，受伤后可随时在己方回合饮用或用于濒死救援）`
                      }
                      style={{
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: 4,
                        padding: canDrinkNow && !canTargetWine ? '4px 9px' : '3px 7px',
                        borderRadius: 6,
                        fontSize: 11,
                        fontWeight: 800,
                        background: isTargetSelected(wineRef)
                          ? 'rgba(229, 190, 120, 0.3)'
                          : canDrinkNow
                            ? 'rgba(34, 197, 94, 0.34)'
                            : 'rgba(34, 197, 94, 0.14)',
                        border: `1.5px solid ${
                          isTargetSelected(wineRef)
                            ? 'var(--ag-gold-bright)'
                            : canTargetWine
                              ? 'var(--ag-damage)'
                              : canDrinkNow
                                ? '#4ade80'
                                : 'rgba(74, 222, 128, 0.45)'
                        }`,
                        color: canDrinkNow ? '#ecfdf5' : '#bbf7d0',
                        opacity: 1,
                      }}
                    >
                      {wineIcon && (
                        <img src={wineIcon} alt="酒" style={{ width: 15, height: 15, objectFit: 'contain' }} />
                      )}
                      {isTargetSelected(wineRef)
                        ? '✓ 酒'
                        : canTargetWine
                          ? '攻酒'
                          : canDrinkNow
                            ? '点我饮酒 +1'
                            : '酒'}
                    </button>
                  );
                })}
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
