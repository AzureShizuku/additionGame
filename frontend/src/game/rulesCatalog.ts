import { EventType, type Event, type PlayerView } from '../../bindings/additiongame/internal/game/models';

export interface RuleEntry {
  id: string;
  digits: string;
  name: string;
  summary: string;
  assumption?: string;
}

export const SINGLE_RULES: RuleEntry[] = [
  { id: 'single_4', digits: '4', name: '刀', summary: '选一个他方目标，造成 1 点伤害' },
  { id: 'single_5', digits: '5', name: '护盾', summary: '该计数器获得普通护盾（离开 5 清除）', assumption: 'A03：同计数器上限 1 个' },
  { id: 'single_6', digits: '6', name: '酒', summary: '储存绑定酒（离开 6 清除；未满血时己方行动阶段可立即饮用回 1，随时可濒死救援）', assumption: 'A02/A07' },
  { id: 'single_7', digits: '7', name: '钻头', summary: '选一个他方目标，造成 1 点伤害' },
  { id: 'single_8', digits: '8', name: '手枪', summary: '选一个他方目标，造成 1 点伤害' },
  { id: 'single_9', digits: '9', name: '钩子', summary: '与一名他方角色交换一个计数器（交换得 5 获盾，不递归触发钩子/组合）', assumption: 'A06' },
  { id: 'single_0', digits: '0', name: '拳头', summary: '选一个他方目标，造成 1 点伤害' },
];

export const COMBO_RULES: RuleEntry[] = [
  { id: 'combo_1_1', digits: '1 + 1', name: '回旋镖', summary: '最多 2 个不同他方目标，各 1 点伤害', assumption: 'A08/A09' },
  { id: 'combo_2_2', digits: '2 + 2', name: '念力', summary: '单目标 1 点无视护盾伤害', assumption: 'A01：暂定 1 点' },
  { id: 'combo_3_3', digits: '3 + 3', name: '疯狂乱抓', summary: '单目标 1 点伤害' },
  { id: 'combo_4_4', digits: '4 + 4', name: '二刀流', summary: '单目标 2 点伤害' },
  { id: 'combo_5_5', digits: '5 + 5', name: '铜墙铁壁', summary: '修复两个 5 的普通护盾，并获得额外护盾 +1', assumption: 'A04' },
  { id: 'combo_6_6', digits: '6 + 6', name: '金牛撞击', summary: '自身立即回复 2 点体力，再对任意存活目标造成 1 点伤害（可自击）', assumption: 'A05/A08' },
  { id: 'combo_7_7', digits: '7 + 7', name: '奥迪双钻', summary: '单目标 2 点伤害' },
  { id: 'combo_8_8', digits: '8 + 8', name: '双枪沙鹰', summary: '总伤害 2 点，可单目标集中 2 点或两不同目标各 1 点' },
  { id: 'combo_1_8', digits: '1 + 8', name: '刺刀AK', summary: '单目标 2 点伤害' },
  { id: 'combo_4_8', digits: '4 + 8', name: '机枪', summary: '最多 2 个不同他方目标，各 1 点伤害', assumption: 'A08/A09' },
  { id: 'combo_5_8', digits: '5 + 8', name: '狙击', summary: '单目标 2 点伤害；若本次来源结果为 5，先获得普通护盾再攻击', assumption: 'A16' },
  { id: 'combo_6_8', digits: '6 + 8', name: '消音枪', summary: '单目标 1 点无视护盾伤害' },
  { id: 'combo_0_8', digits: '0 + 8', name: '榴弹', summary: '单目标 2 点伤害' },
  { id: 'combo_0_0', digits: '0 + 0', name: '乱拳', summary: '单目标 2 点伤害' },
];

export const EFFECT_NAME_BY_ID: Record<string, string> = Object.fromEntries(
  [...SINGLE_RULES, ...COMBO_RULES].map((r) => [r.id, r.name]),
);

