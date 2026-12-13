# 加法游戏（Addition Game）——详细技术设计与 AI IDE 实施规范

> 版本：v1.0（设计基线）  
> 日期：2026-12-13  
> 技术栈：Wails v3 + Go + React + TypeScript  
> 文档用途：作为新建项目的需求、架构、接口、规则与验收依据，可直接交给 Codex、Cursor 等 AI IDE。  
> 状态：设计方案，尚未实现或运行验证；所有待确认玩法集中在第 3 节。  
> 规则来源：用户提供的《加法游戏》原始规则及 4.1—4.10 补充规则。

## 0. AI IDE 实施指令（必须先阅读）

1. 本文件是项目的实施基线。首先检查当前仓库；若为空，使用第 14 节的脚手架初始化。若已有代码，先报告目录、版本和差异，不要覆盖已有工作。
2. 用户明确的游戏规则是最高优先级。第 3 节标记为 `ASSUMPTION` 的内容是可替换的首版临时规则，不得宣称其为用户原始设定；集中管理，禁止散落硬编码。新增玩法必须有明确记录。
3. 严格按照第 15 节的阶段推进。每个阶段先编写必要测试，再实现，最后运行测试与构建；不能仅生成接口、伪代码或静态展示就宣称功能完成。
4. Go Game Core 是唯一规则裁决方。React 只负责操作与展示；网络房间由权威 Go 服务执行规则，客户端不能自行提交伤害、体力、计数器结果等状态。
5. 不要为首版引入微服务、Redis、MQ、ECS、脚本虚拟机、通用工作流框架或大型游戏引擎。使用普通 Go 类型、有限状态机、显式结算帧与单房间串行执行即可。
6. 完成每阶段后更新 `docs/IMPLEMENTATION_STATUS.md`，包括实现范围、实际执行的命令、测试结果、未完成项、规则偏差及下一步。维护 `docs/RULE_DECISIONS.md`。不得捏造测试结果。
7. 对于无法执行的命令或缺失依赖，保留实际错误，提供复现方法。不得通过禁用测试、伪造网络响应、忽略错误或扩大权限来绕过验收。
8. 代码与本文示例冲突时，以规范性文字和验收用例为准；示例 Go/JSON 是接口设计草案，需在项目中补全导入、类型和错误处理。

## 1. 产品定位与开发范围

### 1.1 游戏定位

《加法游戏》是一款以十进制个位数运算为核心的多人回合制策略游戏。每名玩家拥有两个公开计数器；通过与其他玩家计数器碰触产生新的数字，触发单点或组合效果，对体力、护盾、酒及其他计数器进行操作。角色技能作为可扩展规则层加入，不存在传统抽牌、牌堆、手牌、弃牌堆机制。

### 1.2 产品范围

| 能力 | MVP（M1—M3） | 首个可发布版本（M4—M5） | 后续 |
|---|---|---|---|
| 平台 | Windows 10/11 x64 | Windows，预留 macOS/Linux | 其他平台单独验证 |
| 玩家人数 | 2—4 人（暂定） | 2—4 人 | 扩展人数、团队玩法 |
| 对战 | 本地轮流操作、默认角色 | 局域网/好友服务器、人机 | 匹配、排行榜 |
| 规则 | 全部基础与组合、补充规则 | 技能扩展接口与测试角色（仅开发模式） | 正式角色包 |
| 表现 | 可操作棋盘、目标提示、日志 | 立绘、动画、音效、设置、回放 | 更丰富演出 |
| 数据 | 内存、设置 JSON | SQLite 对局及回放 | 账号和云存档 |

本地模式无需网络、账号、数据库服务或在线素材。正式角色尚未提供，因此首版只发布默认角色；不要自行设计并加入正式角色技能。联机默认自由混战，非商业化好友局；不涉及付费、账号中心、排位系统。

## 2. 技术栈与架构原则

### 2.1 技术选型

| 层次 | 选型 | 使用约束 |
|---|---|---|
| 桌面容器 | Wails v3.0.0 | 固定 v3 API，不混用 v2 runtime、wailsjs 或 CLI |
| 语言 | Go 1.26+（先核对脚手架 go.mod） | 核心仅依赖标准库；固定实际工具链版本 |
| 前端 | React + TypeScript（strict）+ Vite | 使用 Wails 官方 React TS 模板，锁定依赖 |
| UI | CSS Modules + 全局 CSS 设计令牌 | 不采用重型管理后台组件库 |
| 状态 | Zustand | 权威快照与本地 UI 状态分离 |
| 动画 | Motion（`motion/react`）+ CSS + SVG | MVP 无需 Canvas；复杂特效后续按需 PixiJS |
| 音频 | Howler.js（M5） | 可关闭音效、静音与独立音量 |
| 联机 | Go `net/http` + `github.com/coder/websocket` | 可靠、有序 WebSocket JSON 消息 |
| 存储 | JSON 设置；`database/sql` + `modernc.org/sqlite`（M5） | 单机文件数据库，不要求额外 C 工具链用于 SQLite |
| 测试 | Go testing、fuzz、race；Vitest + Testing Library；Playwright | 核心与桌面 UI 分开测试 |
| 构建 | Wails Taskfile、npm、Go modules | 提交 `go.sum`、`package-lock.json`，CI 用 `npm ci` |

选用 v3 是因为截至本文日期，官方已发布 v3.0.0 稳定版（2026-10-26）。这是新项目的明确工程选择，非要求用户升级已有 v2 工程。依赖除 Wails 外以初始化时可兼容的稳定版本为准，提交锁文件并记录实际版本；禁止无理由追逐最新版。

### 2.2 总体架构

```mermaid
flowchart TB
    UI[React 游戏界面] --> Store[Zustand 快照与交互状态]
    Store --> Bridge[Wails GameService / 生成的 TS bindings]
    Bridge --> Client[Go Session Client]
    Client -->|进程内命令| Local[Local Session]
    Client -->|WebSocket| Remote[Go Room Server]
    Local --> Core[Game Core 规则引擎]
    Remote --> Actor[Room Actor 单写者]
    Actor --> Core
    Core --> State[GameState + ResolutionStack + PendingAction]
    Core --> Registry[数字效果与角色技能注册表]
    Local --> Bot[Bot 决策器]
    Actor --> Bot
    Local --> Repo[存储适配器]
    Actor --> Repo
    Repo --> DB[(JSON / SQLite)]
    Client -.->|权威更新| Bridge
    Bridge -.->|game:update| Store
```

- Game Core 是纯 Go、确定性、同步计算模块；不依赖 Wails、数据库、网络、真实时间或全局随机数。
- 本地 Session 和 Room Actor 共用 Engine，使用同一套命令、快照与事件语义。
- 网络客户端通过 Go Session Client 与服务器通信，React 不同时建立另一条 WebSocket，避免两个状态源。
- 引擎不直接调用 UI、网络或数据库；通过返回事件和等待请求实现解耦。
- 单房间单写者，不使用全局锁串行所有房间。状态快照是只读深拷贝。

## 3. 游戏规则规格（规范性）

### 3.1 基础规则

- 默认角色最大体力和初始体力均为 4；两个计数器初始为 1、1，取值范围 `[0,9]`。
- 开局确定行动座次，除特殊技能外随机排列。回合包含准备、行动、结束阶段；从起始座位开始经过一次完整座位循环为一轮，死亡座位跳过。
- 行动阶段默认必须且仅能执行一次普通碰触。碰触来源是当前玩家的一个计数器，目标是其他未死亡玩家的一个计数器；只更新来源值为 `(source + target) % 10`，目标不变。
- 数字 0 可正常作为来源和目标，双 0 无额外限制。即使碰触前后值不变，仍消耗一次碰触次数，且重新判定效果。初始 1、1 不自动触发回旋镖。
- 普通护盾、酒属于独立资源；资源是否存在不能仅通过数字判断。数值为 5 可能没有护盾，数值为 6 可能没有酒。
- 玩家体力 `<= 0` 立即进入濒死处理；救援至 `>0` 恢复存活，否则死亡。死亡玩家不参与后续回合和目标选择。

### 3.2 单点效果表

仅对本次碰触的来源计数器结果判定单点效果；若有组合则默认抑制单点效果，狙击除外。

| ID | 数字 | 名称 | 结算 |
|---|---:|---|---|
| single_4 | 4 | 刀 | 选一个目标，造成 1 伤害 |
| single_5 | 5 | 护盾 | 为该计数器获得普通护盾；离开 5 时移除未使用护盾 |
| single_6 | 6 | 酒 | 获得并储存与该计数器绑定的酒；满血仍可获得 |
| single_7 | 7 | 钻头 | 选一个目标，造成 1 伤害 |
| single_8 | 8 | 手枪 | 选一个目标，造成 1 伤害 |
| single_9 | 9 | 钩子 | 交换一个其他角色的计数器；非碰触获得 9 不触发 |
| single_0 | 0 | 拳头 | 选一个目标，造成 1 伤害 |

单点 1、2、3 无效果；可被后续组合或技能赋予新语义。

### 3.3 组合效果表

组合键采用排序后的两个数，`(8,5)` 与 `(5,8)` 等价。只有完成碰触才进行此判定（角色技能可明确指定其他触发策略）。

