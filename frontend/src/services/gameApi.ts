import { Events } from '@wailsio/runtime';
import * as GameService from '../../bindings/additiongame/internal/desktop/gameservice';
import type {
  CommandResult,
  CreateRoomRequest,
  JoinRoomRequest,
  OnlineRoomResult,
  PreviewRequest,
  SessionView,
  Settings,
  StartLocalRequest,
} from '../../bindings/additiongame/internal/desktop/models';
import type {
  Command,
  GameView,
  TouchPreview,
} from '../../bindings/additiongame/internal/game/models';
import type { LobbyView } from '../../bindings/additiongame/internal/protocol/models';
import type { ConnectionState, SessionUpdate } from '../../bindings/additiongame/internal/session/models';

export interface GameAPI {
  startLocal(req: StartLocalRequest): Promise<SessionView>;
  createRoom(req: CreateRoomRequest): Promise<OnlineRoomResult>;
  joinRoom(req: JoinRoomRequest): Promise<OnlineRoomResult>;
  setReady(ready: boolean): Promise<void>;
  startMatch(): Promise<void>;
  getSession(): Promise<SessionView>;
  getSnapshot(): Promise<GameView>;
  submitCommand(cmd: Command): Promise<CommandResult>;
  previewTouch(req: PreviewRequest): Promise<TouchPreview>;
  leaveSession(): Promise<void>;
  getSettings(): Promise<Settings>;
  saveSettings(req: Settings): Promise<void>;
  onGameUpdate(handler: (update: SessionUpdate) => void): () => void;
  onLobbyUpdate(handler: (lobby: LobbyView) => void): () => void;
  onConnectionUpdate(handler: (conn: ConnectionState) => void): () => void;
}

function unwrapEvent<T>(ev: { data?: T } | T): T | null {
  if (ev && typeof ev === 'object' && 'data' in ev && ev.data) {
    return ev.data;
  }
  return (ev as T) ?? null;
}

export const wailsGameApi: GameAPI = {
  startLocal: (req) => GameService.StartLocal(req),
  createRoom: (req) => GameService.CreateRoom(req),
  joinRoom: (req) => GameService.JoinRoom(req),
  setReady: (ready) => GameService.SetReady(ready),
  startMatch: () => GameService.StartMatch(),
  getSession: () => GameService.GetSession(),
  getSnapshot: () => GameService.GetSnapshot(),
  submitCommand: (cmd) => GameService.SubmitCommand(cmd),
  previewTouch: (req) => GameService.PreviewTouch(req),
  leaveSession: () => GameService.LeaveSession(),
  getSettings: () => GameService.GetSettings(),
  saveSettings: (req) => GameService.SaveSettings(req),
  onGameUpdate: (handler) => {
    const cancel = Events.On('game:update', (ev: { data?: SessionUpdate } | SessionUpdate) => {
      const payload = unwrapEvent(ev);
      if (payload && typeof payload === 'object' && 'version' in payload) {
        handler(payload);
      }
    });
    return () => {
      if (typeof cancel === 'function') cancel();
    };
  },
  onLobbyUpdate: (handler) => {
    const cancel = Events.On('lobby:update', (ev: { data?: LobbyView } | LobbyView) => {
      const payload = unwrapEvent(ev);
      if (payload && typeof payload === 'object' && 'roomCode' in payload) {
        handler(payload);
      }
    });
    return () => {
      if (typeof cancel === 'function') cancel();
    };
  },
  onConnectionUpdate: (handler) => {
    const cancel = Events.On('connection:update', (ev: { data?: ConnectionState } | ConnectionState) => {
      const payload = unwrapEvent(ev);
      if (payload && typeof payload === 'object' && 'status' in payload) {
        handler(payload);
      }
    });
    return () => {
      if (typeof cancel === 'function') cancel();
    };
  },
};
