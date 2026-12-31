# LAN-based-sharing（群晖 Docker 局域网文件管理系统）

基于开源 [FileGator v8.2.1](https://github.com/filegator/filegator)（Go，MIT）深度二次开发的局域网文件管理系统，原生适配 **群晖 Synology Docker（端口 `7700`）+ 现有 MariaDB/MySQL**，同时提供 **Web 客户端** 与 **原生 Android 客户端（Kotlin + Jetpack Compose）**。

## 核心特性

- **宿主机目录直连**：业务文件原样存于群晖共享文件夹，与 **File Station / SMB** 实时双向可见，支持 `PUID/PGID/UMASK` 权限映射。
- **精细权限与 IP 白名单直删**：
  - 支持游客免登录受控访问 + 管理员登录管控（兼容 Web Cookie 与 Android Bearer Token）。
  - 目录级 7 项 ACL 权限矩阵（查看/下载/上传/新建/覆盖/重命名/删除），最长前缀匹配，私有目录对游客完全隐身。
  - **IP 白名单直删**：支持单 IP 与 CIDR 网段，在游客可见目录免登录直接删除，默认移入回收站，并可按条目独立勾选“允许跳过回收站永久删除”。
- **六大业务扩展**：
  - **同卷原子回收站**：大文件秒级移入 `.filegator_trash/`，仅管理员还原/清空，支持按天定时自动清理。
  - **全链路审计日志**：记录操作时间、直连 IP、客户端类型、角色、路径与状态，后台支持多条件检索与 UTF-8 BOM CSV 导出。
  - **上传预检与冲突处理**：后台可配单文件大小与扩展名黑/白名单；同目录同名冲突上传前由用户选择“覆盖 / 自动重命名 / 跳过”（后端强校验）。
  - **文件名全局检查开关**：管理员可动态启停，开启后上传/重命名检测全仓库同名文件，弱提醒展示可见路径并对私有目录脱敏。
  - **目录/全局容量配额**：实时扫描 + 短缓存计算占用，兼容 SMB 外部改动，超限拦截并展示配额进度条。
  - **文件备注与标签**：支持文件/目录备注、多标签与受控跨目录检索。
- **双端统一预览范围**：严格聚焦 **文字类文档 + 图片** 直接查看；Office 套件、PDF、音视频等暂不支持预览（直接下载或调用系统应用打开）。
- **原生 Android 客户端与局域网自升级**：
  - 手动分别配置服务器 IP 与端口（默认预填 `7700`，支持测试连接与历史记录切换）。
  - 独立持久化存储 + 固定签名保障，**确保覆盖升级后绝不覆盖已配置的 IP 与端口**。
  - 群晖本系统后端自托管 APK（纯局域网离线可用），支持可选/强制更新、SHA-256 校验与 `FileProvider` 拉起安装。

## 仓库结构

```text
├── backend/              # Go 服务端（标准扁平 internal/<domain>/ + internal/handler/<feature>.go，基于 FileGator v8.2.1）
├── frontend/             # 深度中文化 Web 客户端（app.js / preview.js / admin.js）
├── android/              # 原生 Android 客户端（Kotlin + Jetpack Compose）
├── deploy/               # Dockerfile（端口 7700，amd64/arm64）、docker-compose.yml、.env.example
├── docs/                 # DESIGN_SPEC.md（架构设计）与 SYNOLOGY_DEPLOY.md（群晖部署手册）
└── .github/workflows/    # GitHub Actions CI（gofmt + go vet + Go 单测 + 多架构 Docker + Android APK）
```

## 快速开始

### 1. 群晖 Docker 部署
详见 [docs/SYNOLOGY_DEPLOY.md](docs/SYNOLOGY_DEPLOY.md)，核心步骤：

```bash
cp deploy/.env.example deploy/.env
# 编辑 deploy/.env，配置群晖 MariaDB 连接信息、管理员密码及 PUID/PGID
docker compose -f deploy/docker-compose.yml up -d --build
```

启动后访问：`http://<群晖IP>:7700`

### 2. 本地开发与测试

**后端（Go 1.23+）**：
```bash
cd backend
go test -v ./...
go run ./cmd/lan-file-manager
```

**Android 客户端（JDK 17 + Android SDK）**：
```bash
cd android
./gradlew testDebugUnitTest assembleDebug
```

## 文档索引

- 架构与需求规格：[docs/DESIGN_SPEC.md](docs/DESIGN_SPEC.md)
- 群晖部署与联调指南：[docs/SYNOLOGY_DEPLOY.md](docs/SYNOLOGY_DEPLOY.md)
- 第三方开源声明：[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)
- 变更日志：[CHANGELOG.md](CHANGELOG.md)

## License

[MIT License](LICENSE)