| ID | 数字 | 名称 | 结算 |
|---|---|---|---|
| combo_1_1 | 1,1 | 回旋镖 | 最多两个不同目标，各 1 伤害 |
| combo_2_2 | 2,2 | 念力 | 无视护盾；伤害暂定 1（A01） |
| combo_3_3 | 3,3 | 疯狂乱抓 | 单目标 1 伤害 |
| combo_4_4 | 4,4 | 二刀流 | 单目标 2 伤害 |
| combo_5_5 | 5,5 | 铜墙铁壁 | 修复普通护盾，额外护盾 +1；具体修复见 A04 |
| combo_6_6 | 6,6 | 金牛撞击 | 自身回复与单目标 1 伤害；回复细节见 A05 |
| combo_7_7 | 7,7 | 奥迪双钻 | 单目标 2 伤害 |
| combo_8_8 | 8,8 | 双枪沙鹰 | 总伤害 2，可集中或分配给两个不同目标 |
| combo_1_8 | 1,8 | 刺刀AK | 单目标 2 伤害 |
| combo_4_8 | 4,8 | 机枪 | 最多两个不同目标，各 1 伤害 |
| combo_5_8 | 5,8 | 狙击 | 单目标 2 伤害；本次来源结果为 5 时额外获得普通护盾 |
| combo_6_8 | 6,8 | 消音枪 | 单目标 1 无视护盾伤害 |
| combo_0_8 | 0,8 | 榴弹 | 单目标 2 伤害 |
| combo_0_0 | 0,0 | 乱拳 | 单目标 2 伤害 |

### 3.4 资源与特殊规则

**普通护盾：** 正常碰触得到 5 且单点效果未被覆盖时获得；钩子交换得到 5 亦触发；技能按自身声明。离开 5 时清除该计数器未消耗护盾。重复获得暂按 A03。额外护盾不绑定计数器，可叠加且无玩法数量上限，不可直接指定攻击。铜墙铁壁每次触发增加一个额外护盾。

**狙击：** `[3,8]` 的 3 碰触 2 后为 `[5,8]`，触发狙击及普通护盾；`[5,3]` 的 3 碰触 5 后为 `[5,8]`，仅狙击。`[5,8]` 的 5 碰触 0 触发两者；8 碰触 0 仅狙击。已有合法护盾不会因触发狙击而被清除。

**钩子：** 只有通过碰触得到 9 才触发，包含 9 碰触 0。交换同时更新双方计数器，先清理因离开原数字失效的绑定资源，再为交换后得到 5 的计数器生成普通护盾（A06）。交换获得 9 不递归触发钩子，也不自动触发组合、6 或其他数字效果。普通非碰触改变数字默认不触发效果，技能可显式覆盖。

**酒：** 可在满血时储存；绑定产生它的 6，离开 6 时清除未使用的酒；可在己方下一行动阶段用于自身回复 1，或在任意濒死窗口救援该濒死者（包括自己）。新产生的酒不能在当前行动阶段主动饮用，但可以立即用于濒死救援。普通主动饮酒不消耗碰触次数。错过下一行动阶段的保留策略暂按 A07。

### 3.5 目标选择与伤害

- 合法攻击目标类型：`PLAYER`（本体）、`SHIELD`（独立普通护盾资源）、`WINE`（独立酒资源）。额外护盾不能作为直接目标。默认攻击他人；金牛撞击可攻击任意存活角色（A08）。
- 单目标效果不能拆分伤害；多目标效果不得重复指定同一 TargetRef。资源与其所有者是不同目标。没有足够目标时减少目标数；不存在合法目标时跳过效果并记录原因。
- 回旋镖、机枪为每目标固定 1；双枪沙鹰可选一目标分配 2，或两不同目标各 1。双枪沙鹰不是两次重复指定同一目标。
- 直接攻击普通护盾或酒：摧毁该资源，任何多余伤害都不溢出；酒不受护盾保护。无视护盾伤害直接指向本体时绕过全部护盾，直接指定资源时仍仅摧毁该资源。
- 同一效果同时指定普通护盾和其所有者本体，优先结算普通护盾目标，再结算本体；为避免不确定性，首版按 A09 定义完整顺序。
- 本体伤害：普通护盾先吸收，每个吸收 1；额外护盾其次，每个吸收 1；剩余伤害扣体力。普通护盾消耗顺序为左后右（A10）。无视护盾时直接扣除体力。
- 伤害完成后立即检查濒死，再执行结算队列的剩余步骤。若后续目标因死亡或资源消失不再合法，跳过且不重新选目标（A09）。

### 3.6 濒死救援

触发濒死时创建 `RescueFrame`，暂停原结算。在当前回合玩家所在座位开始，按座次依次询问所有尚未死亡玩家，包含濒死者。没有酒或其他可用救援能力的玩家自动跳过；允许拒绝。每次救援消耗指定资源并回复濒死者 1。体力恢复至大于 0 时立即结束窗口，不再询问后续玩家；完整一圈后仍 `<=0` 则死亡。单个玩家能否连续使用酒按 A11，濒死死亡后续顺序按 A12。濒死时不可进行正常碰触、主动技能或普通结束回合操作。

### 3.7 待确认规则 / 临时决策表

以下内容是原始规则未明确的工程默认值。AI IDE 应在 `docs/RULE_DECISIONS.md` 中记录其 `ASSUMPTION` 状态，并在 `DefaultRuleSet()` 与相关测试集中实现，后续可替换。它们不是对用户原规则的正式修订。

| ID | 待确认事项 | 首版临时决策 |
|---|---|---|
| A01 | 念力伤害是多少 | 1 点，无视普通及额外护盾 |
| A02 | 同一 6 重复获得酒 | 每计数器可绑定多瓶，独立 ID；每次有效单点触发增加一瓶；离开 6 全部清除 |
| A03 | 同一 5 重复获得普通护盾 | 每计数器最多 1 个，已存在不叠加、不换 ID；已消耗可重新生成 |
| A04 | 铜墙铁壁修复范围 | 两个 5 各补齐到 1 个普通护盾，无论之前是否实际获得过；另加 1 额外护盾 |
| A05 | 金牛撞击回复量、能否储存 | 自身立即回复 2（基础 1 + 额外 1），不新增酒，先回复后攻击；最多回到 MaxHP |
| A06 | 钩子交换来源与双方得 5 | 用触发 9 的计数器与选定的对方计数器交换；双方得到 5 均获盾（不触发其余数字/组合） |
| A07 | 酒主动使用期限 | 从获得后的自身下一次行动阶段开始，可以在该阶段及后续己方行动阶段主动饮用，直至消耗、被毁或离开 6；主动只治疗自身 |
| A08 | 自我攻击与多目标数量 | 普通攻击只能指定他方；金牛允许指定自己及他方资源/本体；回旋镖、机枪在目标足够时必须选 2，双枪允许集中 |
| A09 | 多目标顺序与失效 | 所有直接普通护盾目标先按玩家选择顺序结算，其他目标保持选择顺序；目标失效跳过，不重定向 |
| A10 | 两个普通护盾抵挡顺序 | 计数器 0 优先于 1 |
| A11 | 单玩家连续救援 | 有酒时可连续选择使用，直至救回、主动拒绝或无酒，再询问下一座位；全窗口只绕一圈 |
| A12 | 死亡及胜负时点 | 死亡立即清资源；自由混战仅剩 1 人或 0 人时立即终止未执行的结算，分别胜利或平局；若当前玩家死亡且对局未结束，继续已生成的剩余效果，再推进下一存活座位 |
| A13 | 结束行动阶段 | 必须先完成碰触，且没有待结算请求；玩家显式点击结束行动，准备/结束阶段无技能时自动推进 |
| A14 | 回合人数、上限、拖延 | 2—4 人；不设玩法轮数上限；联机超时由服务器自动合法操作或拒绝救援，不能借超时跳过必选碰触 |
| A15 | 非碰触数值改变保持相同数字 | 不清除资源；钩子交换仍按 A06 检查新值；技能需显式声明触发策略 |
| A16 | 狙击与护盾顺序 | 先生成来源普通护盾，再结算狙击攻击；保证两效果都执行（若对局已终止则无需后续执行） |
| A17 | 初始/技能产生的非标准数字 | 默认不触发数字效果；有明确角色技能声明才触发 |

其他非玩法暂定项：Windows 首发、2—4 人房间、联机服务器模式、30 秒操作超时、15 秒救援超时、60 秒断线重连宽限。上述参数均属于项目初始设计选择，可调整。

## 4. 仓库与模块边界

以 Wails v3 官方脚手架根目录为客户端入口，保留生成的 Taskfile 与构建目录，不强行迁移入口破坏打包。

