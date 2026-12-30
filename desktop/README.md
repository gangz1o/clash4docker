# Glash Desktop (`mygo`)

独立的跨平台 Glash 桌面客户端子模块（基于 [`egoist/mygo`](https://github.com/egoist/mygo) 纯 Go 无 CGO 桌面框架），支持 **macOS / Windows / Linux** 三端，直接复用主仓控制面与前端，所有打包产物均**内置对应平台的 Mihomo 内核**，安装即用无需额外下载。

## 三端原生体验规范

| 平台 | 主窗口原生外壳 | 快捷托盘控制中心（纯 Go GPU 渲染） | 系统代理接管 | 官方安装包格式 |
| --- | --- | --- | --- | --- |
| **macOS** | `TitleBarHiddenInset` 红黄绿交通灯嵌进左侧栏 + SF Pro + 无滚动条 | 左键弹出原生 `NSPopover` 磨砂浮窗（Metal 渲染）+ 菜单栏实时网速；右键原生菜单 | `networksetup` | `Glash.app` + `.dmg` |
| **Windows 11/10** | `TitleBarHidden` + 隐藏传统菜单栏 + `--mygo-titlebar-inset-right` 避让右上角 `— □ ×` + Segoe UI Variable | 左键在任务栏上方弹出 Mica 毛玻璃 Fluent 浮窗（D3D11 渲染）；右键原生菜单 | Win32 注册表 + `wininet.dll` 实时刷新 | NSIS 安装包 `glash-setup-*-amd64.exe` + 绿色便携 `.zip` |
| **Linux (GTK4)** | `TitleBarHidden` + 隐藏传统菜单栏 + `--mygo-titlebar-inset-left/right` 自动适配左右窗口按钮 + Adwaita 字体 | 原生 Vulkan/Adwaita 浮窗（托盘菜单置顶入口 + KDE 单击直达） | GNOME (`gsettings`) + KDE (`kwriteconfig6/5` + D-Bus) | `.deb` + `.rpm` + `.AppImage` + `.tar.gz` (`install.sh`) |

## 通用桌面偏好设置（`⌘,` / `Ctrl+,` 随时打开原生 GPU 设置窗）

所有设置持久化在各平台用户目录下的 `desktop-settings.json` 中，支持即时生效：

- **启动与窗口**：开机自动启动、静默启动到托盘、关闭窗口缩小到托盘（关闭则直接退出）、主窗口始终置顶、macOS 隐藏 Dock 图标
- **系统代理与网络**：启动内核后自动开启系统代理、退出时自动关闭系统代理、自定义系统代理绕过列表（Bypass，支持保存后热生效）
- **外观与全局快捷键**：外观主题（跟随系统 / 浅色 / 深色）、macOS 菜单栏实时网速、全局快捷键一键开关系统代理（`⌘⇧P` / `Ctrl+Shift+P`）与唤出/隐藏控制台（`⌘⇧G` / `Ctrl+Shift+G`）

## 一键构建安装包

```bash
# 仅构建当前系统
./desktop/build.sh

# 一键交叉打包 macOS + Linux + Windows 三端全部安装包
./desktop/build.sh all

# 或指定目标平台组合
./desktop/build.sh linux/amd64,windows/amd64
```

常用环境变量：

```bash
# 内置 Smart 内核（默认 official v1.19.33）
MIHOMO_VARIANT=smart ./desktop/build.sh all

# 指定官方内核版本
MIHOMO_VERSION=v1.19.33 ./desktop/build.sh all
```

> 首次打包会下载各平台 Mihomo 内核并缓存在 `desktop/.cache/`（已 gitignore），后续重复打包秒完成。

## macOS 正式分发签名与 Apple 公证（避免「移到废纸篓」）

1. 在本机钥匙串导入你的 **`Developer ID Application`** 证书（`.p12` 双击导入，或在 Xcode → Settings → Accounts → Manage Certificates 中创建）。
2. 首次配置一次 `notarytool` 钥匙串凭证（本机已配置为 `glash-notary`）：
   ```bash
   xcrun notarytool store-credentials "glash-notary" \
     --key /path/to/AuthKey_XXXXXX.p8 \
     --key-id XXXXXX \
     --issuer XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX
   ```
3. 直接运行打包脚本，脚本会自动检测 `Developer ID Application` 证书，依次完成 **内置 Mihomo 签名 → `Glash.app` / `.dmg` 签名 → Apple 公证 → `stapler` 票据装订 → `spctl` 校验**：
   ```bash
   ./desktop/build.sh darwin/arm64
   ```

## 开发模式直接运行（要求 Go 1.27+）

```bash
cd desktop
go run . --devtools
```

## 默认数据目录

- **macOS**：`~/Library/Application Support/Glash/`
- **Windows**：`%AppData%\Glash\`
- **Linux**：`~/.config/Glash/`
