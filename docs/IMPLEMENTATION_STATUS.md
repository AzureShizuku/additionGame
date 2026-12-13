# 加法游戏 · 实施状态与最终验收报告（IMPLEMENTATION_STATUS）

> 更新日期：2026-12-13  
> 里程碑状态：**M0 ✅ · M1 ✅ · M2 ✅ · M3 ✅ · M4 ✅ · M5 ✅（全路线已完成）**  
> 设计基线：[docs/AdditionGame_Design.md](AdditionGame_Design.md)  
> 临时规则登记：[docs/RULE_DECISIONS.md](RULE_DECISIONS.md)  
> 素材授权清单：[docs/ASSET_LICENSES.md](ASSET_LICENSES.md)

## 1. 环境与锁定依赖

| 项目 | 实测版本 / 路径 |
|---|---|
| OS | Windows 11 家庭版 中文版 (Build 26200, amd64) |
| Go | `go1.26.1 windows/amd64` (`C:\Repositories\大论文\.local\tools\go\bin`) |
| Wails CLI | `v3.0.0` (`wails3 doctor` 无阻塞问题) |
| WebView2 Runtime | `158.0.4370.61` (`Go WebView2Loader = true`) |
| Node / npm | `v22.11.0` / `10.9.0` |
| 前端技术栈 | React `^18.2.0` + TypeScript `^5.2.2` (`strict` + `noImplicitAny`) + Vite `6.4.6` + Vitest `3.2.7` + Zustand + Motion |
| Go 核心依赖 | `github.com/wailsapp/wails/v3 v3.0.0`、`github.com/coder/websocket v1.8.14`、`modernc.org/sqlite v1.44.3`（纯 Go，无需 C 工具链） |
| 锁文件 | `go.sum`、`frontend/package-lock.json` |

## 2. M0—M5 全阶段交付清单

- **M0 工程初始化**：Wails v3.0.0 React TS 工程初始化、35 张本地 WebP 素材索引与 Vitest 校验、[docs/RULE_DECISIONS.md](RULE_DECISIONS.md)（A01—A17 `ASSUMPTION` 集中登记）。
- **M1 核心模型 & M2 完整结算**（纯 Go `internal/game/`，零 UI/网络/Wails 依赖）：
  - 确定性 `GameState`、SplitMix64 `RNGState`、规范哈希 `CanonicalHash()`、事务回滚 `Apply`、提交边界 `ValidateInvariants()`。
  - 全部 7 单点与 14 组合、显式可序列化结算栈（`EFFECT/DAMAGE_BATCH/DAMAGE/RESCUE/DEATH`）、钩子交换（A06）、多目标普通盾优先（A09）、本体护盾吸收顺序（A10）、濒死一圈救援与连续饮酒（A11）、即时胜负/平局（A12）、中断快照恢复（T39）、**T01—T42 / T44—T45** 全矩阵及 `70,588` 次 Fuzz 验证。
- **M3 本地可玩**：
  - `internal/session/local.go`（热座路由、`(actorId, commandId)` 幂等）+ `internal/desktop/service.go`（Wails v3 `GameService` + 真实生成 TS bindings）。
  - 商业卡牌桌游风格 React 界面（Home / LocalSetup / Battle / Result / Rules / Settings），35 张本地 WebP 素材离线打包，独立本体/普通盾/酒点击热区，最高优先级不可关闭濒死救援弹窗。
- **M4 好友联机与扩展**：
  - `internal/game/skill.go` 确定性技能钩子与开发测试技能验证（T43，未发布正式角色技能）。
  - `internal/bot` 启发式人机 AI（`Easy`/`Normal` + 超时兜底）与 `cmd/sim` 批量平衡仿真工具；本地对局支持任意座位切换真人/AI。
  - `internal/protocol` + `internal/room`（单房间单 goroutine Room Actor、有界队列、超时定时器、高熵 Bearer 鉴权）+ `internal/transport`（HTTP/WS）+ `cmd/server` 独立联机服务端；`internal/session/remote.go`（Go WS 客户端指数退避重连）+ 前端 `LobbyScene.tsx` 联机大厅。