```text
AdditionGame/
├── main.go                       # Wails v3 桌面启动，服务注册
├── Taskfile.yml                  # 官方脚手架生成
├── build/                        # 平台构建资源（按模板保留）
├── cmd/
│   ├── server/main.go            # 独立 Go 联机服务器
│   └── sim/main.go               # 无界面模拟/平衡性测试
├── internal/
│   ├── game/                    # 核心包（首版保持单包，避免循环依赖）
│   │   ├── state.go              # GameState/Player/Counter
│   │   ├── command.go            # Command/TargetRef
│   │   ├── event.go              # Event 与事件序号
│   │   ├── engine.go             # Apply/Advance/Preview
│   │   ├── turn.go               # 阶段推进
│   │   ├── resolution.go         # 显式结算栈与帧
│   │   ├── pending.go            # 等待选择与合法选项
│   │   ├── touch.go              # 数值改变、碰触与效果判定
│   │   ├── effects.go            # 单点/组合注册表
│   │   ├── damage.go             # 目标伤害与护盾处理
│   │   ├── resource.go           # 普通护盾、酒及额外护盾
│   │   ├── rescue.go             # 濒死/死亡/胜负
│   │   ├── skill.go              # 技能钩子与能力注册
│   │   ├── ruleset.go            # 临时规则决策和版本
│   │   ├── view.go               # 公开快照与合法操作
│   │   └── *_test.go
│   ├── session/                 # LocalSession/RemoteSession/订阅
│   ├── desktop/                 # Wails GameService 适配器
│   ├── room/                    # 房间、Actor、成员、定时器
│   ├── protocol/                # 网络消息、DTO、错误码
│   ├── transport/               # HTTP/WS 连接、序列化
│   ├── bot/                     # 合法动作枚举、AI 决策
│   ├── storage/                 # JSON、SQLite、迁移
│   └── replay/                  # 回放与状态哈希
├── frontend/
│   ├── bindings/                # Wails v3 生成，不手改
│   ├── src/
│   │   ├── app/                 # 启动、路由、全局布局
│   │   ├── scenes/              # Home/Lobby/Battle/Result/Replay
│   │   ├── components/          # 玩家、计数器、资源、弹层
│   │   ├── game/                # 渲染映射、动画播放、选择状态
│   │   ├── stores/              # gameStore/uiStore/settingsStore
│   │   ├── services/            # Wails API 包装、测试替身
│   │   ├── styles/              # tokens.css/global.css
│   │   └── assets/              # 本地素材
│   └── package.json
├── docs/
│   ├── DESIGN.md                # 本文
│   ├── RULE_DECISIONS.md
│   ├── IMPLEMENTATION_STATUS.md
│   └── ASSET_LICENSES.md
├── testdata/                    # 固定种子、规则 fixture、回放样例
├── go.mod
└── README.md
```

依赖方向：desktop -> session -> game；room -> game；transport -> room/protocol；bot -> game；storage/replay 只通过 DTO/接口交互。`game` 禁止 import 上层包。协议包可引用 game 公开 DTO，但 game 不引用 protocol。首版保持核心单包，只有复杂度真正需要时再拆分，不为每个效果单独建包。

## 5. 核心领域模型与契约

### 5.1 游戏状态

以下为 Go 结构示意；JSON DTO 采用 camelCase，所有枚举序列化为稳定字符串。资源、请求、指令和事件均使用稳定 ID。计数器索引只允许 0、1。ID 建议用字符串，版本号与序号约束在 JS 安全整数范围内。

```go
type Phase string // PREPARE | ACTION | END
type LifeStatus string // ALIVE | DYING | DEAD
type MatchStatus string // RUNNING | FINISHED
type PlayerID string
type ResourceID string

type CounterRef struct {
    PlayerID PlayerID `json:"playerId"`
    Index int `json:"index"`
}
type Shield struct { ID ResourceID }
type Wine struct {
    ID ResourceID
    AvailableFromAction uint64 // 所有者自己的行动阶段序号，不是全局轮次
}
type Counter struct {
    Value int
    Shield *Shield
    Wines []Wine
}
type Player struct {
    ID PlayerID
    CharacterID string
    HP int
    MaxHP int
    Life LifeStatus
    Counters [2]Counter
    ExtraShields int
    ActionOrdinal uint64
    SkillState map[string]SkillValue // 仅可序列化的封闭类型；首版为空
}
type GameState struct {
    MatchID string
    RuleVersion string
    RuleConfig RuleConfig // 开局冻结，包含临时规则选择
    Status MatchStatus
    Players []Player      // 固定座位顺序；死亡不删除座位
    TurnIndex int         // 当前座位索引
    TurnNumber uint64
    RoundNumber uint64
    Phase Phase
    TouchBudget int       // 默认 1
    TouchUsed int
    Version uint64        // 每个成功的外部指令事务 +1
    LastEventSeq uint64   // 每个事件 +1
    NextID uint64         // 确定性分配资源/请求/帧 ID
    Stack []ResolutionFrame
    Pending *PendingAction
    Result *MatchResult
    RNG RNGState          // 可序列化状态；首版只用于开局座次
}
```

状态内部对象不可暴露给上层直接修改；DTO 使用明确类型与深拷贝。允许体力为负数以正确表示超额伤害；恢复后不超过 MaxHP。额外护盾无规则上限，工程层使用足够大的有符号整数并进行安全加法，禁止溢出为负；不应通过人为上限改变游戏规则。

### 5.2 目标与合法操作

```go
type TargetKind string // PLAYER | SHIELD | WINE
type TargetRef struct {
    Kind TargetKind `json:"kind"`
    PlayerID PlayerID `json:"playerId"`
    ResourceID ResourceID `json:"resourceId,omitempty"`
}
type DamageAllocation struct {
    Target TargetRef `json:"target"`
    Amount int `json:"amount"`
}
```

本体目标 ResourceID 必须为空；资源目标必须匹配所有者且实际存在。禁止通过客户端伪造资源 ID、重复目标、伤害额度或护盾绕过标志。双枪允许客户端提交分配方案，但总额与每项取值由引擎验证；普通效果客户端仅提交目标，伤害由效果定义生成。

### 5.3 命令集合

| 命令 | 请求参数 | 前置条件 |
|---|---|---|
| TOUCH | source: CounterRef, target: CounterRef | 当前行动玩家、无 Pending、剩余碰触次数 >0、目标为他人 |
| USE_WINE | wineId | 当前行动玩家、无 Pending、资源属于自己且到可用行动阶段、未满血 |
| END_ACTION | 无 | 当前行动玩家、无 Pending、已完成必须碰触 |
| SELECT_TARGETS | requestId, targets[] | Pending 类型为 ATTACK_TARGETS，操作者正确，目标集合符合约束 |
| ALLOCATE_DAMAGE | requestId, allocations[] | Pending 类型为 SPLIT_DAMAGE，合法且总额一致 |
| SELECT_COUNTER | requestId, counter | Pending 类型为 SWAP_COUNTER，目标为他方合法计数器 |
| RESCUE_WINE | requestId, wineId | 当前被询问救援者，酒实际存在；忽略主动使用的行动序号限制 |
| PASS_RESCUE | requestId | 当前被询问救援者 |
| ACTIVATE_SKILL / RESPOND_SKILL | skillId、requestId（如适用）、类型化参数 | 技能已注册且当前可用；MVP 不暴露给普通玩家 |

每个命令公共信封：`commandId`、`matchId`、`expectedVersion`、`kind`、`payload`。`ActorID` 由本地当前操作上下文或服务器认证会话提供，绝不可相信网络请求自称的身份。`requestId` 在等待期间唯一，响应必须对应当前 Pending。

### 5.4 引擎 API

```go
// 示例签名，具体 DTO 和构造函数在实现时补齐。
type Engine struct { /* state and immutable registry */ }

func NewMatch(cfg MatchConfig, seed uint64) (*Engine, error)
func RestoreMatch(snapshot GameState, registry Registry) (*Engine, error)
func (e *Engine) Apply(actor PlayerID, cmd Command) (Update, error)
func (e *Engine) Snapshot() GameState
func (e *Engine) ViewFor(viewer PlayerID) GameView
func (e *Engine) LegalActions(actor PlayerID) LegalActions
func (e *Engine) PreviewTouch(actor PlayerID, src, dst CounterRef) (TouchPreview, error)
```

`NewMatch` 完成初始化与进入首个可操作阶段。`Apply` 使用拷贝或可回滚事务：先校验信封和操作者，再对候选状态执行命令，自动推进至下一个输入点，检查不变量，成功后提交一次版本递增并生成事件批次；失败时状态、事件序号、资源 ID、随机状态均不变化。不要用未捕获 panic 处理非法输入。`PreviewTouch` 只读，不消耗随机数、资源或碰触次数，返回新值与触发效果摘要，不承诺尚待选择目标的最终伤害。

`Update` 包括 `matchId/version/fromEventSeq/toEventSeq/events/view/pending/legalActions`（后 3 项可针对观察者投影）；成功外部命令至少产生一个有意义的事件。初始化事件作为版本 0 的独立批次保存。重复指令的幂等缓存由 session/room 层维护，不放在纯规则引擎内。客户端版本冲突时必须重新同步。

### 5.5 事件目录

| 类别 | 事件 |
|---|---|
| 回合 | MatchStarted、RoundStarted、TurnStarted、PhaseChanged、TurnEnded、MatchFinished |
| 计数 | TouchPerformed（总是发出）、CounterChanged（仅真实变化）、CountersSwapped、EffectTriggered |
| 资源 | ShieldGranted、ShieldConsumed、ShieldDestroyed、ShieldExpired、WineGranted、WineUsed、WineDestroyed、WineExpired、ExtraShieldChanged |
| 结算 | ChoiceRequested、ChoiceResolved、DamageResolved、TargetSkipped、EffectSkipped、HPChanged |
| 濒死 | PlayerDying、RescueStarted、RescuePassed、PlayerRecovered、PlayerDied、RescueEnded |
| 技能 | SkillTriggered、SkillActivated、SkillResolved（后续角色） |

