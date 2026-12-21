<p align="center">
  <img src="assets/appicon.png" width="112" height="112" alt="ReMemos Logo" />
</p>

<h1 align="center">ReMemos</h1>

<p align="center">
  为自托管 <strong>Memos (26.10+)</strong> 打造的原生跨平台桌面客户端，支持 macOS 与 Windows。
</p>

## 为什么做 ReMemos

Memos 网页端足够好用，但在桌面上长期挂一个浏览器标签页或 Electron 套壳既占内存，又缺少全局随手记、系统托盘和离线浏览体验。ReMemos 使用纯 Go 原生渲染，界面延续 Memos 暖纸石色与低对比深色风格，开机常驻轻量省心。

## 主要功能

- **多视图浏览**：时间线支持单列 / 2 列 / 3 列、全宽显示与排序切换；内置全屏月历视图和独立附件库。
- **随手记录与聚焦写作**：全局快捷键呼出悬浮「快速记录」窗口；主窗口支持居中聚焦写作、实时 Markdown 预览，双击任意笔记卡片即可直接编辑。
- **快速检索**：`Cmd/Ctrl + K` 呼出居中悬浮搜索面板，支持关键词与 `#多级/标签` 组合筛选。
- **离线缓存与内置灯箱**：本地持久化缓存笔记与图片缩略图，断网可浏览；点击图片直接在应用内全屏查看。
- **系统集成与自动更新**：完整的原生菜单栏、系统托盘与 macOS Dock 菜单，支持启动时自动检查新版本。

## 快速上手

1. 前往本仓库的 **Releases** 页面下载对应平台压缩包：
   - **macOS (Apple Silicon / Intel)**：解压后将 `ReMemos.app` 拖入「应用程序」文件夹。
   - **Windows (x64)**：解压后直接运行 `ReMemos.exe`。
2. 在你的 Memos 网页端进入 **设置 → 我的账号 → 访问令牌**，创建一个 Personal Access Token（PAT）。
3. 首次启动 ReMemos 后填入服务器地址与访问令牌，点击 **保存并同步** 即可使用。

## 常用快捷键

| 快捷键 | 功能 |
| --- | --- |
| `Cmd/Ctrl + Shift + M` | 全局呼出 / 隐藏快速记录悬浮窗（可在设置中修改） |
| `Cmd/Ctrl + K` / `F` | 打开居中悬浮搜索面板 |
| `Cmd/Ctrl + Shift + F` | 切换聚焦写作模式 |
| `Cmd/Ctrl + P` | 切换实时 Markdown 预览 |
| `Cmd/Ctrl + R` | 立即同步 |
| `Cmd/Ctrl + 1 / 2 / 3 / ,` | 切换时间线 / 月历 / 附件库 / 偏好设置 |
| 双击笔记卡片 | 直接进入行内编辑 |
| `Esc` | 关闭灯箱 / 搜索面板 / 聚焦模式 / 取消编辑 |

## 从源码构建

需要 Go 1.24+：

```bash
git clone <repo-url>
cd rememos
go run -mod=vendor .
```
