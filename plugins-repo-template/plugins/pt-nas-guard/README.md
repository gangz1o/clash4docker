# PT / BT 防偷跑与影音 NAS 护航

零网络权限纯编译插件，专为 NAS / 软路由用户解决 **BT/PT 下载偷跑机场流量**、**PT 站因多 IP 汇报封号** 与 **TMDB / Emby / Plex 海报墙加载缓慢** 三大痛点。

## 核心能力
- **下载机 IP 整机直连**：填写纯下载机的局域网 IP 后自动补全 `/32` 或 `/128`，生成不含 `no-resolve` 的 `SRC-IP-CIDR` 直连规则。
- **BT / PT 端口与进程直连**：自动直连监听端口（双向 `SRC-PORT` / `DST-PORT`）、qBittorrent / Transmission / Aria2 / Deluge 等常见下载进程及 `Loyalsoldier/applications` 规则集。
- **PT 网页代理与 Tracker 直连分离**：填写需代理访问网页的 PT 域名时，自动优先插入 `tracker.<域名>` 强制直连，避免汇报异常。
- **影音与刮削独立分流**：一键挂载 `Emby` 规则集及 `TMDB` / `TVDB` / `Plex` / `Fanart` / 字幕站域名，未指定策略组时自动创建「🎬 影音与刮削」策略组。

## 使用建议
1. 若下载机与 Emby / Plex 位于同一台 NAS，**请留空「纯下载机局域网 IP」**，改用「BT / PT 监听端口」和「下载进程直连」以实现精确分流。
2. 如同时启用了 `region-auto-routing` 插件，请在已安装插件列表中将本插件排在其**下方**，避免规则被重建覆盖。
3. 本插件不申请任何网络或存储权限，严格在编译期离线运行，可在低内存路由器上放心开启。