事件包含 `seq/version/type/actorId/payload`。`DamageResolved` 记录目标、请求伤害、普通护盾吸收量、额外护盾吸收量、实际体力伤害、是否绕过护盾；`HPChanged` 记录前后值。事件既是审计日志也是 UI 动画输入，但不是第二个独立状态源。首版采用快照权威 + 命令重演，不建设完整 Event Sourcing/CQRS 框架。

## 6. 回合状态机、结算栈与事件顺序

### 6.1 回合 FSM

```mermaid
stateDiagram-v2
    [*] --> Prepare
    Prepare --> Action: 准备效果完成
    Action --> Action: 使用酒 / 技能 / 碰触及结算
    Action --> End: 已完成必须碰触且主动结束
    End --> Prepare: 下一存活玩家
    Action --> Finished: 达成胜负
    Prepare --> Finished: 达成胜负
    End --> Finished: 达成胜负
    Finished --> [*]
```

回合阶段（Phase）与输入等待（Pending）为正交概念，不将 RESCUE、选择目标等硬塞进阶段枚举。每次进入 ACTION 时递增当前玩家 ActionOrdinal，重置该回合普通碰触预算和计数；技能可调整预算。跳过死亡座位，跨越座位列表末尾即增加轮次。阶段触发技能产生结算帧，帧未执行完前不得推进。

### 6.2 结算栈

使用显式、可序列化的有限类型帧，而非 goroutine 等待、闭包回调、递归函数调用栈或保存不可序列化的函数指针。

```go
type FrameKind string // PHASE | TOUCH | EFFECT | DAMAGE_BATCH | DAMAGE | RESCUE | DEATH | SKILL
type ResolutionFrame struct {
    ID string
    Kind FrameKind
    Step int
    // 使用明确的可序列化 payload union；按 Kind 唯一非 nil。
    Touch *TouchFrame
    Effect *EffectFrame
    DamageBatch *DamageBatchFrame
    Damage *DamageFrame
    Rescue *RescueFrame
    Death *DeathFrame
    Phase *PhaseFrame
    Skill *SkillFrame
}
type PendingAction struct {
    RequestID string
    FrameID string
    Kind string // ATTACK_TARGETS | SPLIT_DAMAGE | SWAP_COUNTER | RESCUE | SKILL_CHOICE
    ActorID PlayerID
    Options ChoiceOptions
    PromptCode string
}
```

`DamageBatchFrame` 保存已经校验并排序的目标列表与 `NextTargetIndex`；`RescueFrame` 保存濒死者、询问座位列表、当前索引、是否已拒绝以及当前请求；`EffectFrame` 保存效果 ID、触发玩家、来源计数器、当前步骤和选择结果。每次压入子帧前推进父帧的 Step/游标，防止子帧返回后重复执行同一伤害。

```text
Apply(actor, command):
  validate envelope and current state
  create transaction copy
  if pending exists:
    validate response and update owning frame; clear pending
  else:
    dispatch normal command; enqueue/push corresponding frame if needed
  while match is RUNNING and pending is nil:
    if stack empty:
      if next automatic phase transition exists: enqueue it
      else: break
    execute one step of top frame
    step may mutate state / emit events / push child frame / complete / create pending
    enforce deterministic progress and step budget
  validate state invariants
  commit candidate state and ordered events
  return Update
```

同一命令内部自动步骤应有合理安全预算（例如 2048 次，属于程序故障保护，不是玩法轮数限制）；超限时回滚该命令并返回 `INTERNAL_RESOLUTION_LIMIT`，记录帧链供开发排查，绝不静默跳过技能。首版阶段推进不产生无限自动回合：ACTION 等待用户指令。

### 6.3 碰触与效果判定顺序

1. 校验操作者、阶段、预算、双方计数器和存活状态。
2. 读取旧值与目标值，计算新值，增加 TouchUsed，发出 TouchPerformed（含 before、targetValue、after）。
3. 如果值改变，更新来源值，发出 CounterChanged，清理离开 5/6 的资源并发对应 Expired 事件。未改变不得清除资源。
4. 读取当前两个数，排序查组合注册表。若命中，生成组合效果；否则仅查本次来源的新数字对应单点。
5. 若命中 5、8 且来源新值为 5，按 A16 先授予普通护盾再执行狙击；否则只执行狙击。
6. 效果帧自动执行至需选目标、钩子交换、濒死等待等输入点；回合碰触次数已经消耗，不得重选碰触或撤销。
7. 全部效果完成后回到 ACTION，允许尚可执行的饮酒/主动技能或结束行动。

注意：碰触 0 后数值不变时，第 4—7 步仍正常执行；不要将数字效果注册到 CounterChanged 事件监听器上。

### 6.4 伤害与救援时序

```mermaid
sequenceDiagram
    participant P as 当前玩家
    participant E as Game Core
    participant R as 救援玩家
    P->>E: TOUCH（形成回旋镖）
    E-->>P: Pending: SELECT_TARGETS
    P->>E: SELECT_TARGETS（护盾、玩家本体）
    E->>E: 销毁被指定普通护盾
    E->>E: 结算本体伤害与剩余护盾
    alt HP <= 0
        E->>E: 压入 RescueFrame，保存父帧游标
        E-->>R: Pending: RESCUE
        R->>E: RESCUE_WINE 或 PASS_RESCUE
        E->>E: 回复并检查 HP；必要时继续询问
        E->>E: 恢复或死亡，检查胜负
    end
    E->>E: 若未结束对局则恢复原帧
    E-->>P: 权威快照与有序事件
```

状态转换：ALIVE -> DYING -> ALIVE/DEAD。DEAD 为终态。尚在救援中不得再次执行普通伤害子帧；技能系统未来若允许嵌套濒死，需单独定义规则，首版禁止。若死亡且未决效果剩余目标仍有效，按 A12 继续；死亡座位保留以便日志和座次追踪。若没有任何可用酒则自动完成死亡结算，无需逐个展示空弹窗。

### 6.5 技能扩展机制（不做通用脚本平台）

效果注册表使用 `map[EffectID]EffectSpec` 与固定数字/组合映射；普通伤害复用公共 DamageBatch 帧，不为每个数字复制伤害逻辑。角色定义用 Go 注册行为 + JSON 静态元数据（名称、最大体力、初始数字、技能文本、素材）。纯 JSON 不能执行任意代码。

```go
type EffectSpec struct {
    ID string
    Name string
    Kind string // DAMAGE | SHIELD | WINE | SWAP | FORTRESS | BULL | SPLIT
    Damage int
    MaxTargets int
    IgnoreShield bool
}
type Skill interface {
    ID() string
    Hooks() []HookPoint
    Evaluate(ctx ReadOnlyContext, hook HookPoint) (SkillPlan, error)
}
```

保留最小钩子：OnPrepare、OnActionStart、BeforeTouch、AfterTouch、BeforeDamage、AfterDamage、OnDying、OnEnd。只有规则明确的 hook 才参与对应事件。`BeforeDamage` 使用受约束的伤害修正对象；技能不能直接篡改全局状态，只生成结构化操作或结算帧；自动与可选技能明确区分。未来同一 hook 的触发顺序采用 priority -> 以当前回合起始的座次 -> skillID，固定顺序防止 map 遍历随机化。禁止技能自行无限递归或绕过权限。首版用开发测试技能验证预算调整、伤害减免、暂停恢复，不能把测试技能当正式角色发布。

## 7. Wails 客户端与前后端接口

### 7.1 服务边界

Wails v3 使用注册服务和自动生成 TS bindings。桌面层统一将核心错误转换成结构化结果，不在绑定中传递 channel、接口实现或内部 GameState。以下为 API 草案（方法名需与生成 bindings 对齐）：

```go
type GameService struct { /* session manager, emitter */ }
func (s *GameService) StartLocal(req StartLocalRequest) (SessionView, error)
func (s *GameService) Connect(req ConnectRequest) (LobbyView, error)
func (s *GameService) CreateRoom(req CreateRoomRequest) (LobbyView, error)
func (s *GameService) JoinRoom(req JoinRoomRequest) (LobbyView, error)
func (s *GameService) SetReady(ready bool) (LobbyView, error)
func (s *GameService) StartMatch() (SessionView, error)
func (s *GameService) GetSession() (SessionView, error)
func (s *GameService) GetSnapshot() (GameView, error)
func (s *GameService) SubmitCommand(req CommandDTO) (CommandResult, error)
func (s *GameService) PreviewTouch(req PreviewRequest) (TouchPreview, error)
func (s *GameService) LeaveSession() error
func (s *GameService) GetSettings() (Settings, error)
func (s *GameService) SaveSettings(req Settings) error
```

事件名统一：`game:update`（权威对局批次）、`lobby:update`（房间成员/准备状态）、`connection:update`（连接状态）。M5 增加 replay 服务的 List/Get/Export 等方法，避免单服务无限膨胀。绑定生成目录以脚手架实际配置为准，不手写伪造 bindings。

