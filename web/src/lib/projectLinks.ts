export type ProjectLinkId = 'github' | 'telegram';

export interface ProjectLinkItem {
  id: ProjectLinkId;
  label: string;
  railLabel: string;
  authLabel: string;
  subtitle: string;
  tooltip: string;
  ariaLabel: string;
  keywords: string;
  href: string;
}

export const PROJECT_REPO_URL = 'https://github.com/gangz1o/clash4docker';
export const PROJECT_RELEASES_URL = `${PROJECT_REPO_URL}/releases/latest`;
export const TELEGRAM_GROUP_URL = 'https://t.me/chat4glash';
export const TELEGRAM_GROUP_HANDLE = '@chat4glash';

export const PROJECT_LINKS: readonly ProjectLinkItem[] = [
  {
    id: 'github',
    label: 'GitHub 项目仓库',
    railLabel: 'GitHub',
    authLabel: 'GitHub',
    subtitle: 'gangz1o/clash4docker',
    tooltip: 'GitHub 仓库 · gangz1o/clash4docker',
    ariaLabel: '访问 glash GitHub 项目仓库',
    keywords: 'github repo repository 开源 项目 仓库 源码 clash4docker',
    href: PROJECT_REPO_URL,
  },
  {
    id: 'telegram',
    label: 'Telegram 交流群',
    railLabel: TELEGRAM_GROUP_HANDLE,
    authLabel: TELEGRAM_GROUP_HANDLE,
    subtitle: `${TELEGRAM_GROUP_HANDLE} · t.me/chat4glash`,
    tooltip: `Telegram 交流群 · ${TELEGRAM_GROUP_HANDLE}`,
    ariaLabel: `加入 Telegram 交流群 ${TELEGRAM_GROUP_HANDLE}`,
    keywords: 'telegram tg group community 群组 交流群 社区 电报 chat4glash',
    href: TELEGRAM_GROUP_URL,
  },
] as const;
