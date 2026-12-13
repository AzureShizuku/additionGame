# 加法游戏（Addition Game）

技术栈：**Wails v3.0.0 + Go 1.26.1 + React 18 + TypeScript (strict) + Vite 6 + Vitest 3**。

- 技术设计基线：[docs/AdditionGame_Design.md](docs/AdditionGame_Design.md)
- 美术与 UI 规范：[docs/ART_GUIDE.md](docs/ART_GUIDE.md)
- 临时规则决策（A01—A17）：[docs/RULE_DECISIONS.md](docs/RULE_DECISIONS.md)
- 阶段实施状态与测试记录：[docs/IMPLEMENTATION_STATUS.md](docs/IMPLEMENTATION_STATUS.md)

## 开发环境（Windows PowerShell）

已验证环境：
- Go `1.26.1` (`windows/amd64`)
- Wails CLI `v3.0.0`
- Node `v22.11.0` / npm `10.9.0`
- Microsoft Edge WebView2 Runtime `158.0.4370.61`

## 常用命令（Windows PowerShell）

```powershell
# 运行纯 Go 规则核心单元测试与覆盖率
go test -v -cover ./...

# Go 静态检查
go vet ./...

# 前端类型检查、单元测试与生产构建
Push-Location frontend
npm run typecheck
npm run test -- --run
npm run build
Pop-Location

# Wails v3 桌面开发模式 / 生产构建
wails3 dev
wails3 build

# 构建并启动独立联机服务器（局域网可改为 --listen 0.0.0.0:8080，注意放行防火墙）
go build -o bin/addition-server.exe ./cmd/server
.\bin\addition-server.exe --listen 127.0.0.1:8080

# 运行 AI 平衡性批量仿真
go run ./cmd/sim --matches 100 --players 2 --difficulty normal
```

## 美术资源说明

- `frontend/src/assets/` 包含 35 张本地 WebP 原型素材（背景、10 张数字牌、7 张单点图标、6 张组合图标、4 张默认角色座位头像、6 张状态图标、1 张标题图），由 `asset-manifest.json` 与 `registry.ts` 统一索引。
- `art-reference/` 仅作布局与视觉风格参考，不作为运行时界面或游戏规则依据。