`SubmitCommand` 的返回值只表示请求接受/拒绝及最新版本提示，真正更新来自 `game:update`；本地与联机一致。`StartLocal/GetSnapshot/GetSession` 提供初始/重同步快照。先注册事件监听，再读取 Session，按 sessionID/matchID/version 丢弃陈旧返回。每次切换 Session 解除旧订阅，避免 React StrictMode 重复监听。Wails 服务调用或网络断开时必须有明确可见状态。

本地热座模式的当前操作者由 session 根据 Pending.ActorID 或回合玩家计算；前端可在不同操作者间展示交接提示。人机座位由 bot 控制，不允许 UI 冒充。联机仅允许认证成员自己的合法操作。

### 7.2 前端数据模型与更新规则

```ts
type GameView = {
  matchId: string;
  version: number;
  lastEventSeq: number;
  status: 'RUNNING' | 'FINISHED';
  roundNumber: number;
  turnNumber: number;
  currentPlayerId: string;
  phase: 'PREPARE' | 'ACTION' | 'END';
  players: PlayerView[];
  pending: PendingView | null;
  legalActions: LegalActions;
  result: MatchResult | null;
};
```

实际 DTO 由 Go bindings 生成；上面仅表达字段语义，不维护两套独立协议定义。玩家视图展示体力、最大体力、两个计数器、每个绑定护盾/酒的 ID、额外护盾数量与存活状态。当前 Pending 的合法选项与可用资源由后端下发；非响应者只收到等待对象和提示，不获得操作授权。

- `gameStore`：权威快照、已处理事件序号、连接状态、错误提示。新版本原子替换旧快照；重复批次丢弃，版本跳跃时请求全量同步。
- `uiStore`：选中的来源计数器、碰触目标、攻击分配、hover 预览、日志显示、动画队列；不保存另一份可修改的体力和数字真值。
- `settingsStore`：音量、动画速度、分辨率/全屏、语言、减少动态效果。
- 动画播放不可阻塞引擎、网络或救援超时；收到新快照立即刷新权威状态，动画按事件顺序独立播放，可快速跳过。新 Pending 优先显示，过时目标选择清空。
- 禁止乐观扣血/生成资源。双击防抖仅为 UX，真正的幂等由命令 ID 保证。

## 8. 游戏 UI / UX 设计

### 8.1 页面与布局

默认窗口 1280×800，最小建议 1024×640（逻辑像素），可缩放及全屏。使用深色策略棋盘 + 低饱和色，突出数字、回合与合法目标。首版使用自绘 SVG 图标和占位立绘即可，确保无外部网络时也可用，不依赖生成素材。

| 页面 | 主要功能 |
|---|---|
| Home | 本地对战、创建/加入房间、规则手册、设置、退出 |
| LocalSetup | 2—4 人、昵称、默认角色、真人/AI、可选测试种子（开发模式） |
| Lobby | 房间码、玩家座次、准备/取消准备、房主开始、连接状态 |
| Battle | 对局主界面、玩家区域、计数器交互、资源目标、阶段条、操作面板、事件日志 |
| Result | 胜者/平局、各玩家最终状态、再来一局、返回大厅 |
| Rules | 规则表、特殊交互说明、临时规则标注 |
| Replay（M5） | 历史对局、事件/步骤进度、播放/暂停/跳转 |

```text
┌──────────────────────────────────────────────────────────────┐
│ 加法游戏    第 3 轮 / 玩家 A    准备 · 行动 · 结束    设置   │
├───────────────────────────────────────┬──────────────────────┤
│            玩家 B · HP 3/4           │ 对局日志             │
│               [3] [8]                │ B 获得普通护盾        │
│                                       │ C 触发二刀流          │
│ 玩家 C [4][4]           [6][0] 玩家 D │ ...                  │
│                                       │                      │
│          当前提示：请选择碰触目标      │ 规则速查             │
│          预览：3 + 2 → 5 / 狙击+盾    │ 5、8：狙击           │
│                                       │                      │
│         玩家 A（当前操作）            │                      │
│       HP 4/4  [5] [3]  额外盾×1       │                      │
│              绑定资源 / 酒            │                      │
├───────────────────────────────────────┴──────────────────────┤
│ 已碰触 0/1    使用酒      角色技能      确认选择 / 结束行动   │
└──────────────────────────────────────────────────────────────┘
```

布局规则：本机玩家在下方，其他玩家按相对座次放上/左/右；两人局只保留上下，三人局适配侧上布局。热座模式按当前响应者显示视角。每个玩家卡包含昵称、角色、体力、两个大数字及各自绑定资源；额外盾只展示数量，无可点击攻击态。普通盾和每瓶酒拥有独立的 hit area、tooltip 与可选高亮；本体点击区域与计数器区域分离，防止事件冒泡造成误攻击。

### 8.2 操作链路

| 状态 | 用户操作 | 反馈 |
|---|---|---|
| 等待碰触 | 点击自己一个计数器，再点击他方一个计数器；可取消未提交选择 | 高亮合法目标、显示加法与可能触发效果 |
| 确认碰触 | 点击确认（可后续设置快捷确认） | 提交 TOUCH，禁用重复点击，播放连线/数字翻转 |
| 普通攻击 | 选择合法本体/普通盾/酒 | 显示效果伤害和已选目标数，确认后提交 |
| 双枪 | 单目标 2 或两个各 1 | 可视化分配，不允许重复目标或非法额度 |
| 钩子 | 选择他方计数器 | 显示双方预计交换数字，确认 |
| 濒死救援 | 当前响应者选择一瓶酒或拒绝 | 濒死标记、所需回复、可选资源、倒计时（联机） |
| 行动结束 | 点击结束行动 | 未碰触则禁用并提示原因；无待结算才允许 |

所有强制选择弹窗必须依据 PendingAction 展示，不允许关闭后使游戏卡死；可撤销本地未确认选择，但不能撤销已经提交的合法指令。网络重连后恢复实际 Pending，不根据上次打开的弹窗猜测。操作必须同时支持鼠标及基础键盘导航（Tab/Enter/Escape）；用描边、文字、图标区分合法/非法，不能仅依赖颜色。

### 8.3 视觉与动画约束

设计令牌建议：背景 `#111827`、面板 `#1E293B`、边框 `#334155`、正文 `#E5E7EB`、次要文字 `#94A3B8`、当前行动/选中 `#E5BE78`、伤害 `#F87171`、回复 `#4ADE80`、护盾 `#60A5FA`。以上为可替换初始风格，不是最终美术定稿。统一圆角、8px 间距基线、计数器等宽数字、清晰中英文 UI 字体，避免多层卡片堆叠。

碰触连线 150—250ms、数字翻转 150—250ms、伤害/回复浮字 250—400ms，允许关闭/加速。不要通过 sleep 等待动画完成再结算游戏。攻击动画使用抽象卡牌图形；音频和外部图片均应记录授权来源及署名，默认内置占位素材不使用未授权商业游戏立绘。

## 9. 联机架构与协议

### 9.1 部署模式

- 本地：Wails 进程内 LocalSession，无需网络。
- 局域网：运行独立 `addition-server`，各客户端填写主机地址及端口；默认绑定 `127.0.0.1:8080`，LAN 显式配置监听地址并提示防火墙。无需自动发现、P2P/NAT 穿透。
- 互联网：同一服务器二进制部署到公网服务器，通过 HTTPS/WSS 反向代理访问；好友分享服务器地址与房间码。首版房间服务为单节点，不做跨节点迁移。

### 9.2 房间生命周期与身份

房间状态 `WAITING -> PLAYING -> FINISHED -> CLOSED`。WAITING 可加入、退出、调整准备状态；只有房主可以开始，必须达到 2—4 人且所有真人准备就绪（房主也须准备，AI 自动准备）。开始后冻结成员与角色配置。房主离开等待房间时转移给最早加入的存活在线成员；无人时关闭。对局中房主没有修改规则或强制裁决权限。

使用随机房间码（例如 8 位易读字符）用于定位，使用独立高熵随机 session token 用于身份与重连；房间码不是认证凭据。房间码碰撞时重试。创建/加入通过 HTTP 获得 token，后续 Go WS 客户端使用 Authorization 头；禁止 token 放入 URL 或日志。昵称最长 24 个字符、去控制字符，不作为认证键。首版不引入账号密码。

| HTTP 路由 | 方法 | 说明 |
|---|---|---|
| `/healthz` | GET | 进程健康检查 |
| `/api/v1/rooms` | POST | 创建房间，返回 roomCode/playerId/token |
| `/api/v1/rooms/{code}/join` | POST | 加入，返回成员身份 |
| `/api/v1/ws` | GET + Upgrade | Bearer token 认证后进入房间通信 |

房间码/成员校验、容量限制、准备操作等均由房间 actor 处理。连接断开不等同死亡；玩家在重连宽限内保留座位。断线期间当前操作仍有倒计时，超时使用默认动作；宽限后持续使用 AI 代管直至合法重连或对局结束（不额外改变血量）。房间结束后可回大厅重开新 MatchID，旧 token 与旧对局指令严格区分。重启服务导致活动房间丢失时明确提示；首版不承诺进程崩溃后恢复活动联机房间。

### 9.3 Room Actor 并发模型