- **M5 发布完善**：
  - [internal/storage/sqlite.go](../internal/storage/sqlite.go) & [sqlite_test.go](../internal/storage/sqlite_test.go)：纯 Go SQLite（WAL + 外键 + `busy_timeout` + 自动迁移），单事务原子写入对局/命令/事件/快照与状态哈希，损坏文件与篡改哈希检测（I09）。
  - [internal/replay/replay.go](../internal/replay/replay.go) & [replay_test.go](../internal/replay/replay_test.go)：确定性命令重演与逐帧规范状态哈希校验，规则版本不匹配时安全回退只读事件日志。
  - [internal/desktop/replay_service.go](../internal/desktop/replay_service.go) & [ReplayScene.tsx](../frontend/src/scenes/ReplayScene.tsx)：独立 Wails v3 `ReplayService` 与历史对局回放界面（自动播放/暂停/单步/滑块跳转/哈希校验徽章）。
  - [frontend/src/services/sound.ts](../frontend/src/services/sound.ts)：零外部文件依赖的 Web Audio API 程序化桌游音效（受静音与音量设置控制）。
  - [docs/ASSET_LICENSES.md](ASSET_LICENSES.md)：完整素材来源与授权记录。

## 3. 最终实测与构建结果

| 验证项 | 结果 | 关键输出 |
|---|---|---|
| `go test -cover ./internal/...` | **PASS** | `internal/game`: `84.9%`（T01—T45）；`internal/replay`: `85.7%`；`internal/transport`: `75.8%`（I01—I07）；`internal/bot`: `75.4%`；`internal/storage`: `49.1%`（I09）；`internal/session` & `internal/desktop`: PASS |
| `go test -fuzz=FuzzRandomLegalMatches -fuzztime=3s ./internal/game/...` | **PASS** | `70,588` 次随机合法对局模糊测试，0 panic / 0 不变量违背 |
| `go vet ./...` | **PASS** | 0 错误 / 0 警告 |
| `frontend: npm run typecheck` | **PASS** | `tsc --noEmit` 0 错误 |
| `frontend: npm run test -- --run` | **PASS** | Vitest `3.2.7`：2 文件 5/5 通过（35 张 WebP 素材索引 + `gameStore` I08 去重/重同步 + `uiStore` 分配约束） |
| `frontend: npm run build` | **PASS** | Vite `6.4.6` 生产构建成功（`695ms`，离线嵌入全部 35 张 WebP） |
| 桌面客户端构建 (`wails3 build`) | **PASS** | `bin/additiongame.exe`（Windows x64 可执行文件） |
| 联机服务端构建 (`go build ./cmd/server`) | **PASS** | `bin/addition-server.exe` |
| 平衡仿真构建 (`go build ./cmd/sim`) | **PASS** | `bin/addition-sim.exe` |

## 4. 已知说明与手工验证建议

- **规则偏差**：无。所有首版临时规则（A01—A17）均集中配置于 `DefaultRuleConfig()` 并在 `docs/RULE_DECISIONS.md` 标明 `ASSUMPTION`，未擅自添加正式角色技能。
- **Windows 安装包工具**：`wails3 doctor` 显示本机未安装可选打包工具 NSIS / MSIX（`MakeAppx.exe` / `SignTool.exe`），当前已交付可直接双击运行的便携版单文件桌面可执行程序 `bin/additiongame.exe` 与独立联机服务端 `bin/addition-server.exe`；如需制作 `.exe` 安装向导，安装 NSIS 后运行 `wails3 package` 即可。
- **建议本地手工验证**：
  1. 双击或命令行运行 `.\bin\additiongame.exe`，测试 2—4 人本地热座 / 人机对战，结束后在主页进入【历史回放】查看自动保存的 SQLite 回放与哈希校验。
  2. 运行 `.\bin\addition-server.exe --listen 127.0.0.1:8080`，启动两个 `additiongame.exe` 实例通过【好友联机房间】创建/加入房间并完成一局联机对战。
