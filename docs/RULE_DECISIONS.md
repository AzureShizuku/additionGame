# 加法游戏 · 规则决策与临时假设记录（RULE_DECISIONS）

> 状态说明：本文件记录《加法游戏》首版工程实现中，原始规则未完全明确而采用的临时默认决策（标记为 `ASSUMPTION`）。
> 这些条款均集中托管于 `internal/game/ruleset.go` 的 `DefaultRuleConfig()` 中，禁止散落硬编码，且不代表对用户原始规则的正式修订。后续用户确认后可将状态更新为 `CONFIRMED` 或替换为正式规则。

## 1. 玩法规则临时决策（A01—A17）

| ID | 状态 | 待确认事项 | 首版临时决策 | 对应配置字段 / 位置 |
|---|---|---|---|---|
| A01 | `ASSUMPTION` | 念力（2,2）伤害值 | 1 点伤害，无视普通护盾及额外护盾 | `RuleConfig.TelekinesisDamage = 1` |
| A02 | `ASSUMPTION` | 同一 6 重复获得酒 | 每计数器可绑定多瓶，各自独立 `ResourceID`；每次有效单点 6 触发新增一瓶；离开 6 时全部清除 | `RuleConfig.StackWinePerCounter = true` |
| A03 | `ASSUMPTION` | 同一 5 重复获得普通护盾 | 每计数器最多 1 个普通护盾；已存在时不叠加、不换 ID；已消耗后可重新生成 | `RuleConfig.MaxNormalShieldPerCounter = 1` |
| A04 | `ASSUMPTION` | 铜墙铁壁（5,5）修复范围 | 两个 5 各补齐到 1 个普通护盾（无论之前是否实际获得过）；另加 1 个额外护盾 | `RuleConfig.FortressRepairBothCounters = true`, `FortressExtraShieldGain = 1` |
| A05 | `ASSUMPTION` | 金牛撞击（6,6）回复量与能否储存 | 自身立即回复 2 点体力（基础 1 + 额外 1），不新增酒；先回复后攻击；最多回到 `MaxHP` | `RuleConfig.BullHealAmount = 2`, `BullHealBeforeAttack = true` |
| A06 | `ASSUMPTION` | 钩子（9）交换来源与双方得 5 | 用触发 9 的来源计数器与选定的他方计数器交换；交换后双方得到 5 均获得普通护盾，不触发其他数字或组合 | `RuleConfig.HookGrantShieldOnFive = true` |
| A07 | `CONFIRMED` | 酒主动使用时机与期限 | **用户已确认（2026-12-14）**：获得酒后**当回合即可立即主动饮用**（无需等下一回合），只要未满血（`HP < MaxHP`）即可在己方行动阶段主动饮用回复 1 点体力，不消耗碰触次数，保留至消耗、被毁或离开 6 | `RuleConfig.WineActiveFromNextOwnAction = false` |
| A08 | `ASSUMPTION` | 自我攻击与多目标数量 | 普通攻击仅可指定他方；金牛撞击允许指定自己及他方资源/本体；回旋镖、机枪在合法目标足够时必须选满 2 个，双枪允许单目标集中 2 点或两目标各 1 点 | `RuleConfig.BullAllowSelfTarget = true`, `RequireMaxMultiTargetsWhenAvailable = true` |
| A09 | `ASSUMPTION` | 多目标结算顺序与失效处理 | 所有直接指定普通护盾的目标先按玩家选择顺序结算，其余目标保持玩家选择顺序；后续目标因死亡或资源消失失效时跳过，不重定向 | `RuleConfig.ResolveDirectShieldTargetsFirst = true` |
| A10 | `ASSUMPTION` | 两个普通护盾抵挡本体伤害顺序 | 计数器 0 优先于计数器 1 | `RuleConfig.ShieldConsumeOrder = [0, 1]` |
| A11 | `ASSUMPTION` | 单玩家连续救援 | 有酒时可连续选择使用，直至救回（`HP > 0`）、主动拒绝或无可用酒，再询问下一座位；完整濒死窗口仅绕座次一圈 | `RuleConfig.AllowConsecutiveRescueBySamePlayer = true` |
| A12 | `ASSUMPTION` | 死亡及胜负判定时点 | 死亡立即清除其所有绑定与额外资源；自由混战仅剩 1 人或 0 人时立即终止未执行结算并分别判胜或平局；若当前玩家死亡且对局未结束，继续已生成的剩余效果，再推进至下一存活座位 | `RuleConfig.ImmediateWinCheckOnDeath = true` |
| A13 | `ASSUMPTION` | 结束行动阶段条件 | 必须先完成必选碰触次数且无 `PendingAction`；玩家显式提交 `END_ACTION`；准备/结束阶段无技能时自动推进 | `RuleConfig.ExplicitEndAction = true` |
| A14 | `ASSUMPTION` | 人数、轮数上限与拖延 | 2—4 人；无玩法轮数上限；联机超时由服务器自动执行合法操作或拒绝救援，不能借超时跳过必选碰触 | `RuleConfig.MinPlayers = 2`, `MaxPlayers = 4` |
| A15 | `ASSUMPTION` | 非碰触数值改变保持相同数字 | 数值未改变时不清除资源；钩子交换仍按 A06 检查交换后新值；技能需显式声明触发策略 | `RuleConfig.KeepResourcesWhenUnchanged = true` |
| A16 | `ASSUMPTION` | 狙击（5,8）与普通护盾顺序 | 当本次来源新值为 5 形成 (5,8) 时，先授予该来源计数器普通护盾，再结算狙击攻击；保证两效果均执行（对局已结束除外） | `RuleConfig.SniperShieldBeforeAttack = true` |
| A17 | `ASSUMPTION` | 初始/技能产生的非标准数字 | 初始 (1,1) 及非碰触方式改变的数字默认不触发数字/组合效果（钩子得 5 见 A06），除非角色技能显式声明 | `RuleConfig.NonTouchTriggersEffects = false` |

## 2. 工程与联机默认参数（非玩法规则）

- 首发平台：Windows 10/11 x64（Wails v3 + WebView2）
- 默认人数范围：2—4 人
- 联机默认超时：常规输入点 30 秒，濒死救援 15 秒，断线重连宽限 60 秒
- 核心引擎内部单命令安全步数上限：`2048` 步（程序故障保护，非玩法限制）

## 3. 变更记录

- **2026-12-14**：根据用户确认，将 A07 升级为 `CONFIRMED`（`WineActiveFromNextOwnAction = false`），允许获得酒的当回合立即主动饮用回复 1 点体力（未满血时）。
- **2026-12-13**：初始化文档，完整录入 `docs/AdditionGame_Design.md` 第 3.7 节全部 A01—A17 临时决策。