```mermaid
flowchart LR
    R1[WS Reader A] --> Q[Room Inbox]
    R2[WS Reader B] --> Q
    Timer[服务器超时事件] --> Q
    Bot[Bot 决策结果] --> Q
    Q --> A[Room Actor / 单 goroutine]
    A --> E[Engine Apply]
    E --> A
    A --> O1[有界发送队列 A]
    A --> O2[有界发送队列 B]
    O1 --> W1[WS Writer A]
    O2 --> W2[WS Writer B]
```

- actor 独占房间状态与 Engine；所有客户端命令、超时、连接变化、机器人响应均经有界 inbox；连接读写由独立 goroutine 管理。
- actor 不在内部执行阻塞 WS 写入、磁盘写入、等待 UI 响应或长时间 AI 搜索；发送队列满时断开慢客户端，重连获取快照。
- 定时器带 `matchId + version + requestId/turnNumber + timerGeneration`，防止旧超时修改新状态。时钟位于 room 层，核心不读取真实时间；超时转换为普通合法命令并记录来源。
- 当前 Pending 只等待其 ActorID；无 Pending 才等待当前行动玩家。默认每个正常输入点 30 秒、救援 15 秒。超时救援默认拒绝，强制选择由确定性合法动作选择器完成；若已完成碰触且无必选效果，超时结束行动。无合法动作应作为规则异常处理，不能静默跳回合。
- 定时器的创建/取消、goroutine 生命周期与 context 取消必须可测试；房间关闭时清理资源。

### 9.4 WebSocket 消息格式（协议 v1）

统一信封 `type/protocolVersion/messageId/payload`。客户端消息 ID 用于请求关联；对局 commandId 用于幂等。核心命令与 Wails 使用同一 DTO。

```json
{
  "type": "COMMAND",
  "protocolVersion": 1,
  "messageId": "msg-001",
  "payload": {
    "commandId": "cmd-001",
    "matchId": "match-001",
    "expectedVersion": 12,
    "kind": "TOUCH",
    "payload": {
      "source": {"playerId": "p1", "index": 0},
      "target": {"playerId": "p2", "index": 1}
    }
  }
}
```

```json
{
  "type": "GAME_UPDATE",
  "protocolVersion": 1,
  "messageId": "srv-013",
  "payload": {
    "matchId": "match-001",
    "version": 13,
    "fromEventSeq": 51,
    "toEventSeq": 54,
    "events": [],
    "view": {"matchId": "match-001", "version": 13, "lastEventSeq": 54},
    "deadlineUnixMs": 1797160000000
  }
}
```

上例仅展示信封和字段类型，真实 `events` 不得为空且须覆盖 51—54，真实 `view` 必须包含完整 GameView。deadlineUnixMs 为示例数值，实际由服务器生成，非等待状态时为空。消息目录：

| 方向 | type | 语义 |
|---|---|---|
| C→S | HELLO | 协议/规则版本协商，lastKnownMatchId/version/eventSeq |
| C→S | SET_READY / START_MATCH / LEAVE_ROOM / REMATCH | 房间操作 |
| C→S | COMMAND | 对局操作信封 |
| C→S | GET_SNAPSHOT | 全量重同步 |
| S→C | WELCOME / LOBBY_UPDATE | 当前身份及房间视图 |
| S→C | GAME_SNAPSHOT | 权威全量视图及等待请求 |
| S→C | GAME_UPDATE | 单版本完整视图 + 该版本事件批次 |
| S→C | ACK | 关联 messageId/commandId、处理结果和 acceptedVersion |
| S→C | ERROR | 稳定错误码、可读消息、latestVersion（如适用） |

`COMMAND` 幂等规则：每局按 `(playerId, commandId)` 保存成功结果及请求摘要；同 ID 同载荷返回原 ACK、不再次执行、不再次广播；同 ID 异载荷返回 `COMMAND_ID_CONFLICT`。先校验身份/MatchID，再查成功幂等缓存，再校验 expectedVersion。首版保存整局成功命令 ID（可与命令日志共用），不能随意淘汰导致重复伤害。拒绝命令不修改版本，重试经重同步后使用新 ID。房间管理命令由 actor 按实际状态幂等处理。

断线重连：指数退避 1/2/4/8 秒（上限 10 秒并加抖动）；认证并 HELLO 后服务器发送全量快照，后续按同一发送队列顺序发送更新。快照订阅注册与初始发送在 actor 内完成，避免丢失快照后的首个事件。客户端按版本/序号检测遗漏，遗漏则请求快照，不自行推算状态。ACK 与 GAME_UPDATE 到达先后均应正确处理；未确认命令只可按原 ID 原 payload 重发。

### 9.5 错误码与安全

| 错误码 | 处理 |
|---|---|
| INVALID_COMMAND / INVALID_COUNTER | 参数或枚举错误；提示并保留状态 |
| NOT_YOUR_TURN / WRONG_PHASE | 拒绝操作；刷新合法动作 |
| TOUCH_REQUIRED / TOUCH_LIMIT_REACHED | 碰触不足或超出次数 |
| PENDING_ACTION_REQUIRED / REQUEST_EXPIRED | 必须响应当前 Pending，旧请求失效 |
| INVALID_TARGET / DUPLICATE_TARGET / INVALID_ALLOCATION | 目标、数量或伤害分配不合法 |
| RESOURCE_NOT_FOUND / WINE_NOT_AVAILABLE | 资源已消失或时机非法 |
| STALE_VERSION / MATCH_MISMATCH | 请求全量快照 |
| COMMAND_ID_CONFLICT | 拒绝同 ID 异载荷 |
| UNAUTHORIZED / ROOM_NOT_FOUND / ROOM_FULL / ROOM_IN_PROGRESS | 认证或房间错误 |
| INCOMPATIBLE_PROTOCOL / INCOMPATIBLE_RULES | 拒绝不兼容客户端 |
| MATCH_FINISHED / INTERNAL_RESOLUTION_LIMIT | 对局终止或引擎内部故障 |

HTTP 限制请求体（建议 32 KiB），WS 限制消息大小（64 KiB，服务器快照可使用独立更高上限如 1 MiB），校验 JSON 类型、字符串长度和枚举，限流创建/加入及命令频率；拒绝未知指令。客户端不接受任意远程 HTML/JS，不在 WebView 中加载外部站点。默认公网只允许 WSS/HTTPS；本地/LAN 明文连接需明确告知。WS 使用原生 Go 客户端，不将跨源检查全面关闭；按实际部署配置允许来源，认证始终必需。日志不打印 token、完整认证头或敏感配置。首版服务器上限暂定 100 房间并通过负载测试调整。

## 10. 人机对战与平衡性模拟

M4 实现启发式 AI，暂不要求 MCTS。AI 通过 LegalActions 和只读状态枚举合法动作；响应选择目标、交换、饮酒、结束行动与救援，而不仅是碰触。调用相同 Engine.Apply，不拥有特殊权限。机器人策略不可依赖 UI 或直接修改状态。

- 简单：固定种子下随机合法动作；优先完成强制选择。
- 普通：枚举所有碰触来源与目标（4 人局至多 12 种基础碰触），对攻击、分配、交换及救援选择进行启发式评分。评分参考实际体力伤害、自身恢复、资源变化、下一回合的潜在组合、目标威胁和 0 的战术价值。数值权重放配置/常量并记录，允许调参。
- 自由混战没有固定盟友；机器人优先自救，是否救他人根据局势评分，不能把任何玩家隐式当同队。
- 可选高级：使用可克隆 Engine 模拟至完整行动结束，双人采用 Minimax/Alpha-Beta，多人考虑 Maxⁿ/MCTS；仅在有测试与性能数据时加入。

决策使用快照版本，异步计算结果回到 actor 后必须重新校验；结果过期直接丢弃。超时使用快速合法动作兜底。`cmd/sim` 可批量执行固定种子对局，统计胜率、首位胜率、回合长度、各效果触发频率、濒死次数、平局与超长对局。仿真可以设置最大轮数作为统计截断，但真实游戏无轮数上限；截断不记作真实平局。避免使用 LLM 决定每步游戏操作。

## 11. 持久化、日志与回放

### 11.1 本地数据

使用 `os.UserConfigDir()` / `os.UserCacheDir()` 等平台路径，不在程序安装目录或当前工作目录随意写入。建议 `AdditionGame/settings.json` 与用户数据目录下 `game.db`。设置采用 schemaVersion、默认值、临时文件 + 原子替换（Windows 实现需验证替换行为）；损坏时备份原文件并恢复默认，提示用户。

本地对局支持 M5 手动/自动保存至每个成功命令后的稳定点，包括等待攻击目标、钩子和濒死救援。保存完整 GameState（包含结算栈、Pending、规则配置、序号、RNG 状态）与日志，恢复时执行不变量校验，不重新触发已结算的效果。首版允许本地恢复；网络活动房间进程重启恢复不在承诺范围。

### 11.2 SQLite 数据表

| 表 | 字段（核心） | 用途 |
|---|---|---|
| matches | id PK, rule_version, rule_config_json, seed_text, mode, status, started_at, finished_at, result_json | 对局元信息，seed 用文本避免精度丢失 |
| match_commands | match_id, version, actor_id, command_id, payload_json, state_hash | 成功指令序列；PK(match_id,version)，UNIQUE(match_id,actor_id,command_id) |
| match_events | match_id, event_seq, version, type, payload_json | 有序日志；PK(match_id,event_seq) |
| match_snapshots | match_id, version, state_json, schema_version, state_hash | 可恢复快照；PK(match_id,version) |
| schema_migrations | version PK, applied_at | 数据库迁移 |

