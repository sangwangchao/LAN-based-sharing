# 群晖 Docker 局域网文件管理系统（Web + Android）— 需求规格与技术架构设计文档

> **文档状态**：正式定稿（v1.4，已完成标准 Go 命名重构：扁平 `internal/<domain>/` + `internal/handler/<feature>.go` 一比一映射与静态检查门禁）  
> **目标环境**：Synology DSM（Container Manager / Docker）+ 群晖现有 MariaDB / MySQL  
> **服务端基座**：[filegator/filegator](https://github.com/filegator/filegator) `v8+`（Go + 原生 JS/HTML/CSS，MIT License）  
> **双端形态**：Web 客户端（浏览器）+ 原生 Android 客户端（Kotlin + Jetpack Compose）  
> **访问模式**：纯局域网 `IP:7700` HTTP 直连

---

## 1. 背景与开源项目选型结论

### 1.1 服务端开源基座对比摘要

| 项目 | 技术栈 / 协议 | 优势 | 选型结论 |
| :--- | :--- | :--- | :--- |
| **FileGator v8+** | Go + 原生 JS/HTML/CSS / MIT | 单静态二进制、Alpine 极轻量、无前端复杂构建链、直连宿主机目录、多架构 Docker 原生支持 | **选定为服务端二开基座** |
| **FileGator v7** | PHP + Vue / MIT | 插件接口清晰，但镜像较重且为旧版分支 | 放弃（改用主线 v8+） |
| **FileBrowser Quantum** | Go + Vue + SQLite / Apache-2.0 | 功能完善、界面现代，内置 SQLite | 备选 |
| **Copyparty** | Python + JS / MIT | 高速断点续传与媒体索引强，但代码高度紧凑不利于深度业务二开 | 放弃 |
| **Dufs** | Rust + 原生 JS / MIT | 极简轻量，但缺少用户与业务扩展基础 | 放弃 |
| **Cloudreve** | Go + React / GPL-3.0 | 完整网盘架构，但依赖数据库索引管理文件且有 GPL 协议限制 | 放弃 |

### 1.2 核心设计原则

1. **宿主机文件原生直连**：业务文件原样存放在群晖共享目录（如 `/volume1/share`），不做路径加密或切片混淆，确保群晖 **File Station / SMB** 与 Web / Android 双端**实时双向可见**。
2. **元数据与文件解耦**：ACL 权限、IP 白名单、审计日志、回收站索引、文件标签/备注、上传与配额策略、Android 版本发布清单统一存入群晖现有 **MariaDB / MySQL**；即使文件在 SMB 侧被外部改动，系统也能平滑降级处理。
3. **低侵入与一功能一文件**：在 FileGator v8 源码基础上，通过独立的 `internal/ext/` 扩展层与中间件挂载新能力；**后端所有新增 API 处理器严格按“一个功能对应一个同功能名文件（`*_handler.go`）”拆分**，Web 前端模块保持精简合并。
4. **双端统一契约与离线自升级**：Web 端与原生 Android 端共用同一套 `IP:7700` REST API（同时兼容 Web Cookie Session 与 Android Bearer Token）；Android APK 托管在群晖本系统后端，支持纯局域网离线检测、SHA-256 校验与一键覆盖升级。

---

## 2. 已确认需求规格清单

| 维度 | 已确认决策 |
| :--- | :--- |
| **客户端形态** | **Web 客户端**（含完整前台 + 管理员后台）+ **原生 Android 客户端（Kotlin + Jetpack Compose）**（聚焦日常高频文件操作与自升级，复杂管理后台留在 Web 端） |
| **基础文件操作** | 查看、下载、打包下载（Web）、上传（拖拽/批量/手机相册与文件选择）、新建文件夹/文件、重命名、移动、删除 |
| **登录与鉴权** | **局域网游客免登录受控访问 + IP 白名单直删访客 + 管理员登录管控**（数据模型预留普通登录用户扩展；兼容 Web Cookie 与 Android Bearer Token） |
| **IP 白名单直删** | 支持**单个 IP 与 CIDR 网段**，**全局生效**（覆盖所有游客可见目录，不开放私有目录与管理后台）；命中白名单可免登录删除文件，**默认移入回收站**，每条白名单可在后台独立勾选**“允许跳过回收站永久删除”** |
| **权限颗粒度** | **目录级精细 ACL 矩阵**：按路径规则独立控制查看、下载、上传、新建、覆盖、重命名、删除权限（首次启动默认给游客在 `/` 开放 `查看 + 下载 + 上传 + 新建`，保持 `禁覆盖 + 禁重命名 + 禁删除`，开箱即可上传，管理员可在后台按子目录收紧） |
| **文件名全局检查** | **管理员可在后台动态开启/关闭**；开启后，在上传预检与重命名时检查全仓库是否存在同名文件，采用**弱提醒放行 + 私有目录路径脱敏**，由用户选择“继续上传 / 自动重命名 / 取消” |
| **回收站 / 防误删** | 网页/App 端删除默认采用**同卷隐藏目录原子移动**（`.filegator_trash/`）；**仅管理员在 Web 后台可见、还原与彻底删除**；支持**可配置保留天数（默认 30 天）后台定时自动清理** |
| **操作审计日志** | 记录上传、新建、删除（区分移入回收站与白名单永久删除）、还原、彻底删除、重命名、下载、登录、配置/白名单/App发版变更的时间、直连 IP、客户端类型、用户/角色、路径、状态；Web 后台支持筛选检索与 **CSV 导出** |
| **上传校验与冲突处理** | 后台可配单文件大小上限、扩展名白/黑名单；**同目录同名文件由上传前预检弹窗供用户选择“覆盖 / 自动重命名 / 跳过”**，无覆盖权限仅允许重命名或跳过（后端强校验） |
| **目录 / 全局容量配额** | 支持全局与指定目录容量配额上限；实时扫描 + 短缓存计算占用，超限拒绝上传并提示；双端展示目录容量进度条 |
| **文件备注与标签** | 支持为文件/目录添加备注与多个标签，支持按文件名/备注/标签受控检索与归档 |
| **在线预览范围** | **双端严格统一聚焦“文字类文档 + 图片”直接查看**；**Office 套件（doc/docx/xls/xlsx/ppt/pptx）、PDF、音视频等其余格式均暂不支持预览**（Web 直接下载，Android 下载或调用系统应用打开） |
| **Android 服务器配置与升级持久化** | **支持手动分别配置服务器 IP 地址与端口号**（端口默认预填 `7700`，可改为任意 `1-65535` 端口，支持测试连接与历史记录切换）；**严格保证覆盖升级后绝不覆盖、不重置已配置的 IP 与端口**（固定 `applicationId` + 固定签名 + 独立 DataStore 持久文件 + 禁止初始化覆写 + 跨版本升级回归测试） |
| **Android 应用内升级** | **群晖本系统后端自托管 APK**（纯局域网离线可用）；Web 后台上传 APK、配置版本号/更新日志/强制升级开关；App 启动及手动检查比对 `versionCode` 后下载、校验 SHA-256 并通过 `FileProvider` 拉起系统安装器覆盖升级 |
| **数据存储** | 复用群晖已有 **MariaDB / MySQL**（兼容群晖套件中心 MariaDB 10），通过环境变量注入连接串；**容器启动时自动执行幂等建表与版本迁移** |
| **代码文件命名规范** | **后端 API 处理器文件名称直接与功能名称一一对应**（每个功能对应独立 `*_handler.go`），Web 前端模块保持精简合并 |
| **网络与端口** | **仅纯局域网 `IP:7700` HTTP 直连**（宿主机与容器统一使用 **`7700` 端口**，审计与 IP 白名单直接读取直连 `RemoteAddr`，Cookie 不强制 `Secure`，Android 允许局域网明文 HTTP） |
| **群晖 Docker 适配** | 支持多架构（`linux/amd64` + `linux/arm64`）、`PUID/PGID/UMASK` 权限映射，持久化共享目录与 APK 发布目录 |

---

## 3. 系统总体架构

```mermaid
flowchart TB
    subgraph Clients["局域网双端客户端（纯局域网 HTTP IP:7700）"]
        Web["Web 客户端\n（PC/手机浏览器：前台 + 7大Tab管理员后台）"]
        Android["原生 Android 客户端\n（Kotlin + Jetpack Compose：日常管理 + 自升级）"]
    end

    subgraph Container["群晖 Docker 容器（定制版 FileGator v8+ Go 单二进制，端口 7700）"]
        Static["Web 静态前端（app.js / preview.js / admin.js）"]
        MW["HTTP 中间件链\n1. Cookie/Bearer 身份解析 + 直连 IP 白名单判定\n2. 目录级 ACL + 白名单删除权合并校验\n3. 上传校验、配额准入与全局同名检查\n4. 全链路审计日志采集"]
        Core["FileGator v8 核心文件服务\n（浏览 / 流式下载 / 分片上传 / 新建 / 打包）"]
        API["后端扩展 API 层 internal/ext/api/\n（每个功能模块对应唯一同名 *_handler.go）"]
        Ext["自定义扩展业务模块 internal/ext/\n- ACL 服务 & IP 白名单匹配服务\n- 全局同名文件索引与检查服务\n- 回收站服务 + 定时清理器\n- 审计日志服务 + CSV 导出\n- 配额扫描与缓存服务\n- 标签与备注服务\n- Android 版本发布与 SHA-256 托管服务"]
    end

    subgraph Synology["群晖宿主机 Synology DSM"]
        FS["群晖共享文件夹\n/volume1/share -> /data/repository\n（含隐藏目录 .filegator_trash/）"]
        APKDir["APK 发布持久化目录\n/volume1/docker/.../releases -> /data/releases"]
        DB["群晖现有 MariaDB / MySQL\n（表结构自动幂等迁移）"]
        SMB["File Station / SMB 共享"]
    end

    Web -->|HTTP IP:7700| Static
    Web -->|REST API + Cookie| MW
    Android -->|REST API + Bearer Token| MW
    MW --> Core
    MW --> API
    API --> Ext
    Core --> FS
    Ext --> FS
    Ext --> APKDir
    Ext -->|SQL / 连接池| DB
    SMB -.->|原生文件双向实时同步| FS
```

### 3.1 仓库目录规划（标准 Go 命名规范）

后端采用标准 Go 扁平单词领域包 `backend/internal/<domain>/`（每个领域包主文件与包名一致），HTTP 处理器位于 `backend/internal/handler/`，去掉冗余 `_handler` 后缀并严格遵循“**功能模块与文件名一一匹配**”；Web 前端保持精简合并；原生 Android 独立置于 `android/` 目录：

```text
e:\workspace\LAN-based-sharing\
├── backend/                                    # Go 服务端（基于 FileGator v8.2.1 存储内核扩展）
│   ├── .golangci.yml                           # 标准 Go 静态检查与命名规范配置
│   ├── cmd/lan-file-manager/main.go            # 服务启动入口（端口 7700）
│   └── internal/
│       ├── handler/                            # 【严格按功能一一对应命名的 Go 极简文件】
│       │   ├── server.go                       # 路由绑定、身份中间件与响应辅助
│       │   ├── auth.go                         # 双端登录/登出/Token 校验
│       │   ├── bootstrap.go                    # 系统引导与当前身份/权限/开关状态
│       │   ├── file.go                         # 核心文件列表/下载/上传/新建/重命名/删除
│       │   ├── preflight.go                    # 上传预检（权限/校验/配额/同目录冲突/全局同名）
│       │   ├── dupcheck.go                     # 文件名全局重复检查（重命名/独立校验）
│       │   ├── quota.go                        # 目录与全局容量配额查询
│       │   ├── metadata.go                     # 文件备注与标签管理
│       │   ├── search.go                       # 受控文件/备注/标签检索
│       │   ├── release.go                      # Android 客户端版本检查与 APK 下载
│       │   ├── admin_acl.go                    # 管理员-目录级 ACL 权限管理
│       │   ├── admin_whitelist.go              # 管理员-IP 白名单管理
│       │   ├── admin_policy.go                 # 管理员-上传规则与容量配额策略
│       │   ├── admin_trash.go                  # 管理员-回收站查询/还原/清理
│       │   ├── admin_audit.go                  # 管理员-审计日志查询与 CSV 导出
│       │   ├── admin_release.go                # 管理员-Android APK 上传与版本发布管理
│       │   ├── admin_settings.go               # 管理员-品牌/全局同名开关/运维维护
│       │   └── server_test.go                  # 全链路端到端集成测试
│       ├── store/                              # 数据持久化（store.go / model.go / mysql.go / memory.go / migrations/）
│       ├── acl/acl.go                          # 目录级 ACL 引擎（acl.New）
│       ├── whitelist/whitelist.go              # 单 IP / CIDR 白名单匹配（whitelist.New）
│       ├── dupcheck/dupcheck.go                # 全仓库文件名索引与全局重复检查（dupcheck.New）
│       ├── trash/trash.go                      # 同卷原子软删除、永久删除、还原、定时清理（trash.New）
│       ├── audit/audit.go                      # 审计日志记录、分页查询、CSV 导出（audit.New）
│       ├── policy/policy.go                    # 上传大小/扩展名校验、冲突重命名（policy.New）
│       ├── quota/quota.go                      # 目录/全局配额扫描与 TTL 缓存（quota.New）
│       ├── metadata/metadata.go                # 文件备注与标签检索、孤儿清理（metadata.New）
│       ├── release/release.go                  # Android APK 存储、SHA-256 与发版（release.New）
│       ├── settings/settings.go                # 动态系统配置（settings.New）
│       ├── storage/                            # FileGator v8.2.1 原生存储内核
│       └── archiver/                           # FileGator v8.2.1 原生压缩归档内核
├── frontend/                                   # Web 客户端（模块保持精简合并）
│   ├── index.html
│   ├── assets/                                 # 品牌图标与样式主题
│   └── js/
│       ├── app.js                              # 前台文件浏览、白名单直删、上传预检/全局同名提醒、配额条、标签检索
│       ├── preview.js                          # 文字类文档 + 图片原生查看器
│       └── admin.js                            # 管理员控制台（7 大 Tab）
├── android/                                    # 【新增】原生 Android 客户端（Kotlin + Jetpack Compose）
│   ├── app/
│   │   ├── build.gradle.kts                    # versionCode / versionName / 固定签名配置
│   │   └── src/main/
│   │       ├── AndroidManifest.xml             # 网络权限、REQUEST_INSTALL_PACKAGES、FileProvider
│   │       ├── res/xml/
│   │       │   ├── network_security_config.xml # 局域网明文 HTTP 放行配置
│   │       │   └── file_paths.xml              # FileProvider APK 安装缓存路径
│   │       └── java/com/lanfileshare/
│   │           ├── data/                       # Retrofit/OkHttp API、DataStore 配置、上传/下载器
│   │           ├── ui/                         # 服务器配置、文件列表、文字/图片查看、搜索、设置页
│   │           └── updater/                    # 版本检查、APK 下载、SHA-256 校验、拉起安装器
│   └── gradle/
├── deploy/
│   ├── Dockerfile                              # 多阶段多架构构建（端口 7700，支持 PUID/PGID）
│   ├── docker-compose.yml                      # 群晖 Container Manager 部署模板（7700:7700）
│   └── .env.example                            # 数据库、端口 7700、IP 白名单、发布目录环境变量模板
└── docs/
    ├── DESIGN_SPEC.md                          # 本文档
    └── SYNOLOGY_DEPLOY.md                      # 群晖部署、MariaDB 10 与 Android 发版联调指南（开发期补全）
```

---

## 4. 鉴权、IP 白名单与目录级 ACL 权限设计

### 4.1 角色模型

| 角色标识 | 身份来源 | 默认能力 |
| :--- | :--- | :--- |
| `guest` | 局域网未登录访问者（Web 或 Android 自动赋予） | 按目录 ACL 规则受控访问；不可进入管理后台、不可访问回收站 |
| `ip_whitelist` | 局域网未登录访问者，且直连 IP 命中白名单规则（单 IP 或 CIDR） | **在 `guest` 所有可见目录（具有 `can_read` 的目录）上全局自动叠加“直接删除文件”权限**（默认移入回收站；若命中规则启用 `allow_permanent_delete`，可选择跳过回收站永久物理删除）；不可访问私有目录、不可进入管理后台 |
| `user` | 预留普通登录账号（管理员后台可按需创建） | 继承/叠加目录 ACL 规则；不可进入管理后台 |
| `admin` | 管理员账号（首次启动由环境变量初始化，密码 bcrypt 哈希存库） | 拥有全部目录完整权限 + Web 管理后台所有配置、IP 白名单、审计、回收站、Android 发版权限 |

> **双端会话与 Cookie 策略**：
> - **Web 端**：纯局域网 `IP:7700` HTTP 直连，Session Cookie 设置 `HttpOnly=true`、`SameSite=Lax`、`Secure=false`。
> - **Android 端**：通过 `POST /api/ext/auth/login` 获取高熵随机 Bearer Token（后端仅存 SHA-256 哈希于 `user_tokens` 表），请求携带 `Authorization: Bearer <token>`；未登录状态下无需 Token，直接以 `guest` 或 `ip_whitelist` 身份访问。

### 4.2 目录级 ACL 权限位定义

每条 ACL 规则绑定 `(subject_type, subject_id, path_prefix)`，支持独立配置以下 7 个布尔权限位：

- `can_read`：查看目录列表、查看文件标签/备注
- `can_download`：下载文件 / 打包下载 / 文字与图片查看
- `can_upload`：上传新文件
- `can_create`：新建子目录 / 新建文本文件
- `can_overwrite`：上传同目录同名文件时允许选择“覆盖”
- `can_rename`：重命名或移动文件/目录
- `can_delete`：删除文件/目录（默认触发进入回收站）

### 4.3 路径匹配与优先级规则

1. **最长前缀匹配（Longest Prefix Match）**：针对请求路径（统一规范化为 `/` 开头、禁止 `..` 路径穿越），优先命中路径最具体的规则。
   - 示例：同时存在 `/`（游客不可见）、`/public`（游客只读+下载）、`/dropzone`（游客可读+上传+新建，禁删禁覆盖）、`/dropzone/readonly`（游客只读），访问 `/dropzone/readonly/a.pdf` 时命中 `/dropzone/readonly`。
2. **默认拒绝（Deny by Default）**：除 `admin` 外，未命中任何规则的路径默认全部拒绝；列目录时自动过滤掉当前角色无 `can_read` 权限的子目录（如 `/private` 对游客及白名单 IP 均完全隐身）。
3. **跨目录移动/重命名双校验**：移动文件 `src -> dst` 时，必须同时具备 `src` 的 `can_rename`（或 `can_delete`）与 `dst` 的 `can_upload`/`can_create` 权限。
4. **隐藏系统目录保护**：根目录下的 `.filegator_trash` 对所有普通文件浏览、全局同名检查及删除接口硬编码屏蔽。

### 4.4 IP 白名单判定与权限叠加规则

1. **直连 IP 提取**：纯局域网 HTTP 场景下，直接从 `r.RemoteAddr` 剥离端口号获取真实客户端 IP（不信任客户端伪造的 `X-Forwarded-For` 请求头），Web 与 Android 端一视同仁。
2. **匹配语法**：同时支持单个 IPv4 地址（如 `192.168.1.50`，自动等价 `/32`）与 CIDR 网段（如 `192.168.1.0/24`）；基于 `net/netip` 在内存中缓存已启用规则，后台变更时即时刷新。
3. **全局叠加与安全边界**：
   - 仅当目标路径对 `guest` 具备 `can_read`（即游客可见目录）时，命中白名单才自动叠加 `can_delete = true`；
   - 多条启用规则同时命中时，任一条目勾选 `allow_permanent_delete = true` 即允许永久删除选项；
   - 严禁通过白名单访问无 `can_read` 权限的私有目录或 `/api/ext/admin/*` 管理接口。

---

## 5. 六大核心业务扩展设计

### 5.1 回收站 / 防误删机制（含白名单永久删除分支）

- **物理存储位置**：位于挂载根目录下的 `<REPO_ROOT>/.filegator_trash/<YYYY-MM-DD>/<uuid>__<原文件名>`，同卷 `os.Rename` 实现大文件毫秒级原子移动。
- **删除分流流程**：
  1. 校验权限：管理员直接放行；普通/游客校验目录 ACL `can_delete`；未登录命中白名单 IP 且目标在可见目录内放行。
  2. **默认路径（移入回收站）**：移动至 `.filegator_trash/...`，写入 `trash_items` 表与 `delete_to_trash` 审计日志，同步从全局文件名索引移除。
  3. **白名单/管理员永久删除分支（`permanent=true`）**：仅当请求者为 `admin` 或命中 `allow_permanent_delete = true` 的白名单 IP，且客户端二次确认后显式传参 `permanent=true` 时允许执行（否则返回 HTTP `403`）；直接物理删除、清理关联元数据与文件名索引、刷新配额缓存，并记录 `delete_permanent` 高危审计日志。
- **还原与定时清理**：仅管理员在 Web 后台可查看/还原（原路径冲突自动重命名并恢复标签备注）/手动彻底删除；后台每小时定时清理 `expire_at <= NOW()` 的过期项目并记录 `trash_auto_purge`。

### 5.2 操作审计日志

- **记录事件范围**：
  - 文件操作：`upload`、`upload_overwrite`、`create_dir`、`create_file`、`download`、`batch_download`、`rename_move`、`delete_to_trash`、`delete_permanent`
  - 回收站操作：`trash_restore`、`trash_purge`、`trash_auto_purge`
  - 元数据操作：`meta_update`
  - 安全与管理：`login_success`、`login_failed`、`logout`、`acl_update`、`ip_whitelist_update`、`policy_update`、`settings_update`（含全局同名开关变更）、`app_release_publish`、`app_release_delete`
- **记录字段**：发生时间、直连 IP、客户端类型（`web`/`android`）、操作者用户名与角色（`guest`/`ip_whitelist`/`user`/`admin`）、动作类型、目标路径、附加路径、文件大小、状态、详情 JSON。
- **查询与导出**：Web 管理员后台支持多条件分页筛选与流式导出 **UTF-8 with BOM `.csv`**。

### 5.3 上传安全校验与同目录冲突预检

- **后台动态策略**：全局默认 + 按目录覆盖单文件大小上限、扩展名模式（`none` / `blacklist` / `whitelist`）。
- **两阶段上传流程**：
  1. Web / Android 上传前统一调用 `POST /api/ext/upload-preflight`，后端一次返回：权限校验结果、大小/扩展名校验结果、配额校验结果、**同目录同名冲突清单**（含 `can_overwrite` 标志），以及在管理员开启开关时附带**全局其他目录同名提醒结果**（见 5.6）。
  2. 同目录同名冲突弹窗供用户选择“覆盖（需 `can_overwrite`）/ 自动重命名 / 跳过”；真实上传落盘时后端再次完整强校验，覆盖写采用临时文件原子替换。

### 5.4 目录 / 全局容量配额

- 支持后台配置全局与指定子目录容量上限；基于真实文件系统扫描 + 短 TTL（默认 60 秒）内存缓存统计占用，本系统写/删操作即时更新缓存，后台支持手动重算，兼顾大目录性能与群晖 SMB 外部改动准确性。
- 超限上传返回 HTTP `413/507` 与中文提示；Web 与 Android 前台均展示当前目录配额进度条。

### 5.5 文件备注与标签分类

- 以规范化相对路径关联备注与多标签；跨目录搜索按当前用户目录 ACL 严格过滤。
- 本系统内重命名、移动、删除/还原自动联动元数据路径；Web 后台提供“清理 SMB 外部变动遗留的失效元数据”工具。

### 5.6 文件名全局检查与提醒（管理员可控开关）

- **管理员开关**：存于 `system_settings`（键名 `global_dup_filename_check_enabled`，默认 `true`，管理员可在 Web 后台“系统设置与维护”Tab 一键开启或关闭，开关状态随 `/api/ext/bootstrap` 下发双端）。
- **触发时机**：开关处于开启状态时，在以下两个场景自动检查全仓库（排除 `.filegator_trash`）：
  1. **上传前预检**（`POST /api/ext/upload-preflight`）：对每个待上传文件名做全局比对（按文件名大小写不敏感匹配，适配 Windows/群晖常见文件习惯）。
  2. **重命名 / 新建文件前**（`POST /api/ext/global-duplicate-check`）：输入新文件名后即时校验。
- **高效检索实现**：
  - `internal/ext/dupcheck/` 在服务启动时后台异步扫描建立轻量内存索引 `map[lowerFilename][]relPath`；
  - 每次经由本系统上传、新建、重命名、移动、删除、还原时实时增量更新索引；
  - 定时（如每 10 分钟）轻量化增量同步一次以感知群晖 SMB 侧新增/删除文件，并在 Web 后台提供“立即重建文件名索引”按钮。
- **弱提醒交互与私有目录脱敏**：
  - 若其他目录存在同名文件，后端按当前请求者权限过滤命中路径：
    - 对当前用户具备 `can_read` 权限的目录，返回具体相对路径清单（如 `/public/2026/报价单.xlsx`）；
    - 对当前用户无权访问的私有目录（如 `/private/...`），**绝不返回真实路径**，仅返回脱敏计数 `restricted_match_count`（前端文案提示：“另在 N 个受限目录中存在同名文件”）。
  - Web 与 Android 端弹出**弱提醒弹窗**展示上述信息，由用户自主选择：**“继续上传/保存”、“自动重命名（如 `文件 (1).txt`）”或“取消”**，不强制阻断业务。

---

## 6. MariaDB / MySQL 数据库表结构设计

> **字符集统一**：`utf8mb4` / `utf8mb4_unicode_ci`；容器启动时自动执行内置幂等迁移脚本（`schema_migrations` 控制版本）。

### 6.1 核心表清单（共 11 张表）

1. **`schema_migrations`**：迁移版本号与执行时间。
2. **`users`**：管理员及预留普通用户表（`id`, `username`, `password_hash`, `role`, `enabled`, `created_at`, `updated_at`）。
3. **`user_tokens`**：【新增】双端登录 Token 持久化表（服务原生 Android Bearer Token 及登出失效：`id`, `user_id`, `token_hash UNIQUE`, `client_type`, `device_name`, `expires_at`, `created_at`, `last_used_at`）。
4. **`acl_rules`**：目录级 ACL 权限规则表（`subject_type`, `subject_id`, `path_prefix`, 7 个权限位, `priority`, `updated_at`）。
5. **`ip_whitelist`**：局域网免登录直删 IP 白名单表（`id`, `cidr_or_ip UNIQUE`, `label`, `allow_permanent_delete`, `enabled`, `created_at`, `updated_at`）。
6. **`trash_items`**：回收站索引表（`id`, `original_path`, `trash_rel_path`, `file_name`, `is_dir`, `size_bytes`, `deleted_by`, `deleted_role`, `client_ip`, `deleted_at`, `expire_at`, `meta_snapshot_json`）。
7. **`audit_logs`**：操作审计日志表（`id`, `created_at`, `client_ip`, `client_type`, `actor_name`, `actor_role`, `action`, `target_path`, `extra_path`, `size_bytes`, `status`, `detail_json`）。
8. **`dir_policies`**：目录与全局策略表（`path_prefix UNIQUE`, `quota_bytes`, `max_file_size_bytes`, `ext_mode`, `ext_list_json`, `updated_at`）。
9. **`file_metadata`、`tags`、`file_tag_links`**：文件备注与多标签检索表。
10. **`app_releases`**：【新增】Android 客户端版本发布与自升级表：
    - 关键字段：`id`, `platform ('android')`, `version_code (INT UNIQUE)`, `version_name (VARCHAR(32))`, `release_notes (TEXT)`, `apk_file_name`, `apk_rel_path`, `file_size_bytes`, `sha256 (CHAR(64))`, `force_update (TINYINT(1) DEFAULT 0)`, `enabled (TINYINT(1) DEFAULT 1)`, `uploaded_by`, `created_at`
    - 索引：`INDEX(platform, enabled, version_code)`
11. **`system_settings`**：键值配置表（站点名称、Logo、回收站保留天数、**`global_dup_filename_check_enabled` 全局同名检查开关**等）。

---

## 7. 新增核心 API 契约规划（标准 Go 文件名与功能一一对应）

> **命名与拆分约束**：后端 HTTP 处理器位于 `backend/internal/handler/`，遵循标准 Go 命名规则（去掉冗余 `_handler` 后缀），**每个功能模块严格对应唯一一个同名 `.go` 文件**，同时服务 Web 端与原生 Android 端；Web 前端 JS 保持精简合并（`app.js` / `preview.js` / `admin.js`）。

| 功能模块 | 对应后端文件名（`internal/handler/`） | 接口路径与方法 | 核心职责说明 |
| :--- | :--- | :--- | :--- |
| **核心文件操作** | `file.go` | `GET /api/files/list`<br>`GET /api/files/download`<br>`POST /api/files/batch-download`<br>`POST /api/files/upload`<br>`POST /api/files/create`<br>`POST /api/files/rename`<br>`POST /api/files/delete` | 目录浏览、下载/查看、批量打包、上传（含冲突策略）、新建、重命名、删除（回收站/永久删分流） |
| **双端登录与 Token 认证** | `auth.go` | `POST /api/ext/auth/login`<br>`POST /api/ext/auth/logout`<br>`GET /api/ext/auth/me` | 支持 Web（Cookie）与 Android（Bearer Token）登录、登出与身份校验 |
| **系统引导与身份权限** | `bootstrap.go` | `GET /api/ext/bootstrap` | 返回站点品牌信息、当前直连 IP、身份（`guest`/`ip_whitelist`/`admin`）、直删/永久删除权限、全局同名检查开关状态、可见根目录与权限摘要 |
| **上传预检与冲突检测** | `preflight.go` | `POST /api/ext/upload-preflight` | 上传前一次性校验权限、大小/扩展名、配额、同目录同名冲突（含 `can_overwrite`），并在开关开启时返回全局同名提醒清单（私有目录脱敏） |
| **文件名全局重复检查** | `dupcheck.go` | `POST /api/ext/global-duplicate-check` | 供重命名、新建文件等独立场景检查全仓库是否存在同名文件，返回可见重复路径与脱敏受限计数 |
| **目录与全局配额查询** | `quota.go` | `GET /api/ext/quota?path=/dropzone` | 返回当前目录及全局已用空间/配额上限，供双端容量进度条展示 |
| **文件备注与标签管理** | `metadata.go` | `GET /api/ext/tags`<br>`POST /api/ext/tags`<br>`PUT /api/ext/file-metadata` | 获取/创建标签列表，保存指定文件/目录的备注与标签关联 |
| **受控文件与标签检索** | `search.go` | `GET /api/ext/search` | 按文件名、备注关键字、标签集合跨目录检索，按当前用户 ACL 过滤 |
| **Android 版本检查与下载** | `release.go` | `GET /api/ext/app/android/latest`<br>`GET /api/ext/app/android/download/{id}` | 供 Android 端获取最新启用版本信息（含 `version_code`、`sha256`、`force_update`、更新日志）及流式下载 APK（支持 `Range` 续传） |
| **目录级权限（ACL）管理** | `admin_acl.go` | `GET/POST/PUT/DELETE /api/ext/admin/acl`<br>`POST /api/ext/admin/acl/simulate` | Web 管理员维护目录级 7 项权限规则与权限模拟测试 |
| **IP 白名单管理** | `admin_whitelist.go` | `GET/POST/PUT/DELETE /api/ext/admin/ip-whitelist` | Web 管理员维护单个 IP / CIDR 白名单条目、启停开关、`allow_permanent_delete` 开关与备注 |
| **上传与配额策略管理** | `admin_policy.go` | `GET/PUT/DELETE /api/ext/admin/policies` | Web 管理员配置全局与目录容量配额、单文件大小上限、扩展名白/黑名单 |
| **回收站管理** | `admin_trash.go` | `GET /api/ext/admin/trash`<br>`POST /api/ext/admin/trash/{id}/restore`<br>`DELETE /api/ext/admin/trash/{id}`<br>`POST /api/ext/admin/trash/empty` | Web 管理员分页查看回收站记录、单条/批量还原、彻底删除、一键清空 |
| **操作审计日志管理** | `admin_audit.go` | `GET /api/ext/admin/audit-logs`<br>`GET /api/ext/admin/audit-logs/export.csv` | Web 管理员按时间/客户端/动作/IP/角色/路径分页查询审计日志，并导出 UTF-8 BOM CSV |
| **Android 版本发布管理** | `admin_release.go` | `GET /api/ext/admin/app-releases`<br>`POST /api/ext/admin/app-releases`<br>`PUT /api/ext/admin/app-releases/{id}`<br>`DELETE /api/ext/admin/app-releases/{id}` | Web 管理员上传新版本 `.apk`（自动计算 SHA-256 与文件大小）、编辑更新日志、切换启用/强制升级开关、下架删除旧版 |
| **系统设置与运维维护** | `admin_settings.go` | `GET/PUT /api/ext/admin/settings`<br>`POST /api/ext/admin/maintenance/cleanup-meta`<br>`POST /api/ext/admin/maintenance/recalc-quota`<br>`POST /api/ext/admin/maintenance/rebuild-dup-index` | 修改品牌名称/Logo、**全局同名文件检查开关**、回收站保留天数、管理员改密，以及触发孤儿元数据清理、配额重算、全局文件名索引重建 |

---

## 8. Web 客户端界面与交互设计

### 8.1 前台界面（`app.js` + `preview.js`）

- **全中文 & 品牌化顶栏**：自定义系统名称 + Logo、全局搜索框（文件名/备注/标签）、受信任终端（白名单 IP）状态提示、“管理员登录 / 进入管理后台”入口，以及“下载最新 Android 客户端”快捷入口（有已启用版本时自动显示）。
- **极简动态工具栏**：按目录最终合并权限动态显示/隐藏操作按钮；白名单 IP 在可见目录点击删除时，默认移入回收站，若启用了 `allow_permanent_delete` 则额外提供“跳过回收站永久物理删除”勾选框及二次红色确认。
- **上传与重命名双重防呆弹窗**：
  - 同目录冲突：选择“覆盖（需权限）/ 自动重命名 / 跳过”；
  - 全局同名提醒（管理员开启开关时）：列出可见目录重复路径 + 受限目录脱敏计数，供选择“继续上传 / 自动重命名 / 取消”。
- **在线直接查看范围（`preview.js`，双端统一）**：
  - **支持直接查看 — 文字类文档**：`txt`、`md`、`json`、`yaml`/`yml`、`xml`、`ini`/`conf`、`log`、`csv`、`sql`、`sh`、`go`、`js`、`ts`、`kt`、`java`、`py`、`html`、`css` 等纯文本/Markdown 文件（UTF-8 自动识别、行号显示、超 2MB 提示下载防止卡顿）。
  - **支持直接查看 — 图片**：`jpg`/`jpeg`、`png`、`gif`、`webp`、`svg`、`bmp`（支持放大缩小、旋转、同目录图片左右切换）。
  - **暂不支持预览**：**Office 套件（`doc`/`docx`/`xls`/`xlsx`/`ppt`/`pptx`）**、PDF、音视频、压缩包及其他二进制文件，不提供内嵌预览，点击直接触发下载并展示清晰的文件信息卡片。

### 8.2 Web 管理员控制台（`admin.js`，7 大 Tab）

1. **目录权限（ACL）**：可视化目录树 + 角色/目录 7 项权限勾选矩阵 + 路径权限模拟测试器。
2. **IP 白名单**：展示当前自身局域网 IP（支持一键填入）；管理单 IP / CIDR、机器备注、启用开关及“允许跳过回收站永久删除”开关。
3. **回收站管理**：分页展示删除记录，支持还原、彻底删除、一键清空。
4. **审计日志**：多条件筛选（含客户端类型 Web/Android、动作含 `delete_permanent`）+ 分页表格 + CSV 导出。
5. **上传与配额策略**：配置全局与目录容量配额、单文件大小上限、扩展名白/黑名单。
6. **Android 版本发布**：【新增】上传 `.apk` 文件、填写 `version_code` / `version_name` / 更新日志、勾选是否“强制升级”、启停或删除历史版本，并展示 SHA-256 校验值与下载链接/二维码（方便手机扫码首次安装）。
7. **系统设置与维护**：品牌名称/Logo、**全局同名文件检查总开关**、回收站保留天数、管理员改密、一键清理失效元数据 / 重算配额 / 重建全局文件名索引。

---

## 9. 原生 Android 客户端与自升级设计

### 9.1 技术栈与网络适配

- **技术栈**：Kotlin + Jetpack Compose（Material 3）+ Coroutines/Flow + Retrofit/OkHttp + Coil（图片加载与手势缩放）+ Preferences DataStore（持久化服务器地址、历史列表与登录 Token）。
- **最低系统版本**：`minSdk = 26`（Android 8.0+），`targetSdk = 35`。
- **局域网明文 HTTP 兼容**：在 `res/xml/network_security_config.xml` 中配置允许局域网明文 HTTP（`cleartextTrafficPermitted="true"`），适配纯局域网 `http://<群晖IP>:7700` 直连。
- **手动配置服务器 IP 地址与端口**：
  - 首次启动及设置页均提供独立的 **`服务器 IP / 主机地址`** 与 **`端口`** 输入框（端口默认预填 `7700`，允许手动修改为任意 `1-65535` 合法端口），无需拼接 URL；
  - 提供“测试连接”按钮，实时请求 `http://<IP>:<PORT>/api/ext/bootstrap` 验证连通性与站点名称后保存生效；
  - 支持保存常用历史连接记录（如多台群晖或不同测试端口），随时一键切换。
- **跨版本升级配置持久化（绝不覆盖已配置 IP/端口）**：
  - 独立持久化存储：连接配置单独存放于专用的 Preferences DataStore 文件 `server_connection_prefs`（键值：`server_host`、`server_port`、`server_history_json`），与图片缓存、页面状态、APK 下载临时目录完全隔离；
  - **严格防覆盖约定**：应用启动及任何版本升级迁移逻辑，**仅当对应键完全不存在（全新安装）时才写入默认端口 `7700`**；一旦检测到用户已保存 `server_host` 或 `server_port`，**严禁任何升级脚本、默认配置或清空缓存操作覆盖/重置已有值**；键名遵循只增不删、向后兼容原则。

### 9.2 核心功能模块（聚焦日常高频操作）

1. **目录浏览与配额展示**：按 ACL 展示可见目录、目录顶部展示容量配额进度条、支持排序、下拉刷新与面包屑快速跳转。
2. **批量上传与冲突/全局同名弹窗**：支持选择手机相册图片、系统文档（SAF）多选上传，以及从微信/系统相册通过 Android `ACTION_SEND` / `ACTION_SEND_MULTIPLE` 直接分享上传；上传前统一走 `/api/ext/upload-preflight`，支持同目录冲突处理与全局同名弱提醒弹窗，带实时进度条与前台通知栏进度。
3. **文件增删改与白名单直删**：新建文件夹/文本文件、重命名（触发全局同名提醒）、删除文件；当手机局域网 IP 命中白名单时自动开放删除入口，默认移入回收站，若该 IP 启用了 `allow_permanent_delete` 则提供二次确认的永久删除开关。
4. **文字与图片原生查看器**：
   - **图片**：原生全屏查看器（双指缩放、双击放大、左右滑动切换同目录图片）；
   - **文字类文档**：原生文本/Markdown 阅读器（支持字体缩放、换行切换、文本复制、大文件安全截断提示）；
   - **Office 套件及 PDF/音视频等其他格式**：明确提示“暂不支持内置预览”，提供“下载到本地”或“调用系统已安装应用打开”。
5. **搜索与标签查看**：按文件名、备注关键字或标签筛选受控结果，查看/编辑文件备注与标签（需写权限）。

### 9.3 应用内自升级完整闭环（纯局域网自托管）

```mermaid
sequenceDiagram
    participant App as Android 客户端
    participant API as 群晖后端 app_release_handler.go
    participant OS as Android 系统安装器

    App->>API: GET /api/ext/app/android/latest
    API-->>App: version_code, version_name, release_notes, sha256, force_update, download_url
    alt BuildConfig.VERSION_CODE < latest.version_code
        App->>App: 弹出更新弹窗（展示更新日志；force_update=true 时屏蔽取消/返回键）
        App->>API: GET /api/ext/app/android/download/{id}（支持断点续传 + 进度回调）
        API-->>App: 流式返回 APK 文件
        App->>App: 计算本地 APK 的 SHA-256 并与服务端比对
        alt 校验通过
            App->>OS: 检查 REQUEST_INSTALL_PACKAGES 权限 -> 通过 FileProvider 拉起 ACTION_VIEW 安装
            OS-->>App: 同签名证书平滑覆盖升级，保留本地服务器配置与登录态
        else 校验失败
            App->>App: 删除损坏临时包并提示“安装包校验失败，请重试”
        end
    end
```

- **覆盖安装与配置不丢失关键保障**：
  - **固定 `applicationId` 与固定签名证书**：所有版本锁定同一 `applicationId`（如 `com.lanfileshare.app`）并使用**同一套固定 Release Keystore 签名证书**（由构建脚本从安全路径/环境变量加载，不提交私密 keystore 至 Git 仓库），确保 Android 执行原地覆盖安装、系统级完整保留应用私有 DataStore 数据而不触发卸载重装。
  - **单调递增 `versionCode`**：每次发版 `versionCode` 严格单调递增（如 `10001`、`10002`），后端上传发版时自动校验唯一性与递增性。
  - **临时包隔离清理**：下载临时 APK 仅存于 `cacheDir/updates/`，升级后下次启动仅清理该缓存目录，严禁触碰 `filesDir/datastore/server_connection_prefs*`。
  - **自动化防回归验证**：为连接配置仓库编写单元测试与跨版本模拟升级测试（预置自定义非默认配置如 `192.168.10.25:9090`，模拟版本号递增与冷启动，断言升级后 IP、端口与历史记录原样保留、未被默认值覆盖）。

---

## 10. 群晖 Docker 部署与联调设计

### 10.1 关键群晖适配要点

1. **统一服务端口 `7700`**：容器监听 `7700`，宿主机映射 `7700:7700`，局域网访问入口 `http://<群晖IP>:7700`；若群晖开启防火墙需放行 TCP `7700`。
2. **宿主机文件权限（`PUID` / `PGID` / `UMASK`）**：默认配置 `1026:100` 与 `UMASK=002`，Dockerfile 内置 `su-exec` 切换身份，确保 Web / Android 上传文件与群晖 File Station / SMB 读写权限完全互通。
3. **APK 持久化卷**：挂载独立目录 `/data/releases` 持久化管理员上传的 Android 安装包，容器重建不丢失版本历史。
4. **连接群晖现有 MariaDB 10**：通过群晖局域网 IP 与数据库端口连接专用库 `lan_fileshare`，容器启动自动完成 11 张表的幂等迁移。
5. **多架构构建**：Docker Buildx 原生输出 `linux/amd64` + `linux/arm64`，目标镜像体积 `< 40MB`。

### 10.2 `docker-compose.yml` 草案

```yaml
services:
  lan-file-manager:
    image: lan-file-manager:latest
    container_name: lan-file-manager
    restart: unless-stopped
    ports:
      - "7700:7700"
    environment:
      - TZ=Asia/Shanghai
      - PUID=1026
      - PGID=100
      - UMASK=002
      # 初始管理员配置（首次启动写入数据库）
      - ADMIN_USERNAME=admin
      - ADMIN_PASSWORD=ChangeMeStrongPass123!
      # 可选：首次启动预置 IP 白名单（逗号分隔，后缀 :permanent 表示允许跳过回收站永久删除）
      # 示例：192.168.1.50,192.168.1.88:permanent,192.168.2.0/24
      - IP_WHITELIST_INIT=
      # 群晖现有 MariaDB / MySQL 连接配置
      - DB_HOST=192.168.1.10
      - DB_PORT=3306
      - DB_NAME=lan_fileshare
      - DB_USER=fileshare
      - DB_PASSWORD=YourDbPassword
      # 应用基础配置（统一使用 7700 端口）
      - APP_PORT=7700
      - REPO_ROOT=/data/repository
      - RELEASES_DIR=/data/releases
      - TRASH_RETENTION_DAYS=30
      - AUTO_MIGRATE=true
    volumes:
      # 映射群晖共享文件夹（真实文件与 .filegator_trash 均在此卷内）
      - /volume1/share:/data/repository
      # 持久化管理员上传的 Android APK 安装包
      - /volume1/docker/lan-file-manager/releases:/data/releases
      # 可选：自定义品牌 Logo 等静态资产持久化目录
      - /volume1/docker/lan-file-manager/custom:/data/custom
```

---

## 11. 分阶段实施路线图（评审通过后启动）

| 阶段 | 核心交付内容 | 验收标准 |
| :--- | :--- | :--- |
| **Phase 1：服务端基座与数据层** | 拉取 FileGator v8 源码、接入 MariaDB 连接池与 11 张表幂等迁移、完成双端认证（`auth_token_handler.go`）与 `7700` 端口 + `PUID/PGID` 多架构 Dockerfile | 容器在 `7700` 端口正常启动、自动建表成功、Cookie 与 Bearer Token 登录均可用 |
| **Phase 2：ACL、IP 白名单、全局同名与上传/配额** | 实现目录级 ACL、单 IP/CIDR 白名单、全仓库文件名索引与全局重复检查开关、上传预检/冲突处理与配额（对应 `admin_acl_handler.go`、`admin_ip_whitelist_handler.go`、`upload_preflight_handler.go`、`global_duplicate_check_handler.go`、`quota_handler.go`、`admin_policy_handler.go`） | 权限矩阵与白名单精确生效；全局同名检查按开关启停且私有目录不泄密；超限/违禁后缀被正确拦截 |
| **Phase 3：回收站、审计、标签与 APK 发版后端** | 实现同卷原子回收站 + 白名单永久删除分支 + 定时清理、全链路审计与 CSV 导出、备注/标签检索、Android APK 托管与发版接口（对应 `admin_trash_handler.go`、`admin_audit_log_handler.go`、`file_tag_note_handler.go`、`file_search_handler.go`、`app_release_handler.go`、`admin_app_release_handler.go`、`admin_settings_handler.go`、`bootstrap_handler.go`） | 大文件秒删可还原、白名单永久删除可审计、CSV 导出中文正常、APK 上传自动算 SHA-256 且支持最新查询下载 |
| **Phase 4：Web 客户端深度改造** | 完成 Web 前台中文交互、文字/图片原生查看器（明确排除 Office 等不预览）、上传冲突与全局同名提醒弹窗、7 大 Tab 管理员后台（含“Android 版本发布”与“全局同名检查开关”） | 浏览器直连 `http://<IP>:7700` 完整走通所有前后台功能 |
| **Phase 5：原生 Android 客户端与局域网自升级闭环** | 开发 Kotlin + Jetpack Compose Android 客户端（手动 IP/端口配置与历史切换、独立持久化防升级覆盖、明文 HTTP、文件管理/批量上传/系统分享、白名单直删、文字与图片查看、全局同名提醒、自升级下载/SHA-256 校验/FileProvider 安装）并输出群晖部署与发版手册 | 真机/模拟器连接 `http://<群晖IP>:7700` 全流程跑通；完成从 v1.0.0 到 v1.0.1 局域网应用内覆盖升级实测，且**预先手动修改的自定义 IP 与端口升级后 100% 保留、未被重置** |
