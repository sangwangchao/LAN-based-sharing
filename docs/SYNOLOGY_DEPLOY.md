# 群晖 Synology Docker 部署与 Android 发版联调指南

## 1. 准备工作：群晖现有 MariaDB 10 授权

1. 在群晖 **套件中心** 确认 `MariaDB 10` 已运行，并开启 **TCP/IP 连接**（默认端口 `3306` 或 `3307`）。
2. 通过 phpMyAdmin 或 SSH 执行以下 SQL 创建专用数据库与账号（请替换密码）：

```sql
CREATE DATABASE IF NOT EXISTS lan_fileshare
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;

CREATE USER IF NOT EXISTS 'fileshare'@'%' IDENTIFIED BY 'YourStrongDbPassword';
GRANT ALL PRIVILEGES ON lan_fileshare.* TO 'fileshare'@'%';
FLUSH PRIVILEGES;
```

> 容器启动时设置 `AUTO_MIGRATE=true`，会自动幂等创建 11 张业务表，无需手动执行建表 SQL。

## 2. 获取群晖宿主机 `PUID` 与 `PGID`

通过 SSH 登录群晖后执行：

```bash
id <你的群晖用户名>
# 示例输出：uid=1026(admin_user) gid=100(users) ...
```

记录 `uid` 与 `gid` 填入 `deploy/.env`，确保网页端/Android 端上传的文件与群晖 File Station / SMB 权限完全互通。

## 3. 放行群晖 `7700` 端口

如群晖启用了防火墙，请进入 **控制面板 → 安全性 → 防火墙 → 编辑规则**，新增允许局域网网段访问 **TCP `7700`** 端口。

## 4. 构建与部署容器

### 方式 A：在群晖 Container Manager 直接通过 Compose 构建启动

1. 将本仓库复制到群晖目录（如 `/volume1/docker/lan-file-manager/src`）。
2. 复制环境变量模板并填写真实数据库与管理员密码：
   ```bash
   cd /volume1/docker/lan-file-manager/src/deploy
   cp .env.example .env
   vi .env
   ```
3. 启动服务：
   ```bash
   docker compose up -d --build
   ```

### 方式 B：在 PC 构建镜像并导出 `.tar` 导入群晖

```bash
# Intel/AMD 群晖（如 DS920+/DS923+/DS224+）
docker buildx build --platform linux/amd64 -f deploy/Dockerfile -t lan-file-manager:latest --load .
docker save -o lan-file-manager-amd64.tar lan-file-manager:latest

# ARM64 群晖（如 DS223/DS423）
docker buildx build --platform linux/arm64 -f deploy/Dockerfile -t lan-file-manager:latest --load .
docker save -o lan-file-manager-arm64.tar lan-file-manager:latest
```

在群晖 **Container Manager → 映像 → 新增 → 从文件添加** 导入 `.tar`，随后用 `deploy/docker-compose.yml` 启动。

## 5. 局域网访问与首次配置

1. 浏览器访问 `http://<群晖局域网IP>:7700`。
2. 点击右上角 **管理员登录**，使用 `.env` 中配置的 `ADMIN_USERNAME` / `ADMIN_PASSWORD` 登录并进入 **管理后台**：
   - **目录权限（ACL）**：配置游客可见目录（如 `/public` 只读、`/dropzone` 可传可建禁删、`/private` 私有）。
   - **IP 白名单**：添加允许免登录直接删除的局域网终端 IP 或 CIDR，按需勾选“允许跳过回收站永久删除”。
   - **系统设置与维护**：设置品牌标题/Logo、开启或关闭“文件名全局检查”、调整回收站保留天数。
   - **Android 版本发布**：上传正式签名的 `.apk`，填写 `version_code`、`version_name`、更新日志与是否强制升级。

## 6. Android 客户端正式签名与覆盖升级规范

为了保证 Android 客户端通过本系统应用内升级时 **100% 保留手动配置的 IP 与端口且顺利覆盖安装**：

1. 首次发版生成一套固定签名证书（切勿提交至 Git）：
   ```bash
   keytool -genkeypair -v -keystore lan-release.jks -keyalg RSA -keysize 2048 -validity 10000 -alias lanfileshare
   ```
2. 每次迭代递增 `android/app/build.gradle.kts` 中的 `versionCode` 与 `versionName`，并用同一 keystore 构建 Release APK。
3. 在 Web 管理员后台 **Android 版本发布** Tab 上传新 APK；手机端启动或点击“检查更新”即可在纯局域网内完成下载、SHA-256 校验与无损覆盖升级。