初始快照保存 version 0；本地保存启用后每个接受的指令在同一 DB 事务写入命令、事件、快照、对局状态，提交成功后再发布对应持久化成功状态。M5 本地 Session 使用其单独工作队列执行写入，不在 UI 线程或网络房间 actor 内阻塞；DB 失败明确标记保存失败，保留未持久化状态供重试，不能伪称已保存。服务器可异步写完整命令/事件用于历史记录，但活动房间以内存权威为准；故障需记录归档不完整。SQLite 开启外键、busy_timeout，单写者，按实际测试选择 WAL。

### 11.3 回放与确定性

回放文件包含 schemaVersion、ruleVersion、冻结 RuleConfig、开局玩家/角色/座次、随机种子与算法版本、初始状态、每个已接受命令、事件及可选快照。基于同一规则版本重新执行命令并校验状态哈希（规范序列化：稳定字段顺序、map 键排序、排除壁钟时间/网络字段）。原始种子之外保存已确定座次，避免未来随机库差异。规则版本不匹配且无兼容处理时只允许阅读已保存事件，不执行错误的重演。禁止回放模式改变原始记录；导入文件限制体积并验证 schema/枚举，不执行外部脚本。

## 12. 测试规格与验收用例

### 12.1 规则自动化测试（必须覆盖）

采用表驱动 Go 单测，fixture 明确玩家座次、计数器、资源 ID、体力、当前阶段；测试通过合法命令执行或专门的测试状态构造器，不允许生产接口绕过规则直接改状态。以下为最低覆盖矩阵。

| ID | 场景 | 预期 |
|---|---|---|
| T01 | 8 碰触 7 | 来源变为 5、目标仍为 7；无组合时获普通盾 |
| T02 | 初始 1、1 | 不自动触发回旋镖 |
| T03 | 4、4 中任一 4 碰触 0 | 再触发二刀流、消耗一次碰触、无 CounterChanged |
| T04 | 6、2 的 6 碰触 0 | 再生成酒（A02），旧酒不消失 |
| T05 | 0、0 碰触 0 | 触发乱拳，状态不被重置 |
| T06 | 双 0 碰触非零 | 正常改变来源，按组合/单点判定 |
| T07 | 4、4 由碰触形成 | 仅二刀流，不额外触发刀 |
| T08 | 3、8 的 3 碰触 2 | 狙击 + 普通盾 |
| T09 | 5、3 的 3 碰触 5 | 仅狙击，既有盾保留 |
| T10 | 5、8 中 5 碰触 0 / 8 碰触 0 | 前者狙击+盾，后者仅狙击 |
| T11 | 未消耗普通盾绑定 5 变成 7 | 护盾消失；另一个计数器资源不受影响 |
| T12 | 5 碰触 0 已有盾/盾已耗尽 | 前者不叠加，后者补回（A03） |
| T13 | 两个 5 形成/重复碰触 0 | 补齐普通盾并每次额外盾 +1（A04）；额外盾不随数字变化 |
| T14 | 9 碰触 0 后选对方 5 | 交换，己方获得 5 并有盾，对方获得 9 不触发钩子 |
| T15 | 对方因交换离开 5 | 旧护盾清除，不随数字转移；酒同理 |
| T16 | 交换获得 6 或普通非碰触得到 9 | 不产生酒/钩子（A06/A17） |
| T17 | 满血获得酒 | 正常储存，不自动消耗 |
| T18 | 新酒同一行动阶段主动使用 | 拒绝；下个己方行动阶段允许（非满血） |
| T19 | 6 离开为其他值 | 对应绑定酒全部清除，其他资源不变 |
| T20 | 回旋镖选 B 本体和 B 酒（B 有 1 普通盾） | B 盾、酒都消失，HP 不变 |
| T21 | 回旋镖选 B 盾和 B 酒 | 均摧毁，HP 不变 |
| T22 | 回旋镖选 B 本体和 B 盾 | 先摧毁盾再扣 HP 1，酒保留 |
| T23 | B 只有本体（双人） | 回旋镖仅一个目标、1 伤害 |
| T24 | 二刀流直接攻击普通盾 | 盾摧毁，剩余伤害不溢出 |
| T25 | 攻击酒且 B 拥有普通和额外盾 | 酒摧毁，所有盾与 HP 不变 |
| T26 | 本体有普通盾1、额外盾1，受2伤害 | 两盾按顺序各消耗1，HP不变 |
| T27 | 本体有两类护盾，消音枪或念力 | 直接扣 HP1，盾不变（念力 A01） |
| T28 | 双枪集中与分散 | 合法 2 或 1+1；拒绝重复目标、3点、0点 |
| T29 | 金牛撞击 | 按 A05 自回2并攻击1，可选自身（A08），不超过最大体力 |
| T30 | 自己 HP0 有酒 | 可自救且恢复至1，救援立即结束 |
| T31 | HP-1，某玩家有两瓶酒 | 连续使用两瓶可救回1（A11）；中途拒绝则轮到下一座位 |
| T32 | 当前回合 A，目标 C 濒死 | 按 A→B→C→D 顺序询问，跳过无资源者与死者 |
| T33 | 一圈无人救援 / 回复仍不大于0 | 死亡、资源清除、跳过未来回合 |
| T34 | 多目标首目标濒死 | 暂停；救援结束继续下个目标，不重复扣血 |
| T35 | 后续选中资源已被消耗 | 跳过失效目标，不转为攻击本体 |
| T36 | 未碰触提前结束、第二次碰触、非当前玩家碰触 | 全部拒绝且状态完全不变 |
| T37 | 死亡座位跨越轮次 | 正确跳过并增加轮数，无重复回合 |
| T38 | 仅余一人/无人 | 胜利/平局，未结算帧清空，拒绝继续命令 |
| T39 | 保存于攻击选择/救援，恢复 | Pending ID 和栈一致，后续命令结果与不中断一致 |
| T40 | 濒死前后旧请求/错误 actor/错误版本 | 拒绝且不改变状态 |
| T41 | 全部 100 种最终数字组合 | 映射准确、排序对称、其余组合不触发；来源数字按单点表判定 |
| T42 | 普通攻击所有非法目标种类 | 拒绝额外盾、已死亡者、自己、假资源 ID、重复目标 |
| T43 | 测试技能调整碰触预算/伤害减免 | 正确影响公共规则，禁止旁路写状态 |
| T44 | 组合 5、8 先获得盾后攻击自身不合法 | 正常选择他方；无效选择不得重发授盾 |
| T45 | 当前玩家因金牛自击濒死死亡且还有两名存活者 | 按 A12 正确结算并跳至下一存活座位 |

### 12.2 不变量与属性测试

每次成功 Apply 后检查：计数器 0—9；Shield 只能绑定 5；Wine 只能绑定 6；资源 ID 唯一；额外盾非负；HP 不超过 MaxHP；ALIVE 的 HP>0、DYING 的 HP<=0、DEAD 不可行动；非结束状态的当前玩家存在（当前玩家死亡但有待结算帧时允许临时存在）；Pending 必须对应栈顶等待帧及唯一响应者；结束对局无 Pending/未完成帧；TouchUsed 不超过预算；无 Pending 且栈空时应停在合法输入点或结束状态。测试在事务提交边界执行，允许帧内部短暂过渡状态。

Fuzz：任意合法数字碰触、非法命令解码、随机合法对局序列；非法命令不改变状态哈希；相同初始状态与命令序列得到相同最终状态及事件。枚举 100 种数字组合之外覆盖全部 100 种来源值/目标值的取模运算。

### 12.3 集成与端到端

| ID | 测试场景 | 预期 |
|---|---|---|
| I01 | LocalSession 与 Room Engine 同种子同命令 | 一致的规则状态及事件 |
| I02 | 同一 commandId 重发 | ACK 一致，无重复结算 |
| I03 | 两个并发同版本命令 | 只有合法且首先接受的命令成功，另一方拒绝或幂等 |
| I04 | 连接断开于攻击/濒死选择期间 | 重连后得到完整快照和当前 Pending |
| I05 | 过期定时器或旧 MatchID 指令 | 不影响新回合/新对局 |
| I06 | 慢客户端/房间关闭 | 不阻塞其他玩家，goroutine 正常释放 |
| I07 | 伪造 ActorID、房间 token、直接提交伤害 | 拒绝，权威状态保持不变 |
| I08 | 事件丢失/重复/乱序模拟 | 前端丢弃旧消息或发起重同步，不双重更新 |
| I09 | SQLite 保存后恢复/损坏文件 | 恢复一致，异常明确报错 |
| U01 | 本地启动→2人对战→碰触→攻击→胜负 | 完整可玩流程，无假数据 |
| U02 | 资源目标与玩家本体同时选择 | 独立高亮、正确选中数量、伤害日志正确 |
| U03 | 救援期间非当前响应者 | 只看到等待状态，无法点击提交 |
| U04 | 1024×640、1280×800、缩放和全屏 | 关键操作可达，日志可滚动，无重叠遮挡 |
| U05 | UI 切换/StrictMode/重复订阅 | 事件仅处理一次；离开会话清理监听 |
| U06 | 键盘、减少动画、断线错误 | 能操作且有可理解反馈 |

