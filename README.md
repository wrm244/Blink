<p align="center">
  <img src="docs/images/logo.png" width="112" alt="Blink 标志" />
</p>

<h1 align="center">Blink</h1>

<p align="center">
  <strong>常驻菜单栏的跨平台护眼提醒桌面应用</strong><br />
  每 20 分钟专注，望向 20 英尺（约 6 米）外的远处 20 秒。
</p>

<p align="center">
  简体中文 · <a href="./README.en.md">English</a> · <a href="https://wrm244.github.io/Blink/">项目主页</a>
</p>

<p align="center">
  <img src="docs/images/settings-zh.webp" width="760" alt="Blink 时间设置界面（深色主题）" />
</p>

Blink 是一款面向 macOS 与 Windows 的桌面应用。它不打扰你工作，只在合适的时候提前提醒、进入休息，并记录每天的专注与休息节奏。界面与提示均使用本地数据，不依赖在线账户。

## 功能

| 功能 | 说明 |
| --- | --- |
| 首次引导 | 首次启动先完成语言、外观与基础设置，点击「开始专注」后才开始计时 |
| 专注循环 | 专注、提前提醒、短休息、长休息依次推进；默认 20 分钟专注、20 秒短休息，每 4 次短休息后进入 5 分钟长休息 |
| 计时预设 | 内置 20-20-20、番茄法（25/5）、52/17 与自定义方案，所有时长均可单独调整 |
| 休息前提醒 | 进入休息前显示倒计时卡片，可推迟本次休息或等待自动进入 |
| 多显示器全屏遮罩 | 休息开始时为每个显示器创建沉浸式倒计时遮罩，覆盖 Dock 与菜单栏；结束后销毁窗口以释放内存 |
| 菜单栏状态与操作 | 菜单栏实时显示剩余时间，可立即休息、跳过、推迟、暂停/继续、重置周期、打开设置或退出 |
| 会议与媒体自动暂停 | macOS 上检测到任意应用正在使用麦克风或输出音频时自动暂停计时，结束后自动恢复，避免在会议或播放视频时被打断 |
| 空闲与睡眠感知 | 离开电脑超过阈值自动暂停；系统休眠唤醒后重置专注周期，不触发过期休息 |
| 工作时间表 | 可配置多个每日工作时段（例如上午、下午，中间留出午休），到点自动开始计时、离岗自动停止；支持跨午夜时段与旧版单时段自动迁移 |
| 统计与每日目标 | 按月汇总专注时长、休息时长、休息次数与活跃天数；提供日历热力图与每日专注目标进度环 |
| 快捷键 | 四个可自定义的全局快捷键，覆盖立即休息、跳过、推迟与打开设置 |
| 外观与语言 | 深色、浅色、跟随系统三种主题；简体中文与英文界面，托盘菜单同步本地化 |
| Windows 适配 | 支持 Windows 系统托盘、NSIS 安装包、登录启动，以及关闭窗口时的确认/后台/退出选项 |
| 本地数据 | 设置与统计仅保存在本机，不联网同步，也不需要账号 |

## 应用截图

### 休息前提醒

<p align="center">
  <img src="docs/images/notice-zh.webp" width="680" alt="休息前提醒卡片，显示距离休息还有 8 秒，可推迟" />
</p>

### 全屏休息

<p align="center">
  <img src="docs/images/break-zh.webp" width="760" alt="全屏休息遮罩，居中显示倒计时与护眼提示" />
</p>

### 自动暂停选项

<p align="center">
  <img src="docs/images/options-zh.webp" width="760" alt="Blink 选项设置界面，包含自动暂停会议与媒体播放" />
</p>

### 统计与每日目标

<p align="center">
  <img src="docs/images/stats-zh.webp" width="760" alt="Blink 统计界面，包含本月汇总、每日目标进度环与日历热力图" />
</p>

## 安装与运行

### 下载安装包

