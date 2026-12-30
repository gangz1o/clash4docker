import type { WebDAVProviderPreset } from '@/types/webdav';

export const WEBDAV_PRESETS: WebDAVProviderPreset[] = [
  {
    id: 'jianguoyun',
    label: '坚果云',
    url: 'https://dav.jianguoyun.com/dav/',
    matchHost: 'dav.jianguoyun.com',
    readyToUse: true,
    defaultProxyMode: 'direct',
    userLabel: '坚果云注册邮箱',
    userPlaceholder: 'example@163.com',
    passLabel: '第三方应用密码',
    passPlaceholder: '坚果云安全选项中生成的应用密码',
    hint: '地址已自动填入！前往坚果云网页端「账户信息 → 安全选项 → 第三方应用管理」添加应用并复制密码即可使用。',
  },
  {
    id: 'koofr',
    label: 'Koofr',
    url: 'https://app.koofr.net/dav/Koofr',
    matchHost: 'app.koofr.net',
    readyToUse: true,
    defaultProxyMode: 'auto',
    userLabel: 'Koofr 邮箱',
    userPlaceholder: 'you@example.com',
    passLabel: '应用专用密码',
    passPlaceholder: 'Preferences → Password 中生成的密码',
    hint: '地址已自动填入！免费 10GB 稳定支持标准 WebDAV，需在 Koofr 网页端生成 App Password。',
  },
  {
    id: 'yandex',
    label: 'Yandex Disk',
    url: 'https://webdav.yandex.com/',
    matchHost: 'webdav.yandex.com',
    readyToUse: true,
    defaultProxyMode: 'auto',
    userLabel: 'Yandex 邮箱 / 用户名',
    userPlaceholder: 'user@yandex.com',
    passLabel: '应用密码',
    passPlaceholder: 'Yandex ID 安全设置中创建的应用密码',
    hint: '地址已自动填入！请在 Yandex ID → Security → App passwords 创建 WebDAV 专用密码。',
  },
  {
    id: 'pcloud',
    label: 'pCloud',
    url: 'https://ewebdav.pcloud.com/',
    matchHost: 'webdav.pcloud.com',
    readyToUse: true,
    defaultProxyMode: 'auto',
    userLabel: 'pCloud 邮箱',
    userPlaceholder: 'you@example.com',
    passLabel: 'pCloud 密码',
    passPlaceholder: '登录密码',
    hint: '默认填入欧洲区 ewebdav.pcloud.com；若账号为美国区请将地址改为 https://webdav.pcloud.com/。',
  },
  {
    id: 'infinicloud',
    label: 'InfiniCLOUD',
    url: 'https://kura.teracloud.jp/dav/',
    matchHost: 'teracloud.jp',
    defaultProxyMode: 'auto',
    userLabel: 'InfiniCLOUD ID',
    userPlaceholder: '注册用户名',
    passLabel: 'Apps Connection 密码',
    passPlaceholder: 'My Page 开启连接后获取的密码',
    hint: '日本 20GB+ 免费网盘：在 My Page 开启 Apps Connection，并将地址中的节点域名（如 kura）改为你的专属地址。',
  },
  {
    id: 'alist',
    label: 'Alist / OpenList',
    url: 'http://192.168.1.2:5244/dav/',
    matchHost: ':5244/dav',
    defaultProxyMode: 'direct',
    userLabel: 'Alist 用户名',
    userPlaceholder: 'admin',
    passLabel: 'Alist 密码',
    passPlaceholder: '账号密码',
    hint: '替换为你的 Alist / OpenList 局域网或公网地址，可间接对接阿里云盘、夸克、115、OneDrive 等网盘。',
  },
  {
    id: 'nextcloud',
    label: 'Nextcloud',
    url: 'https://cloud.example.com/remote.php/dav/files/USER/',
    matchHost: '/remote.php/dav/files/',
    defaultProxyMode: 'auto',
    userLabel: 'Nextcloud 用户名',
    userPlaceholder: 'your-username',
    passLabel: '设备应用密码',
    passPlaceholder: '个人设置 → 安全中生成的应用密码',
    hint: '将地址中的域名与 USER 替换为你的 Nextcloud 域名和用户名（兼容 OwnCloud）。',
  },
  {
    id: 'nas',
    label: '群晖 / 飞牛 NAS',
    url: 'https://192.168.1.2:5006/',
    matchHost: ':5006',
    defaultProxyMode: 'direct',
    userLabel: 'NAS 用户名',
    userPlaceholder: 'nas-user',
    passLabel: 'NAS 密码',
    passPlaceholder: '账号密码',
    hint: '适用于群晖（5005/5006）、飞牛 fnOS、威联通、极空间等 NAS；局域网自签名 HTTPS 可勾选跳过证书校验。',
  },
];

export function matchWebDAVPreset(rawUrl: string): WebDAVProviderPreset | undefined {
  const lower = rawUrl.trim().toLowerCase();
  if (!lower) return undefined;
  if (lower.includes(':5005')) {
    return WEBDAV_PRESETS.find((p) => p.id === 'nas');
  }
  return WEBDAV_PRESETS.find((p) => lower.includes(p.matchHost));
}

export const WEBDAV_SYNC_CRON_OPTIONS = [
  { value: '', label: '关闭定时同步' },
  { value: '*/15 * * * *', label: '每 15 分钟' },
  { value: '*/30 * * * *', label: '每 30 分钟' },
  { value: '0 */2 * * *', label: '每 2 小时' },
  { value: '0 */6 * * *', label: '每 6 小时' },
  { value: '0 4 * * *', label: '每天 04:00' },
];

export const WEBDAV_BACKUP_CRON_OPTIONS = [
  { value: '', label: '关闭定时备份' },
  { value: '0 3 * * *', label: '每天 03:00（推荐）' },
  { value: '0 3 * * 0', label: '每周日 03:00' },
  { value: '0 */12 * * *', label: '每 12 小时' },
];