CI 建议：`go test ./...`（有平台依赖的桌面包在相应 OS runner 测试）、`go test -race ./internal/game/... ./internal/room/... ./internal/session/...`（runner 需支持 race）、`go vet ./...`、`npm ci`、`npm run typecheck`、`npm run test -- --run`、`npm run build`。Wails v3 真实构建使用 Windows runner；Playwright 可先测试使用明确标记测试替身的 React 页面，最终仍需启动实际桌面客户端验证真实 bindings。测试替身不得打入正式生产路径。

## 13. 非功能目标与工程质量

下列为待实测目标，不是已达到的性能声明。

| 项目 | 首版目标 |
|---|---|
| 核心结算 | 常见无技能命令 P95 < 5ms（不含 UI、网络、磁盘；指定基准环境） |
| 网络响应 | 局域网常规指令 P95 < 150ms（不含玩家选择、动画） |
| 房间并发 | 单进程 100 个 4 人房间的模拟负载下无竞态、无持续 goroutine 泄漏 |
| 核心覆盖率 | game 包语句覆盖率目标 ≥85%，但关键规则矩阵必须全覆盖 |
| 可维护性 | Go 格式化、TS strict、类型化命令、稳定错误码、规则配置可追溯 |
| 离线可用 | 本地模式不请求网络素材、不要求登录 |
| 可观察性 | `slog` 结构化日志，matchId/roomCode/version/commandId，错误定位帧链；不输出认证凭据 |
| 包体积 | 记录 Windows 实际安装包及运行内存；不承诺未经实测的固定体积 |

性能优化顺序：先保证确定性与正确性，再基准测试事务深拷贝、快照序列化和事件广播；只有数据显示瓶颈才优化。避免早期引入增量网络状态、对象池、复杂缓存。客户端无须强制 60fps 的持续游戏循环，动画由浏览器按需调度。

## 14. 初始化、构建与运行

官方 Wails v3.0.0 命令如下，执行前核对 Go/Node/npm 与 Windows WebView2 Runtime。Node 使用与模板兼容的 LTS 版本，并记录实际版本。Windows 如缺少 WebView2 需安装；开发者可使用 `wails3 doctor` 检查环境。

```bash
go version
node --version
npm --version
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0
wails3 doctor
wails3 init -l
wails3 init -n AdditionGame -t react
cd AdditionGame
wails3 dev
```

Wails v3 的 `react` 模板默认为 TypeScript。若当前仓库已初始化，不重新运行 init；如 CLI 模板行为与文档有变化，以固定版本 `wails3 init -l` 和生成项目为准。保留生成的绑定任务、Taskfile、原生资源嵌入流程。

```bash
# 在仓库根目录
wails3 build
# 发布打包（确认模板生成的 package 任务支持目标平台）
wails3 package
# 联机服务端
go build -o bin/addition-server.exe ./cmd/server
# Windows 下运行（由 M4 实现这些参数）
./bin/addition-server.exe --listen 127.0.0.1:8080
```

客户端开发脚本应由 AI IDE 补齐：`npm run typecheck`、`npm run test`、`npm run build`；不要假设模板天然有这些脚本。README 记录 Windows PowerShell 实际运行命令、Linux/macOS 条件（非首发验收）、服务端参数、局域网防火墙与配置方式。服务端后续可提供多阶段 Dockerfile，容器默认非 root，暴露单一 HTTP 端口并由反向代理终止 TLS。首版不强制 Docker。

## 15. 实施路线与逐阶段验收

AI IDE 必须按顺序实施，不能为了早出 UI 同时复制一套 JS 规则引擎。单阶段内部可先建立可编译的垂直切片，再补齐规则覆盖。

| 阶段 | 任务 | 完成判据 |
|---|---|---|
| M0 工程初始化 | Wails React TS 模板、目录、依赖锁定、文档、测试与 CI 基础 | 真实 Wails 窗口能运行；Go/TS 测试脚本可执行；记录版本 |
| M1 核心模型 | 状态、回合、碰触、组合映射、资源、合法操作、确定性事件 | T01—T07、T11、T17—T19、T36—T37、T41 的对应已实现部分通过；无 UI/网络依赖 |
| M2 完整结算 | 结算栈、所有 14 组合与 7 单点、钩子、伤害、救援、胜负、恢复模型 | T01—T42、T44—T45 全部通过；随机合法对局测试；无未实现核心规则占位 |
| M3 本地可玩 | LocalSession、Wails GameService、React 棋盘、所有强制选择、日志、规则手册、结果页面 | U01—U06 中本地相关项通过；2—4 人热座可完整对局；真实 bindings 验证 |
| M4 好友联机与扩展 | Room Actor、HTTP/WS、身份、幂等、超时、重连、启发式 AI、技能扩展接口 | I01—I08、T43 通过；两个客户端独立联机完整对局；断线恢复和并发测试；人机完整对局 |
| M5 发布完善 | SQLite 保存、回放、设置、音效、动画、素材授权、Windows 打包 | I09、U01—U06 全通过；实际安装/启动验证；生成发布包及测试报告 |

M1 仅运行已实现范围用例，其余测试应先登记为待实现，不允许长期跳过；M2 必须补齐整个基础规则矩阵。M3 不允许用未实现后端的假数据展示冒充可玩版本。M4 技能系统只以测试角色证明扩展能力，正式技能须等待用户提供定义。

### 15.1 每次实现任务的 Definition of Done

- 代码已实现并格式化，无关键 TODO/空 handler/占位成功响应。
- 正向、负向与边界测试已运行，报告真实结果及环境。
- UI 的禁用/提示与后端校验一致；所有操作由权威引擎裁决。
- 对应文档、规则决策、接口协议、依赖锁文件同步更新。
- 不引入未授权素材、明文密钥、对外暴露的调试接口或不必要的外部依赖。
- 无破坏现有阶段功能的回归；构建失败或未验证事项明确列出。

## 16. 给 AI IDE 的首条任务提示（可复制）

```text
请完整阅读 docs/DESIGN.md（若文件在仓库根目录则先阅读该文件），将其作为《加法游戏》的唯一技术设计基线。

先检查当前仓库与工具链，不覆盖已有代码。使用 Wails v3.0.0 + Go + React TypeScript 官方模板，完成 M0 和 M1。暂不实现互联网联机、数据库、复杂特效或正式角色技能。

重点：建立纯 Go Game Core，按照文档定义 GameState、Command、Event、回合状态机、计数器碰触和数字组合判定，保持确定性及失败事务不修改状态；预留显式结算帧结构。所有待确认规则按第 3.7 节集中记录为 ASSUMPTION，不得自行更改。先写表驱动测试，再实现代码，运行实际测试与构建。

完成后更新 docs/IMPLEMENTATION_STATUS.md，报告新增/修改文件、已执行命令、真实测试结果、未完成事项及下一阶段建议。不要跳过核心测试，不要生成仅有静态 UI 的假游戏，不要引入与文档无关的技术栈。若环境缺少依赖或无法启动桌面窗口，明确记录实际错误，不伪造通过结果。
```

后续任务可直接指定：“基于 DESIGN.md 与 IMPLEMENTATION_STATUS.md，完成 M2 并逐一验证规则测试矩阵”，依次推进 M3—M5。每阶段结束后审查规则偏差再进入下一阶段。

## 17. 技术参考与版本依据

以下仅为技术实现参考；游戏规则均来自用户原始规则及明确标记的临时设计决策。核对日期：2026-12-13。

- Wails v3 稳定版发布公告（2026-10-26）：https://wails.io/blog/wails-v3-released/
- Wails v3 官方初始化与 React 模板：https://v3.wails.io/quick-start/first-app/
- Wails v3 安装及平台依赖：https://wails.io/quick-start/installation/
- Wails v3 构建：https://v3.wails.io/guides/build/building/
- Wails v3 事件与绑定：https://wails.io/guides/events-reference/ 、https://v3.wails.io/contributing/binding-system/
- Go WebSocket 库：https://pkg.go.dev/github.com/coder/websocket
- Go 官方文档：https://go.dev/doc/

## 18. 最终设计原则

本项目最重要的资产是可验证、确定性、可恢复的规则引擎。任何视觉表现都不应改变真实结算；任何联机输入都应经同一套规则验证；任何未来角色技能都应通过明确事件钩子与结算帧扩展，而不是复制游戏流程。先交付完整、稳定、可测试的默认角色对局，再扩展角色、美术、联网和高级 AI。

## 附录 A · 随包美术资源（v1.0）

若本文件来自 `AdditionGame_StarterPack`，另请阅读 `docs/ART_GUIDE.md`。在 M3 阶段优先使用 `frontend/src/assets/asset-manifest.json` 所列本地资源；原第 8 节的 SVG 与占位图策略仍可作为回退。`art-reference/` 仅是视觉参考，其示意文字及角色名称不构成游戏规则。默认角色的四个头像只区分座位外观。美术缺失不得阻塞 M0—M2 的规则实现，也不得导致规则偏离。后续替换素材时保留语义 ID，更新清单与实际资源尺寸。
