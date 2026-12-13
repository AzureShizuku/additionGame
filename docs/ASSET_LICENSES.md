# 加法游戏 · 素材授权与来源清单（ASSET_LICENSES）

> 更新日期：2026-12-13  
> 本项目本地离线运行，不从外部网络加载任何图片、音频或字体资源。

## 1. 图像素材（`frontend/src/assets/`）

- **来源**：随 `AdditionGame_StarterPack` 提供的 35 张本地 WebP 原型资源（清单见 `frontend/src/assets/asset-manifest.json`）：
  - `backgrounds/battle-board.webp`（1672×941，独立生成桌面背景）
  - `cards/digit-0.webp` ~ `digit-9.webp`（10 张，概念图裁切）
  - `icons/effects/single_*.webp`（7 张，0/4/5/6/7/8/9）
  - `icons/effects/combo_*.webp`（6 张，1/1、4/4、5/5、5/8、6/8、0/0；其余 8 个组合按清单使用临时复用映射并在 UI 明确标注）
  - `avatars/default-01.webp` ~ `default-04.webp`（4 张，默认角色外观头像）
  - `icons/status/*.webp`（6 张，体力、普通盾、额外盾、酒、濒死、死亡）
  - `branding/logo.webp`（1 张，标题图）
- **使用说明**：来自本项目启动包内置原型素材，未引用第三方商业游戏立绘；正式对外商业发布前建议替换为具备完整商业授权的独立高清透明图层（详见 `docs/ART_GUIDE.md` 第 6 节）。

## 2. 视觉参考图（`art-reference/`）

- `ui-concept-01.jpg`、`ui-concept-02.jpg`、`sprite-preview.jpg`：仅用于开发期布局与风格参考，未打包进运行时客户端产物。

## 3. 音频与字体

- **音频**：`frontend/src/services/sound.ts` 使用浏览器内置 Web Audio API 实时程序化合成桌游音效，无第三方外部音频文件。
- **字体**：系统内置 UI 字体栈（Segoe UI / PingFang SC / Microsoft YaHei）及 Wails React 模板附带的 `frontend/Inter Font License.txt`（SIL Open Font License 1.1）。
