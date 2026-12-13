import { describe, expect, it, vi } from 'vitest';
import {
  EventType,
  LifeStatus,
  MatchStatus,
  Phase,
  TargetKind,
  type GameView,
} from '../../bindings/additiongame/internal/game/models';
import type { SessionUpdate } from '../../bindings/additiongame/internal/session/models';
import type { GameAPI } from '../services/gameApi';
import { useGameStore } from './gameStore';
import { useUIStore } from './uiStore';

function makeMockView(version: number, lastEventSeq: number): GameView {
  return {
    matchId: 'm-1',
    ruleVersion: 'v1.0',
    version,
    lastEventSeq,
    status: MatchStatus.MatchRunning,
    roundNumber: 1,
    turnNumber: 1,
    currentPlayerId: 'p1',
    phase: Phase.PhaseAction,
    touchBudget: 1,
    touchUsed: 0,
    players: [
      {
        id: 'p1',
        name: '玩家 A',
        characterId: 'default',
        hp: 4,
        maxHp: 4,
        life: LifeStatus.LifeAlive,
        counters: [
          { index: 0, value: 1 },
          { index: 1, value: 1 },
        ],
        extraShields: 0,
        actionOrdinal: 1,
      },
      {
        id: 'p2',
        name: '玩家 B',
        characterId: 'default',
        hp: 4,
        maxHp: 4,
        life: LifeStatus.LifeAlive,
        counters: [
          { index: 0, value: 1 },
          { index: 1, value: 1 },
        ],
        extraShields: 0,
        actionOrdinal: 0,
      },
    ],
    legalActions: {
      canTouch: true,
      canEndAction: false,
      pendingAction: false,
    },
  };
}

describe('gameStore update deduplication and resync (I08)', () => {
  it('ignores duplicate/stale versions and resyncs on version gaps', async () => {
    const resyncView = makeMockView(5, 10);
    const getSession = vi.fn().mockResolvedValue({
      active: true,
      sessionId: 'sess-1',
      mode: 'local',
      activeActorId: 'p1',
      view: resyncView,
      events: [{ seq: 10, version: 5, type: EventType.EventTurnStarted }],
    });

    const mockApi: GameAPI = {
      startLocal: vi.fn().mockResolvedValue({
        active: true,
        sessionId: 'sess-1',
        mode: 'local',
        activeActorId: 'p1',
        view: makeMockView(0, 1),
        events: [{ seq: 1, version: 0, type: EventType.EventMatchStarted }],
      }),
      createRoom: vi.fn(),
      joinRoom: vi.fn(),
      setReady: vi.fn(),
      startMatch: vi.fn(),
      getSession,
      getSnapshot: vi.fn(),
      submitCommand: vi.fn(),
      previewTouch: vi.fn(),
      leaveSession: vi.fn().mockResolvedValue(undefined),
      getSettings: vi.fn(),
      saveSettings: vi.fn(),
      onGameUpdate: vi.fn().mockReturnValue(() => {}),
      onLobbyUpdate: vi.fn().mockReturnValue(() => {}),
      onConnectionUpdate: vi.fn().mockReturnValue(() => {}),
    };

    useGameStore.getState().setApi(mockApi);
    const ok = await useGameStore.getState().startLocal({
      players: [
        { name: '玩家 A', avatarKey: 'avatar_1', isBot: false },
        { name: '玩家 B', avatarKey: 'avatar_2', isBot: false },
      ],
      seed: 1,
      keepSeatOrder: true,
    });
    expect(ok).toBe(true);

    // Apply sequential version 1 update.
    const upd1: SessionUpdate = {
      sessionId: 'sess-1',
      matchId: 'm-1',
      version: 1,
      fromEventSeq: 2,
      toEventSeq: 2,
      events: [{ seq: 2, version: 1, type: EventType.EventTouchPerformed }],
      view: makeMockView(1, 2),
      activeActorId: 'p1',
    };
    useGameStore.getState().applySessionUpdate(upd1);
    expect(useGameStore.getState().lastVersion).toBe(1);
    expect(useGameStore.getState().events.length).toBe(2);

    // Duplicate version 1 is ignored (no double events).
    useGameStore.getState().applySessionUpdate(upd1);
    expect(useGameStore.getState().events.length).toBe(2);

    // Version gap (1 -> 5) triggers resync via getSession().
    useGameStore.getState().applySessionUpdate({
      ...upd1,
      version: 5,
      fromEventSeq: 9,
      toEventSeq: 10,
    });
    await vi.waitFor(() => {
      expect(getSession).toHaveBeenCalledTimes(1);
      expect(useGameStore.getState().lastVersion).toBe(5);
    });
  });
});

describe('uiStore split damage allocation bounds', () => {
  it('enforces total damage 2 and distinct targets', () => {
    useUIStore.getState().clearSelections();
    const tBody = { kind: TargetKind.TargetPlayer, playerId: 'p2' };
    const tShield = { kind: TargetKind.TargetShield, playerId: 'p2', resourceId: 'sh_1' };

    useUIStore.getState().adjustSplitAllocation(tBody, 1, 2, 2);
    useUIStore.getState().adjustSplitAllocation(tShield, 1, 2, 2);
    // Attempt to exceed totalDamage=2 should be ignored.
    useUIStore.getState().adjustSplitAllocation(tBody, 1, 2, 2);

    const allocs = useUIStore.getState().splitAllocations;
    expect(allocs).toHaveLength(2);
    expect(allocs.reduce((s, a) => s + a.amount, 0)).toBe(2);
  });
});
