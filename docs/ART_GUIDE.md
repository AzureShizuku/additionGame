# 加法游戏 · 美术资源与 UI 实施规范 v1.0

## 1. 定位

深海蓝、青铜金、轻奇幻桌游风格，兼容动漫风头像与机械/武器效果图标。优先信息可读性与棋盘交互，不以管理后台式多卡片布局为目标。资源由本次 AI 图像生成和裁切产生，未引用指定商业游戏素材；发布前仍需人工审查视觉瑕疵、第三方相似性与适用的使用条件。

## 2. 文件约定

所有运行时图像位于 `frontend/src/assets/`，使用 WebP；清单 `asset-manifest.json` 记录真实尺寸、来源、透明通道状态与效果映射。`art-reference/ui-concept-01.jpg`、`ui-concept-02.jpg` 用于风格参考；`sprite-preview.jpg` 为真实切片预览。概念图上的文字、规则说明及角色称谓可能不正确，不得据此新增规则、角色、按钮行为或资源。不得将整张概念图作为可操作界面。

| 路径 | 用途 | 数量 |
|---|---|---:|
| backgrounds/battle-board.webp | 战斗桌面（1672×941） | 1 |
| cards/digit-0.webp ～ digit-9.webp | 计数器数字牌 | 10 |
| icons/effects/single_*.webp | 0、4、5、6、7、8、9 | 7 |
| icons/effects/combo_*.webp | 1/1、4/4、5/5、5/8、6/8、0/0 | 6 |
| avatars/default-01.webp ～ default-04.webp | 默认角色的座位外观 | 4 |
| icons/status/*.webp | 体力、普通盾、额外盾、酒、濒死、死亡 | 6 |
| branding/logo.webp | 标题图 | 1 |

图标使用实际尺寸附近显示，不要强制拉伸至高清全屏。多数图标有原概念图的暗色底和边框，不是透明 PNG；使用 `object-fit: contain` 保持比例。头像为同一默认角色的纯外观选择，不表示拥有不同技能。计数器必须以 Go 快照提供的实际数字为准，图像只是表现。数字 1、2、3 本身没有基础单点效果，不得因为其卡牌有颜色而添加效果。

## 3. 设计令牌

推荐 CSS 变量：背景 #111827；桌面 #132F3B；面板 #1E293B；边框 #334155；金色强调 #E5BE78；正文 #E5E7EB；次要正文 #94A3B8；伤害 #F87171；回复 #4ADE80；护盾 #60A5FA。参考 `frontend/src/assets/theme.css`，可移入实际样式目录。间距基线 8px；窗口 1280×800，最小 1024×640；主要计数器点击区至少 44×44px。

对局布局：中心为战斗区、运算预览与技能效果；当前玩家位于下方，其他玩家围绕桌面；回合及阶段在顶部，事件日志位于侧边。2/3/4 人布局必须自适应。背景应位于非交互层，使用 cover 或 contain 配合底色；不要让装饰边框遮挡玩家信息。当前玩家使用金色描边；合法目标使用描边+文字；非法目标不得仅靠颜色区分。护盾与酒保持独立点击目标，额外护盾只显示数量，不允许攻击选择。濒死救援弹窗优先级高于普通攻击交互，完全遵循权威 PendingAction。

## 4. React/Vite 素材接入

示例（放在 `frontend/src/assets/registry.ts`；具体类型与 Go 生成绑定以实际工程为准）：

```ts
import manifest from './asset-manifest.json';
const urls = import.meta.glob<string>('./**/*.webp', {
  eager: true, query: '?url', import: 'default',
});
const catalog = manifest.assets as Record<string, { path: string }>;
const effects = manifest.effects as Record<string, { asset: string; placeholder: boolean }>;
export function assetUrl(key: string): string | undefined {
  const item = catalog[key];
  return item ? urls[`./${item.path}`] : undefined;
}
export function effectArt(effectId: string) {
  const item = effects[effectId];
  return { url: item && assetUrl(item.asset), placeholder: !item || item.placeholder };
}
```

若 Go 的真实 EffectID 命名与清单不同，在前端集中建立显示映射，不改变领域 ID。组合键采用较小数字在前的规范顺序。使用 `assetUrl('digit_' + counter.value)` 显示计数器，并通过 aria-label 提供真实数字。正式效果名称及说明来自规则配置，不来自图片。组合临时图标只表达大类，始终显示真实组合数字与名称；不可让复用图标造成玩家误判。

## 5. 动效

本包不包含独立特效动画序列及音频。使用 Motion + CSS + SVG 实现：碰触连线 150–250ms，数字翻转 150–250ms，伤害/恢复浮字 250–400ms，护盾闪光与破碎可用 CSS/SVG；支持减少动效。不允许动画完成事件成为规则推进的必要条件；权威事件按序播放，重连时可跳过历史动画。音效后续提供独立文件后接入。

## 6. 后续美术升级

- 替换概念图裁切的数字、图标及头像为真正独立的高清图层，优先 256×256 透明图标和 512×512 头像。
- 为 8 个暂用映射的组合效果生成专属图标：念力、疯狂乱抓、金牛撞击、奥迪双钻、双枪沙鹰、刺刀AK、机枪、榴弹。
- 正式角色定义确定后才绘制对应角色立绘及技能图标。
- 资源升级保持清单中的语义 key 和 effect ID 映射不变，可更新路径和尺寸。

## 7. 验收

离线可正常加载全部图像；无素材时显示数字/文字或 SVG 回退；图片不拦截合法目标输入；头像无规则属性；每一种效果均能显示正确名字、数字和状态；不存在因复用临时图标而改变攻击、伤害、资源或濒死流程的情况。构建后实测 Wails WebView 打包资源及缩放表现。本包尚未进行实际客户端集成验证。
