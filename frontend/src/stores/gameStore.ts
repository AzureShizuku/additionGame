import { create } from 'zustand';
import type {
  CommandResult,
  CreateRoomRequest,
  JoinRoomRequest,
  StartLocalRequest,
} from '../../bindings/additiongame/internal/desktop/models';
import type {
  Command,
  CounterRef,
  Event,
  GameView,
  PlayerID,
  TouchPreview,
} from '../../bindings/additiongame/internal/game/models';
import type { LobbyView } from '../../bindings/additiongame/internal/protocol/models';
import type { ConnectionState, SessionUpdate } from '../../bindings/additiongame/internal/session/models';
import { wailsGameApi, type GameAPI } from '../services/gameApi';
import { playSfxForEvents } from '../services/sound';
import { useUIStore } from './uiStore';

let cmdCounter = 0;
export function nextCommandId(): string {
  cmdCounter += 1;
  return `ui-${Date.now()}-${cmdCounter}`;
}

interface GameStateStore {
  api: GameAPI;
  sessionId: string | null;
  mode: 'local' | 'remote' | null;
  myPlayerId: PlayerID | null;
  activeActorId: PlayerID | null;
  lobby: LobbyView | null;
  connection: ConnectionState | null;
  view: GameView | null;
  events: Event[];
  latestBatchEvents: Event[];
  fxSeq: number;
  deadlineUnixMs: number;
  avatarMap: Record<string, string>;
  botPlayerIds: PlayerID[];
  lastVersion: number;
  lastEventSeq: number;
  submitting: boolean;
  errorBanner: string | null;

  setApi: (api: GameAPI) => void;
  subscribeUpdates: () => () => void;
  startLocal: (req: StartLocalRequest) => Promise<boolean>;
  createRoom: (req: CreateRoomRequest) => Promise<boolean>;
  joinRoom: (req: JoinRoomRequest) => Promise<boolean>;
  setReady: (ready: boolean) => Promise<void>;
  startOnlineMatch: () => Promise<void>;
  resync: () => Promise<void>;
  previewTouch: (src: CounterRef, dst: CounterRef) => Promise<TouchPreview | null>;
  submitCommand: (cmd: Omit<Command, 'commandId' | 'matchId' | 'expectedVersion'>) => Promise<CommandResult | null>;
  leaveSession: () => Promise<void>;
  clearError: () => void;
  applySessionUpdate: (upd: SessionUpdate) => void;
}

