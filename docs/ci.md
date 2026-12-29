# CI 检查

本项目的 Pull Request CI 是只读的分层校验，合并门禁使用唯一稳定检查名：`CI Gate`。

## 检查层次

- **Go backend tests**：运行 `go vet ./...` 与 `go test -v ./...`，覆盖 v2 环境变量迁移、YAML AST 编译、Hook、订阅解析、鉴权与 API 流程。
- **Frontend checks**：运行 `pnpm check`（`tsc --noEmit` + `scripts/check-structure.mjs` 文件行数与跨模块耦合守卫 + `vite build`）。
- **AMD64 runtime smoke**：构建并启动 `linux/amd64` 官方内核与 Smart 内核（`MIHOMO_VARIANT=smart`）镜像，使用 `tests/test_container.sh` 验证零环境变量初始化模式、托管模式（`/version`、`/`、`/ui/`、`SAFE_PATHS` 透传、PID 文件）、只读单文件挂载（`:ro`）以及 Smart 变体的 `Model.bin` 自动安装与 `type: smart` 校验。
- **Platform builds**：无发布地构建 `linux/amd64`、`linux/arm64` 和 `linux/arm/v7`（前端与 Go 控制面在 `$BUILDPLATFORM` 原生交叉编译）。
- **OpenWrt package lint & smoke build**：校验 `packaging/openwrt/` 下全部 Shell、JSON 与 LuCI2 JS 语法，并执行 `x86_64` `.ipk` / `.apk` 冒烟打包与 `apk adbdump` 结构验证。
- **CI Gate**：汇总上述层的结果。它是唯一需要加入分支保护的状态检查；重命名检查名会使既有分支规则失效。

## 文档-only 变更

变更分类器把仅包含 Markdown 文件或 `docs/**` 的变更视为文档-only：Go 与前端检查仍运行，AMD64 smoke 和三平台构建可跳过，`CI Gate` 仍以成功结束。

## Pull Request 安全边界

Pull Request workflow 使用只读权限，不读取 Docker Hub secrets，也不执行镜像推送。发布由 `.github/workflows/docker-build.yml` 独立负责。