export function formatEventLog(ev: Event, players: PlayerView[]): string | null {
  const nameOf = (id?: string) => {
    if (!id) return '';
    return players.find((p) => p.id === id)?.name ?? id;
  };
  const p = (ev.payload ?? {}) as Record<string, any>;

  switch (ev.type) {
    case EventType.EventMatchStarted:
      return `对局开始，座次：${((p.seatOrder as string[]) ?? []).map(nameOf).join(' → ')}`;
    case EventType.EventRoundStarted:
      return `—— 第 ${p.roundNumber} 轮 ——`;
    case EventType.EventTurnStarted:
      return `轮到 ${nameOf(p.playerId)} 行动`;
    case EventType.EventTouchPerformed: {
      const src = p.source as { playerId: string; index: number };
      const dst = p.target as { playerId: string; index: number };
      return `${nameOf(src.playerId)} 用 [${p.before}] 碰触 ${nameOf(dst.playerId)} 的 [${p.targetValue}] → [${p.after}]`;
    }
    case EventType.EventCountersSwapped: {
      const src = p.source as { playerId: string };
      const dst = p.target as { playerId: string };
      return `${nameOf(src.playerId)} 与 ${nameOf(dst.playerId)} 交换计数器（${p.sourceBefore} ⇄ ${p.targetBefore}）`;
    }
    case EventType.EventEffectTriggered:
      return `${nameOf(ev.actorId)} 触发效果：【${p.effectName}】`;
    case EventType.EventShieldGranted:
      return `${nameOf(ev.actorId)} 获得普通护盾`;
    case EventType.EventShieldConsumed:
      return `${nameOf(ev.actorId)} 的普通护盾抵挡了 1 点伤害`;
    case EventType.EventShieldDestroyed:
      return `${nameOf(p.byPlayerId)} 摧毁了 ${nameOf(p.counter?.playerId)} 的普通护盾`;
    case EventType.EventShieldExpired:
      return `${nameOf(ev.actorId)} 的普通护盾失效`;
    case EventType.EventWineGranted:
      return `${nameOf(ev.actorId)} 储存了一瓶酒`;
    case EventType.EventWineUsed:
      return p.mode === 'RESCUE'
        ? `${nameOf(ev.actorId)} 用酒救援了 ${nameOf(p.targetId)}`
        : `${nameOf(ev.actorId)} 饮酒回复 1 点体力`;
    case EventType.EventWineDestroyed:
      return `${nameOf(p.byPlayerId)} 摧毁了 ${nameOf(p.counter?.playerId)} 的一瓶酒`;
    case EventType.EventWineExpired:
      return `${nameOf(ev.actorId)} 的酒因离开 6 失效`;
    case EventType.EventExtraShieldChanged:
      return p.delta > 0
        ? `${nameOf(p.playerId)} 额外护盾 +${p.delta}（当前 ${p.after}）`
        : `${nameOf(p.playerId)} 消耗 ${-p.delta} 点额外护盾（剩余 ${p.after}）`;
    case EventType.EventHPChanged:
      return p.delta > 0
        ? `${nameOf(p.playerId)} 体力 +${p.delta}（${p.before} → ${p.after}）`
        : `${nameOf(p.playerId)} 受到 ${-p.delta} 点体力伤害（${p.before} → ${p.after}）`;
    case EventType.EventTargetSkipped:
      return `目标已失效，跳过该次伤害`;
    case EventType.EventPlayerDying:
      return `${nameOf(p.playerId)} 进入濒死状态（HP ${p.hp}）！`;
    case EventType.EventRescuePassed:
      return `${nameOf(p.actorId)} 放弃救援 ${nameOf(p.dyingPlayerId)}`;
    case EventType.EventPlayerRecovered:
      return `${nameOf(p.playerId)} 脱离濒死，恢复存活（HP ${p.hp}）`;
    case EventType.EventPlayerDied:
      return `${nameOf(p.playerId)} 阵亡！`;
    case EventType.EventMatchFinished:
      return p.isDraw ? `对局结束：平局` : `对局结束：${nameOf(p.winnerId)} 获胜！`;
    default:
      return null;
  }
}
