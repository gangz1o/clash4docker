# Glash Android

独立的 Glash Android 完整代理客户端子模块，直接复用主仓库的 `internal/app`、`internal/api` 与 `web` 前端，**不修改主仓任何代码和根目录 `go.mod`**。

## 架构概览

- **原生控制层（Kotlin）**：`MainActivity`（顶部精简 VPN 控制条 + 全屏 WebView）+ `GlashVpnService`（Android `VpnService` + 前台实时速率通知）+ `GlashTileService`（下拉快捷开关磁贴）+ `AppBypassDialog`（分应用代理白/黑名单）。
- **内置 Go 控制面（`libglashd.so`）**：通过 Android NDK 编译（`CGO_ENABLED=1 GOOS=android`，直接走 Bionic 系统 DNS），内嵌整套 Glash 控制面、`web/dist` 前端以及基于 `gVisor` 的完整 IPv4/IPv6 TUN 协议栈。
- **内置 Mihomo 内核（`libmihomo.so`）**：打包官方 Android 预编译 Mihomo 二进制到 `jniLibs/<abi>/`，开启 `extractNativeLibs="true"` 满足 Android 10+ W^X 策略。
- **无掉线 VPN 桥接**：
  - `GlashVpnService` 将 App 自身 UID 排除出 VPN（`addDisallowedApplication`），确保 `libglashd.so` 与 `libmihomo.so` 出站直连物理网卡、**零回环**。
  - 通过 Unix Socket (`SCM_RIGHTS`) 将 `tunFd` 传入 `libglashd.so` 内的 gVisor 协议栈：
    - **TCP / UDP 53（DNS）** 直接劫持到 Mihomo 本地 DNS（`127.0.0.1:1053`，保留 Fake-IP 与全部域名规则）。
    - **其余 TCP / UDP（含 QUIC）** 分别经 SOCKS5 `CONNECT` 与 `UDP ASSOCIATE` 转发到 Mihomo 动态监听端口。
  - 面板内切换订阅、修改规则或重启 Mihomo 时，**Android 系统 VPN 始终保持在线不断连**。

## 一键构建 APK

要求：Go 1.24+、JDK 17、Android SDK + NDK（设置 `ANDROID_HOME`，macOS 默认自动识别 `~/Library/Android/sdk`）。

```bash
# 默认构建 arm64-v8a release APK（内置前端 + 官方 Mihomo 内核）
./android/build.sh

# 构建完成后自动 adb 安装到已连接的手机/模拟器并启动
INSTALL=1 ./android/build.sh
```

常用环境变量：

```bash
# 同时打包 arm64-v8a + armeabi-v7a（或 x86_64 模拟器）
ABIS="arm64-v8a,armeabi-v7a" ./android/build.sh

# 打包调试版 APK
BUILD_TYPE=debug ./android/build.sh

# 内置离线 GeoData（geoip.metadb / geosite.dat / country.mmdb / ASN.mmdb）
BUNDLE_GEODATA=1 ./android/build.sh

# 指定 Mihomo 官方版本或 Smart 内核
MIHOMO_VERSION=v1.19.33 ./android/build.sh
MIHOMO_VARIANT=smart ./android/build.sh
```

输出路径：`android/dist/Glash-<version>-<abi>-<type>.apk`

## 运行 Go 守护进程单元测试

```bash
cd android/go-daemon
go test -v -race ./...
```

## 默认数据目录（手机端）

- 应用私有目录：`/data/data/dev.glash.android/files/`
  - 配置与订阅：`config/`
  - GeoData：`geodata/`
  - TUN IPC Socket：`glash-tun.sock`