前往 [Releases](https://github.com/wrm244/Blink/releases) 下载最新构建：

- macOS：`Blink-<version>-arm64.dmg`（Apple Silicon）。若页面提供 `-amd64.dmg`，则为 Intel Mac 构建。
- Windows：`Blink-<version>-windows-amd64-setup.exe`（x64）或 `Blink-<version>-windows-arm64-setup.exe`（ARM64）。

首次打开说明：

- macOS 构建使用临时签名，并未经过 Apple Developer ID 公证。首次打开请在 Finder 中右键 Blink，选择「打开」并在弹窗中确认；之后可正常双击启动。
- Windows 安装包未做 Authenticode 签名，SmartScreen 可能提示「Windows 已保护你的电脑」，选择「更多信息」后点击「仍要运行」。

### 系统要求

- macOS 12 Monterey 或更高版本；已发布的 DMG 面向 Apple Silicon，Intel Mac 需要对应的 amd64 构建。
- Windows 10 或 Windows 11；支持 x64 与 ARM64。
- Windows 安装包会包含 WebView2 运行时安装引导。

### 从源码构建

需要 Go 1.27、Node.js 22、pnpm 12 与 [Wails v3 CLI](https://v3.wails.io)。前端依赖统一使用 pnpm，仓库锁文件为 `frontend/pnpm-lock.yaml`。

```bash
# 获取源码
git clone https://github.com/wrm244/Blink.git
cd Blink

# 安装前端依赖
cd frontend && pnpm install && cd ..

# 开发模式（Go + Vite 热重载，Vite 端口 9245）
wails3 dev -config ./build/config.yml

# 生产构建
wails3 build

# 打包
wails3 task package             # macOS .app / Windows 安装包
wails3 task darwin:dmg          # macOS DMG
wails3 task windows:package ARCH=amd64
```

### 测试与校验

```bash
# Go 单元测试（必须启用 -race，用于捕获并发状态机问题）
go test -race ./internal/...

# 前端类型检查与生产构建
cd frontend
pnpm exec vue-tsc --noEmit
pnpm run build

# Playwright 端到端测试、无障碍与视觉回归（首次需安装 Chromium）
pnpm exec playwright install chromium
pnpm run test:e2e
```

## 快捷键

| 操作 | macOS | Windows |
| --- | --- | --- |
| 立即开始休息 | `Cmd+Shift+B` | `Ctrl+Shift+B` |
| 跳过当前休息 | `Cmd+Shift+S` | `Ctrl+Shift+S` |
| 推迟休息 | `Cmd+Shift+P` | `Ctrl+Shift+P` |
| 打开设置 | `Cmd+Shift+,` | `Ctrl+Shift+,` |

快捷键可在设置面板中重新绑定，也可以清空以禁用。重复绑定会在保存前得到提示。

## 数据与隐私

- 设置文件：`~/Library/Application Support/Blink/settings.json`（macOS）、`%AppData%\Blink\settings.json`（Windows）。
- 统计数据：与设置文件同目录的 `stats.json`，后台批量写入，退出时强制刷盘。
- 所有数据仅保存在本机；应用不包含账户系统、埋点或远程同步。
- 休息屏会尝试加载每日一句与壁纸；请求失败时自动回退到本地渐变背景。

## 技术栈

| 层 | 技术 |
| --- | --- |
| 桌面框架 | Wails v3 |
| 后端 | Go，CGo 调用 macOS 平台 API |
| 前端 | Vue 3、TypeScript、Vite |
| 样式 | Tailwind CSS v4，Slate 单色设计体系 |
| 国际化 | vue-i18n（zh-CN / en） |
| 测试 | Go testing（`-race`）、Playwright、axe-core、视觉回归快照 |
| 文档站点 | 纯静态 HTML / CSS / JavaScript，部署在 GitHub Pages |

## 架构概览

```text
.
├── main.go                     # 入口：嵌入前端资源、装配引擎/管理器/托盘/服务
├── internal/
│   ├── atomicfile/             # 原子文件写入
│   ├── breakengine/            # 状态机、窗口协调循环、休息控制、空闲与休眠处理
│   ├── config/                 # Settings 结构体、默认值补全与 JSON 持久化
│   ├── nav/                    # 待打开设置标签页的一次性导航邮箱
│   ├── platform/               # 平台能力：空闲时间、音频活动检测、提示音、Dock 激活、登录启动、语言
│   ├── prefs/                  # 设置窗口生命周期与关闭确认状态机
│   ├── service/                # BreakService：暴露给前端的 Wails Service
│   ├── shortcuts/              # 全局快捷键注册与串行重绑
│   ├── stats/                  # 每日统计存储与批量落盘
│   └── tray/                   # 托盘菜单、倒计时标题、平台差异实现
├── frontend/
│   ├── src/views/              # Settings / BreakOverlay / PreBreakNotice
│   ├── src/components/         # 玻璃拟态基础组件与各设置标签页
│   ├── src/composables/        # 设置保存、主题、计时配置、休息屏逻辑
│   ├── src/locales/            # 中英文语言包
│   ├── bindings/               # Wails 生成的 TypeScript 绑定（勿手工修改）
│   └── e2e/                    # Wails 模拟运行时、E2E、axe 与视觉回归测试
├── site/                       # GitHub Pages 项目主页
└── docs/images/                # README 使用的应用截图
```

核心设计约束与并发说明见 [AGENTS.md](./AGENTS.md)。要点包括：窗口 API 只在独立协程中调用，避免主线程阻塞；状态机通过容量为 1 的通道发布期望窗口状态；引擎锁内不调用 Wails 窗口 API。

## 参与贡献

欢迎提交 Issue 与 Pull Request。修改前请先阅读 [AGENTS.md](./AGENTS.md)，并确保：

- Go 测试通过：`go test -race ./internal/...`
- 前端类型检查与构建通过：`pnpm exec vue-tsc --noEmit`、`pnpm run build`
- 交互或界面变更后运行 `pnpm run test:e2e`；只有确认界面改动符合预期时才更新视觉基线

## 路线图

- [x] macOS 与 Windows 桌面构建
- [x] 多显示器全屏休息遮罩
- [x] 会议与媒体播放自动暂停（macOS）
- [x] 统计面板、日历热力图与每日专注目标
- [x] Windows 托盘、安装包、登录启动与关闭确认选项
- [x] Playwright 端到端测试、axe 无障碍检查与视觉回归快照
- [ ] Apple Developer ID 签名与公证
- [ ] Windows Authenticode 代码签名
- [ ] 官方 Linux 打包与发布

## 许可证

[MIT](./LICENSE)

© 2026 Blink
