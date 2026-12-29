# Glash Plugin Market Stats Worker (Cloudflare Workers + D1 + KV)

轻量、零运维、隐私友好的 Glash 插件商店下载量统计服务：
- **D1 SQLite** 持久化保存每个插件的累计下载安装量
- **KV** 负责 5 分钟全量聚合缓存（几乎零 D1 读开销）与 24 小时按日去重防刷（仅存 `SHA-256(date + salt + ip + pluginKey)`，绝不落盘明文 IP）

## 一键部署步骤

```bash
cd services/plugin-market-worker
pnpm install

# 1. 创建 D1 数据库并把返回的 database_id 填入 wrangler.jsonc
npx wrangler d1 create glash-plugin-stats

# 2. 创建 KV 命名空间并把返回的 id 填入 wrangler.jsonc
npx wrangler kv namespace create CACHE

# 3. 执行 D1 建表迁移
npx wrangler d1 migrations apply glash-plugin-stats --remote

# 4. 设置去重盐值 Secret（任意高熵随机串）
npx wrangler secret put DEDUP_SALT

# 5. 生成最新绑定类型并发布
npx wrangler types
npx wrangler deploy
```

## 接入 Glash

发布后将 Worker 地址（如 `https://glash-plugin-market-stats.<your-subdomain>.workers.dev` 或自定义域名）：
1. 填入 Glash 面板「插件 → 仓库管理 → 下载量统计服务地址」；或
2. 启动容器时配置环境变量 `GLASH_PLUGIN_STATS_URL=https://...`。

## 接口规范

- `GET /api/v1/health`：健康检查
- `GET /api/v1/stats`：返回 `{ updatedAt, stats: { "<owner>/<repo>/<pluginId>": 123 } }`
- `POST /api/v1/stats/install`：上报安装 `{ "repo": "gangz1o/glash-plugins", "pluginId": "ai-chain-proxy", "version": "1.0.0" }`
