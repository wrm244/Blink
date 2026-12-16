# Blink 前端

Blink 的界面层：Vue 3 + TypeScript + Vite + Tailwind CSS v4，运行在 Wails v3 的 WebView 中。后端说明、整体架构与并发约束见仓库根目录的 [AGENTS.md](../AGENTS.md)。

## 开发

依赖统一使用 **pnpm**（锁文件为 `pnpm-lock.yaml`，不要切换包管理器或手改锁文件）。

```bash
pnpm install

# 单独启动前端开发服务器（通常由根目录的 wails3 dev 驱动，端口 9245）
pnpm dev

# 类型检查 / 生产构建（build 内部已包含 vue-tsc）
pnpm exec vue-tsc --noEmit
pnpm run build
```

## 视图与状态

- 每个窗口以 hash 选择视图，`src/App.vue` 在 setup 阶段同步读取一次：
  - 默认（`#settings`）→ `src/views/Settings.vue`
  - `#break` → `src/views/BreakOverlay.vue`（全屏休息遮罩）
  - `#notice` → `src/views/PreBreakNotice.vue`（休息前提醒卡片）
- Go 引擎通过 `blink:tick` 事件推送状态；`blink:nav` / `blink:close-request` 分别触发标签页切换与 Windows 关闭确认。
- 与后端的交互统一经过 `@bindings/blink/internal/service`。绑定调用返回 Promise，即发即忘的调用需自行 `.catch` 记录错误，避免 unhandled rejection。
- `src/composables/` 存放设置持久化（`useEngineState`）、主题、统计与休息屏逻辑；异步加载使用版本号/`disposed` 守卫，防止卸载后更新或旧响应覆盖新 tick。

## 生成的绑定

`frontend/bindings/` 由 Wails 根据 Go 服务生成，**不要手工修改**。修改 `internal/service` 等 Go 侧签名后从仓库根目录重新生成并提交：

```bash
wails3 generate bindings -ts -i
```

服务绑定路径与 Go import 路径对应（`blink/internal/service` → `frontend/bindings/blink/internal/service/`）。

## 端到端测试

Playwright 测试启动 Vite（端口 9246，固定视口/语言/深色模式/减少动效），通过 `e2e/wails.ts` 中的内存 Wails 模拟运行时拦截 `POST /wails/runtime`，无需启动 Go 后端。

```bash
pnpm exec playwright install chromium   # 首次运行前
pnpm run test:e2e
```

- 覆盖引导（`onboarding.spec.ts`）、统计与日历（`stats.spec.ts`）、托盘导航/保存/关闭确认（`tray-close.spec.ts`）以及视觉回归（`visual.spec.ts`）。
- `e2e/axe.ts` 对主要界面和弹窗执行 axe-core（WCAG 2.0/2.1/2.2 A/AA）无障碍检查。
- 视觉基线位于 `e2e/__screenshots__/`。仅在界面改动确属预期时用 `pnpm run test:e2e:update` 更新，并在变更中说明。
- 生成的报告目录 `test-results/` 与 `playwright-report/` 已被忽略，不要手工编辑。

## 设计约定

- 样式使用 Tailwind CSS v4 与自定义 Slate 单色设计体系，组件原语位于 `src/components/`（`GlassPanel`、`GButton`、`GSlider`、`GToggle`、`GSegmented`、`GTimeField`）。
- 文本使用 `vue-i18n`（`src/locales/zh-CN.ts`、`en.ts`）；主题与语言偏好缓存在 `localStorage`（`pm:theme`、`pm:locale`），设置加载后再以真实配置校准。
- 交互控件需支持键盘操作（例如 `GTimeField` 步进按钮的 Enter/Space 与方向键漫游），并保持与既有视觉基线一致。