export const useGameStore = create<GameStateStore>((set, get) => ({
  api: wailsGameApi,
  sessionId: null,
  mode: null,
  myPlayerId: null,
  activeActorId: null,
  lobby: null,
  connection: null,
  view: null,
  events: [],
  latestBatchEvents: [],
  fxSeq: 0,
  deadlineUnixMs: 0,
  avatarMap: {},
  botPlayerIds: [],
  lastVersion: -1,
  lastEventSeq: 0,
  submitting: false,
  errorBanner: null,

  setApi: (api) => set({ api }),

  subscribeUpdates: () => {
    const { api } = get();
    const unsubGame = api.onGameUpdate((upd) => get().applySessionUpdate(upd));
    const unsubLobby = api.onLobbyUpdate((lv) => {
      const avatarMap: Record<string, string> = {};
      for (const m of lv.members ?? []) {
        if (m.avatarKey) avatarMap[m.playerId] = m.avatarKey;
      }
      set({ lobby: lv, avatarMap });
    });
    const unsubConn = api.onConnectionUpdate((cs) => set({ connection: cs }));
    return () => {
      unsubGame();
      unsubLobby();
      unsubConn();
    };
  },

  applySessionUpdate: (upd) => {
    const state = get();
    if (!state.sessionId || upd.sessionId !== state.sessionId) {
      return;
    }
    if (upd.version <= state.lastVersion && state.view?.matchId === upd.matchId) {
      return;
    }
    if (state.view?.matchId === upd.matchId && state.lastVersion >= 0 && upd.version > state.lastVersion + 1) {
      void get().resync();
      return;
    }

    const isNewMatch = state.view?.matchId !== upd.matchId;
    const incomingEvents = isNewMatch
      ? (upd.events ?? [])
      : (upd.events ?? []).filter((e) => e.seq > state.lastEventSeq);
    const nextEvents = isNewMatch ? incomingEvents : [...state.events, ...incomingEvents];
    const nextLastSeq = incomingEvents.length > 0
      ? incomingEvents[incomingEvents.length - 1].seq
      : Math.max(isNewMatch ? 0 : state.lastEventSeq, upd.toEventSeq);

    useUIStore.getState().clearSelections();
    playSfxForEvents(incomingEvents);
    set({
      view: upd.view,
      activeActorId: upd.activeActorId,
      events: nextEvents,
      latestBatchEvents: incomingEvents,
      fxSeq: state.fxSeq + 1,
      deadlineUnixMs: upd.deadlineUnixMs ?? 0,
      lastVersion: upd.version,
      lastEventSeq: nextLastSeq,
      errorBanner: null,
    });
    if (useUIStore.getState().scene !== 'battle') {
      useUIStore.getState().setScene('battle');
    }
  },

  startLocal: async (req) => {
    const { api } = get();
    set({ submitting: true, errorBanner: null });
    try {
      const sv = await api.startLocal(req);
      if (!sv.active || !sv.view) {
        set({ submitting: false, errorBanner: '无法启动本地对局' });
        return false;
      }
      const events = sv.events ?? [];
      const lastSeq = events.length > 0 ? events[events.length - 1].seq : sv.view.lastEventSeq;
      const avatarMap: Record<string, string> = {};
      if (sv.avatarMap) {
        for (const [k, v] of Object.entries(sv.avatarMap)) {
          if (v) avatarMap[k] = v;
        }
      }
      useUIStore.getState().clearSelections();
      set({
        sessionId: sv.sessionId ?? null,
        mode: 'local',
        myPlayerId: null,
        activeActorId: sv.activeActorId ?? sv.view.currentPlayerId,
        lobby: null,
        connection: null,
        view: sv.view,
        events,
        latestBatchEvents: [],
        fxSeq: 0,
        deadlineUnixMs: sv.deadlineUnixMs ?? 0,
        avatarMap,
        botPlayerIds: sv.botPlayerIds ?? [],
        lastVersion: sv.view.version,
        lastEventSeq: lastSeq,
        submitting: false,
        errorBanner: null,
      });
      useUIStore.getState().setScene('battle');
      return true;
    } catch (err) {
      set({
        submitting: false,
        errorBanner: err instanceof Error ? err.message : '启动对局失败',
      });
      return false;
    }
  },

  createRoom: async (req) => {
    const { api } = get();
    set({ submitting: true, errorBanner: null });
    try {
      const res = await api.createRoom(req);
      set({
        sessionId: res.sessionId,
        mode: 'remote',
        myPlayerId: res.playerId,
        activeActorId: res.playerId,
        lobby: res.lobby,
        view: null,
        events: [],
        lastVersion: -1,
        lastEventSeq: 0,
        submitting: false,
      });
      return true;
    } catch (err) {
      set({
        submitting: false,
        errorBanner: err instanceof Error ? err.message : '创建房间失败',
      });
      return false;
    }
  },

  joinRoom: async (req) => {
    const { api } = get();
    set({ submitting: true, errorBanner: null });
    try {
      const res = await api.joinRoom(req);
      set({
        sessionId: res.sessionId,
        mode: 'remote',
        myPlayerId: res.playerId,
        activeActorId: res.playerId,
        lobby: res.lobby,
        view: null,
        events: [],
        lastVersion: -1,
        lastEventSeq: 0,
        submitting: false,
      });
      return true;
    } catch (err) {
      set({
        submitting: false,
        errorBanner: err instanceof Error ? err.message : '加入房间失败',
      });
      return false;
    }
  },

  setReady: async (ready) => {
    const { api } = get();
    try {
      await api.setReady(ready);
    } catch (err) {
      set({ errorBanner: err instanceof Error ? err.message : '更新准备状态失败' });
    }
  },

  startOnlineMatch: async () => {
    const { api } = get();
    try {
      await api.startMatch();
    } catch (err) {
      set({ errorBanner: err instanceof Error ? err.message : '开始联机对局失败' });
    }
  },

  resync: async () => {
    const { api } = get();
    try {
      const sv = await api.getSession();
      if (!sv.active || !sv.view) return;
      const events = sv.events ?? [];
      const lastSeq = events.length > 0 ? events[events.length - 1].seq : sv.view.lastEventSeq;
      set({
        sessionId: sv.sessionId ?? null,
        activeActorId: sv.activeActorId ?? sv.view.currentPlayerId,
        view: sv.view,
        events,
        deadlineUnixMs: sv.deadlineUnixMs ?? 0,
        botPlayerIds: sv.botPlayerIds ?? [],
        lastVersion: sv.view.version,
        lastEventSeq: lastSeq,
        errorBanner: null,
      });
    } catch (err) {
      set({ errorBanner: err instanceof Error ? err.message : '同步状态失败' });
    }
  },

  previewTouch: async (src, dst) => {
    const { api } = get();
    try {
      return await api.previewTouch({ source: src, target: dst });
    } catch {
      return null;
    }
  },

  submitCommand: async (partial) => {
    const { api, view, submitting } = get();
    if (!view || submitting) return null;

    set({ submitting: true, errorBanner: null });
    const cmd: Command = {
      ...partial,
      commandId: nextCommandId(),
      matchId: view.matchId,
      expectedVersion: view.version,
    };

    try {
      const res = await api.submitCommand(cmd);
      set({ submitting: false });
      if (!res.accepted) {
        set({ errorBanner: res.errorMessage || res.errorCode || '操作被规则引擎拒绝' });
        if (res.errorCode === 'STALE_VERSION') {
          void get().resync();
        }
      }
      return res;
    } catch (err) {
      set({
        submitting: false,
        errorBanner: err instanceof Error ? err.message : '提交指令失败',
      });
      return null;
    }
  },

  leaveSession: async () => {
    const { api } = get();
    try {
      await api.leaveSession();
    } finally {
      useUIStore.getState().clearSelections();
      set({
        sessionId: null,
        mode: null,
        myPlayerId: null,
        activeActorId: null,
        lobby: null,
        connection: null,
        view: null,
        events: [],
        latestBatchEvents: [],
        fxSeq: 0,
        deadlineUnixMs: 0,
        avatarMap: {},
        botPlayerIds: [],
        lastVersion: -1,
        lastEventSeq: 0,
        submitting: false,
        errorBanner: null,
      });
      useUIStore.getState().setScene('home');
    }
  },

  clearError: () => set({ errorBanner: null }),
}));
