package com.lanfileshare.app.ui

import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.provider.OpenableColumns
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.core.content.FileProvider
import coil.compose.AsyncImage
import com.lanfileshare.app.BuildConfig
import com.lanfileshare.app.data.*
import com.lanfileshare.app.updater.AppUpdater
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        AppUpdater.cleanupOldApks(this)
        val configManager = ServerConfigManager(AndroidDataStoreKeyValue(applicationContext))
        val repository = LanFileRepository()

        setContent {
            MaterialTheme {
                LanFileApp(configManager = configManager, repo = repository)
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LanFileApp(configManager: ServerConfigManager, repo: LanFileRepository) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    var config by remember { mutableStateOf<PersistedServerConfig?>(null) }
    var showServerSetup by remember { mutableStateOf(false) }
    var bootstrap by remember { mutableStateOf<BootstrapInfo?>(null) }
    var currentPath by remember { mutableStateOf("/") }
    var fileList by remember { mutableStateOf<FileListResult?>(null) }
    var quota by remember { mutableStateOf<QuotaInfo?>(null) }
    var loading by remember { mutableStateOf(false) }
    var searchQuery by remember { mutableStateOf("") }
    var searchResults by remember { mutableStateOf<List<FileItem>?>(null) }

    var previewItem by remember { mutableStateOf<FileItem?>(null) }
    var previewText by remember { mutableStateOf("") }
    var deleteTarget by remember { mutableStateOf<FileItem?>(null) }
    var renameTarget by remember { mutableStateOf<FileItem?>(null) }
    var showCreateDialog by remember { mutableStateOf<Boolean?>(null) } // true=dir, false=file
    var showLoginDialog by remember { mutableStateOf(false) }

    var pendingUpdate by remember { mutableStateOf<AndroidReleaseInfo?>(null) }
    var updateProgress by remember { mutableStateOf<Float?>(null) }

    var uploadDecisionData by remember { mutableStateOf<Triple<List<Pair<String, ByteArray>>, UploadPreflightResult, String>?>(null) }

    fun toast(msg: String) = Toast.makeText(context, msg, Toast.LENGTH_SHORT).show()

    fun refreshCurrent(ep: ServerEndpoint, token: String, path: String = currentPath) {
        scope.launch {
            loading = true
            try {
                bootstrap = repo.fetchBootstrap(ep, token)
                fileList = repo.listFiles(ep, token, path)
                quota = runCatching { repo.getQuota(ep, token, path) }.getOrNull()
                searchResults = null
            } catch (e: Exception) {
                toast("加载失败：${e.message}")
            } finally {
                loading = false
            }
        }
    }

    fun checkUpdate(ep: ServerEndpoint, silent: Boolean) {
        scope.launch {
            try {
                val rel = repo.checkLatestAndroidRelease(ep)
                if (rel.available && AppUpdater.isUpdateAvailable(BuildConfig.VERSION_CODE, rel.versionCode)) {
                    pendingUpdate = rel
                } else if (!silent) {
                    toast("当前已是最新版本 (v${BuildConfig.VERSION_NAME})")
                }
            } catch (e: Exception) {
                if (!silent) toast("检查更新失败：${e.message}")
            }
        }
    }

    LaunchedEffect(Unit) {
        val loaded = configManager.onAppStart(BuildConfig.VERSION_CODE)
        config = loaded
        val ep = loaded.currentEndpoint()
        if (ep == null) {
            showServerSetup = true
        } else {
            refreshCurrent(ep, loaded.authToken, "/")
            checkUpdate(ep, silent = true)
        }
    }

    val filePicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { uris: List<Uri> ->
        val ep = config?.currentEndpoint() ?: return@rememberLauncherForActivityResult
        val token = config?.authToken.orEmpty()
        if (uris.isEmpty()) return@rememberLauncherForActivityResult

        scope.launch {
            try {
                val picked = withContext(Dispatchers.IO) {
                    uris.mapNotNull { uri ->
                        val name = resolveDisplayName(context, uri) ?: "upload.bin"
                        val bytes = context.contentResolver.openInputStream(uri)?.use { it.readBytes() } ?: return@mapNotNull null
                        name to bytes
                    }
                }
                if (picked.isEmpty()) return@launch
                val preflight = repo.uploadPreflight(ep, token, currentPath, picked.map { it.first to it.second.size.toLong() })
                if (!preflight.allowed) {
                    toast(preflight.reason.ifBlank { "无上传权限或超配额" })
                    return@launch
                }
                val needsPrompt = preflight.results.any {
                    it.sameDirConflict || (it.globalDuplicates?.hasDuplicate == true)
                }
                if (needsPrompt) {
                    uploadDecisionData = Triple(picked, preflight, currentPath)
                } else {
                    var ok = 0
                    picked.forEachIndexed { idx, (name, bytes) ->
                        val r = preflight.results.getOrNull(idx)
                        if (r?.rejected == true) {
                            toast("$name 被拒绝：${r.rejectReason}")
                        } else {
                            repo.uploadFile(ep, token, currentPath, name, bytes, "normal")
                            ok++
                        }
                    }
                    if (ok > 0) {
                        toast("成功上传 $ok 个文件")
                        refreshCurrent(ep, token)
                    }
                }
            } catch (e: Exception) {
                toast("上传失败：${e.message}")
            }
        }
    }

    val cfg = config
    if (cfg == null) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
        return
    }

    if (showServerSetup || !cfg.isConfigured) {
        ServerSetupScreen(
            initialHost = cfg.currentHost,
            initialPort = cfg.currentPort,
            history = cfg.history,
            canCancel = cfg.isConfigured,
            onCancel = { showServerSetup = false },
            onTestAndSave = { endpoint ->
                scope.launch {
                    try {
                        val b = repo.fetchBootstrap(endpoint, cfg.authToken)
                        val updated = configManager.saveEndpoint(endpoint)
                        config = updated
                        bootstrap = b
                        showServerSetup = false
                        currentPath = "/"
                        toast("已连接到 ${endpoint.displayLabel()}")
                        refreshCurrent(endpoint, updated.authToken, "/")
                        checkUpdate(endpoint, silent = true)
                    } catch (e: Exception) {
                        toast("连接失败：${e.message}")
                    }
                }
            }
        )
        return
    }

    val activeEndpoint = cfg.currentEndpoint()!!

    // 预览界面（仅文字类文档 + 图片）
    previewItem?.let { item ->
        PreviewDialog(
            item = item,
            textContent = previewText,
            imageUrl = repo.buildDownloadUrl(activeEndpoint, item.path, inline = true),
            onDismiss = { previewItem = null; previewText = "" },
            onDownloadAndOpen = {
                scope.launch {
                    try {
                        val dlFile = File(File(context.cacheDir, "downloads").apply { mkdirs() }, item.name)
                        repo.downloadFileTo(
                            activeEndpoint,
                            cfg.authToken,
                            "/api/files/download?path=${java.net.URLEncoder.encode(item.path, "UTF-8")}",
                            dlFile
                        ) {}
                        val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", dlFile)
                        val openIntent = Intent(Intent.ACTION_VIEW).apply {
                            setDataAndType(uri, context.contentResolver.getType(uri) ?: "*/*")
                            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                        }
                        context.startActivity(Intent.createChooser(openIntent, "选择应用打开"))
                    } catch (e: Exception) {
                        toast("下载失败：${e.message}")
                    }
                }
            }
        )
    }

    Scaffold(
        topBar = {
            TopAppBar(
                title = {
                    Column {
                        Text(bootstrap?.settings?.siteTitle ?: "局域网文件共享", style = MaterialTheme.typography.titleMedium)
                        Text(
                            "${activeEndpoint.displayLabel()} · ${roleLabel(bootstrap?.identity)}",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                },
                actions = {
                    TextButton(onClick = { checkUpdate(activeEndpoint, silent = false) }) { Text("升级") }
                    TextButton(onClick = { showServerSetup = true }) { Text("服务器") }
                    TextButton(onClick = {
                        if (bootstrap?.identity?.role == "admin" || bootstrap?.identity?.role == "user") {
                            scope.launch {
                                configManager.clearAuthToken()
                                config = configManager.load()
                                refreshCurrent(activeEndpoint, "")
                                toast("已退出登录")
                            }
                        } else {
                            showLoginDialog = true
                        }
                    }) {
                        Text(if (bootstrap?.identity?.role == "admin") "退出" else "登录")
                    }
                }
            )
        },
        floatingActionButton = {
            if (fileList?.permissions?.canUpload == true) {
                ExtendedFloatingActionButton(onClick = { filePicker.launch(arrayOf("*/*")) }) {
                    Text("上传文件")
                }
            }
        }
    ) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
                .padding(12.dp)
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(
                    value = searchQuery,
                    onValueChange = { searchQuery = it },
                    placeholder = { Text("搜索文件名 / 备注 / 标签") },
                    singleLine = true,
                    modifier = Modifier.weight(1f)
                )
                Button(onClick = {
                    scope.launch {
                        if (searchQuery.isBlank()) {
                            searchResults = null
                        } else {
                            searchResults = repo.searchFiles(activeEndpoint, cfg.authToken, searchQuery.trim())
                        }
                    }
                }) { Text("搜索") }
            }

            Spacer(Modifier.height(8.dp))

            // 路径与配额状态栏
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text("当前路径：$currentPath", fontWeight = FontWeight.Medium)
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    if (currentPath != "/") {
                        OutlinedButton(onClick = {
                            val parent = currentPath.substringBeforeLast('/').ifBlank { "/" }
                            currentPath = parent
                            refreshCurrent(activeEndpoint, cfg.authToken, parent)
                        }) { Text("上级") }
                    }
                    if (fileList?.permissions?.canCreate == true) {
                        OutlinedButton(onClick = { showCreateDialog = true }) { Text("新建目录") }
                    }
                }
            }

            quota?.takeIf { it.effectiveLimitBytes > 0 }?.let { q ->
                val pct = (q.effectiveUsedBytes.toFloat() / q.effectiveLimitBytes.toFloat()).coerceIn(0f, 1f)
                Spacer(Modifier.height(6.dp))
                LinearProgressIndicator(progress = { pct }, modifier = Modifier.fillMaxWidth())
                Text(
                    "配额：${formatSize(q.effectiveUsedBytes)} / ${formatSize(q.effectiveLimitBytes)}",
                    style = MaterialTheme.typography.bodySmall
                )
            }

            Spacer(Modifier.height(8.dp))

            if (loading) {
                Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
            } else {
                val displayItems = searchResults ?: fileList?.items.orEmpty()
                if (displayItems.isEmpty()) {
                    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        Text("暂无可见文件", color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                } else {
                    LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        items(displayItems, key = { it.path }) { item ->
                            Card(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        if (item.isDir) {
                                            currentPath = item.path
                                            refreshCurrent(activeEndpoint, cfg.authToken, item.path)
                                        } else {
                                            val kind = PreviewClassifier.classify(item.name)
                                            previewItem = item
                                            if (kind == PreviewKind.TEXT) {
                                                previewText = "正在加载..."
                                                scope.launch {
                                                    previewText = runCatching {
                                                        repo.fetchTextContent(activeEndpoint, cfg.authToken, item.path)
                                                    }.getOrElse { "读取失败：${it.message}" }
                                                }
                                            }
                                        }
                                    }
                            ) {
                                Column(Modifier.padding(12.dp)) {
                                    Row(
                                        Modifier.fillMaxWidth(),
                                        horizontalArrangement = Arrangement.SpaceBetween,
                                        verticalAlignment = Alignment.CenterVertically
                                    ) {
                                        Column(Modifier.weight(1f)) {
                                            Text(
                                                text = (if (item.isDir) "📁 " else "📄 ") + item.name,
                                                fontWeight = FontWeight.SemiBold
                                            )
                                            Text(
                                                text = if (item.isDir) item.path else "${formatSize(item.size)} · ${item.note.ifBlank { item.path }}",
                                                style = MaterialTheme.typography.bodySmall,
                                                color = MaterialTheme.colorScheme.onSurfaceVariant
                                            )
                                        }
                                        Row {
                                            if (item.permissions.canRename) {
                                                TextButton(onClick = { renameTarget = item }) { Text("改名") }
                                            }
                                            if (item.permissions.canDelete) {
                                                TextButton(onClick = { deleteTarget = item }) {
                                                    Text("删除", color = MaterialTheme.colorScheme.error)
                                                }
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    // 删除确认（含白名单/管理员永久删除二次开关）
    deleteTarget?.let { target ->
        val allowPerm = bootstrap?.identity?.allowPermanentDelete == true || bootstrap?.identity?.role == "admin"
        var permanent by remember { mutableStateOf(false) }
        AlertDialog(
            onDismissRequest = { deleteTarget = null },
            title = { Text("确认删除") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("确定删除 \"${target.name}\" 吗？默认移入回收站。")
                    if (allowPerm) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Checkbox(checked = permanent, onCheckedChange = { permanent = it })
                            Text("跳过回收站永久物理删除（不可恢复）", color = MaterialTheme.colorScheme.error)
                        }
                    }
                }
            },
            confirmButton = {
                Button(onClick = {
                    scope.launch {
                        try {
                            repo.deleteItem(activeEndpoint, cfg.authToken, target.path, permanent)
                            toast(if (permanent) "已永久删除" else "已移入回收站")
                            deleteTarget = null
                            refreshCurrent(activeEndpoint, cfg.authToken)
                        } catch (e: Exception) {
                            toast("删除失败：${e.message}")
                        }
                    }
                }) { Text("确认删除") }
            },
            dismissButton = { TextButton(onClick = { deleteTarget = null }) { Text("取消") } }
        )
    }

    // 重命名弹窗（支持全局同名弱提醒）
    renameTarget?.let { target ->
        var newName by remember { mutableStateOf(target.name) }
        var dupWarning by remember { mutableStateOf<String?>(null) }
        var confirmedName by remember { mutableStateOf<String?>(null) }
        AlertDialog(
            onDismissRequest = { renameTarget = null },
            title = { Text("重命名") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(value = newName, onValueChange = { newName = it }, singleLine = true, label = { Text("新名称") })
                    dupWarning?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
                }
            },
            confirmButton = {
                Button(onClick = {
                    scope.launch {
                        val trimmed = newName.trim()
                        if (trimmed.isEmpty()) return@launch
                        if (bootstrap?.settings?.globalDupCheckEnabled == true && confirmedName != trimmed) {
                            val dup = runCatching { repo.globalDuplicateCheck(activeEndpoint, cfg.authToken, trimmed, target.path) }.getOrNull()
                            if (dup?.hasDuplicate == true) {
                                confirmedName = trimmed
                                val visible = dup.visiblePaths.joinToString("、")
                                val restricted = if (dup.restrictedMatchCount > 0) "（另在 ${dup.restrictedMatchCount} 个受限目录存在同名文件）" else ""
                                dupWarning = "全局同名提醒：已存在 $visible $restricted。再次点击确认将继续重命名。"
                                return@launch
                            }
                        }
                        try {
                            repo.renameItem(activeEndpoint, cfg.authToken, target.path, trimmed)
                            renameTarget = null
                            toast("重命名成功")
                            refreshCurrent(activeEndpoint, cfg.authToken)
                        } catch (e: Exception) {
                            toast("重命名失败：${e.message}")
                        }
                    }
                }) { Text("确认") }
            },
            dismissButton = { TextButton(onClick = { renameTarget = null }) { Text("取消") } }
        )
    }

    // 新建文件夹弹窗
    showCreateDialog?.let { isDir ->
        var name by remember { mutableStateOf("") }
        AlertDialog(
            onDismissRequest = { showCreateDialog = null },
            title = { Text(if (isDir) "新建文件夹" else "新建文本文件") },
            text = { OutlinedTextField(value = name, onValueChange = { name = it }, singleLine = true, label = { Text("名称") }) },
            confirmButton = {
                Button(onClick = {
                    scope.launch {
                        try {
                            repo.createItem(activeEndpoint, cfg.authToken, currentPath, name.trim(), isDir)
                            showCreateDialog = null
                            toast("创建成功")
                            refreshCurrent(activeEndpoint, cfg.authToken)
                        } catch (e: Exception) {
                            toast("创建失败：${e.message}")
                        }
                    }
                }) { Text("创建") }
            },
            dismissButton = { TextButton(onClick = { showCreateDialog = null }) { Text("取消") } }
        )
    }

    // 上传冲突 / 全局同名弱提醒弹窗
    uploadDecisionData?.let { (picked, preflight, dirPath) ->
        var strategy by remember { mutableStateOf("rename") }
        AlertDialog(
            onDismissRequest = { uploadDecisionData = null },
            title = { Text("上传确认（冲突 / 全局同名提醒）") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    preflight.results.forEach { r ->
                        if (r.sameDirConflict) {
                            Text("• ${r.name}：当前目录已存在同名文件")
                        }
                        if (r.globalDuplicates?.hasDuplicate == true) {
                            val vis = r.globalDuplicates.visiblePaths.joinToString("、")
                            val rest = if (r.globalDuplicates.restrictedMatchCount > 0) "（另有 ${r.globalDuplicates.restrictedMatchCount} 个受限目录存在同名）" else ""
                            Text("• ${r.name}：全局同名提醒 $vis $rest", color = MaterialTheme.colorScheme.error)
                        }
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        FilterChip(selected = strategy == "rename", onClick = { strategy = "rename" }, label = { Text("自动重命名") })
                        FilterChip(selected = strategy == "normal", onClick = { strategy = "normal" }, label = { Text("继续上传") })
                        if (preflight.canOverwrite) {
                            FilterChip(selected = strategy == "overwrite", onClick = { strategy = "overwrite" }, label = { Text("覆盖") })
                        }
                    }
                }
            },
            confirmButton = {
                Button(onClick = {
                    scope.launch {
                        uploadDecisionData = null
                        var ok = 0
                        picked.forEach { (name, bytes) ->
                            runCatching { repo.uploadFile(activeEndpoint, cfg.authToken, dirPath, name, bytes, strategy) }
                                .onSuccess { ok++ }
                                .onFailure { toast("$name 失败：${it.message}") }
                        }
                        if (ok > 0) {
                            toast("成功上传 $ok 个文件")
                            refreshCurrent(activeEndpoint, cfg.authToken)
                        }
                    }
                }) { Text("开始上传") }
            },
            dismissButton = { TextButton(onClick = { uploadDecisionData = null }) { Text("取消") } }
        )
    }

    // 登录弹窗
    if (showLoginDialog) {
        var user by remember { mutableStateOf("admin") }
        var pass by remember { mutableStateOf("") }
        AlertDialog(
            onDismissRequest = { showLoginDialog = false },
            title = { Text("账号登录") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(value = user, onValueChange = { user = it }, label = { Text("用户名") }, singleLine = true)
                    OutlinedTextField(
                        value = pass,
                        onValueChange = { pass = it },
                        label = { Text("密码") },
                        singleLine = true,
                        visualTransformation = PasswordVisualTransformation()
                    )
                }
            },
            confirmButton = {
                Button(onClick = {
                    scope.launch {
                        try {
                            val tok = repo.login(activeEndpoint, user.trim(), pass)
                            configManager.saveAuthToken(tok)
                            config = configManager.load()
                            showLoginDialog = false
                            toast("登录成功")
                            refreshCurrent(activeEndpoint, tok)
                        } catch (e: Exception) {
                            toast("登录失败：${e.message}")
                        }
                    }
                }) { Text("登录") }
            },
            dismissButton = { TextButton(onClick = { showLoginDialog = false }) { Text("取消") } }
        )
    }

    // 应用内自升级弹窗（下载 -> SHA-256 校验 -> FileProvider 拉起系统安装器）
    pendingUpdate?.let { rel ->
        AlertDialog(
            onDismissRequest = { if (!rel.forceUpdate && updateProgress == null) pendingUpdate = null },
            title = { Text("发现新版本 v${rel.versionName}") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(rel.releaseNotes.ifBlank { "包含性能优化与问题修复，升级后将完整保留已配置的服务器 IP 与端口。" })
                    if (rel.forceUpdate) {
                        Text("此版本为强制更新，请升级后继续使用。", color = MaterialTheme.colorScheme.error)
                    }
                    updateProgress?.let { p ->
                        LinearProgressIndicator(progress = { p }, modifier = Modifier.fillMaxWidth())
                        Text("正在下载安装包... ${(p * 100).toInt()}%")
                    }
                }
            },
            confirmButton = {
                Button(
                    enabled = updateProgress == null,
                    onClick = {
                        scope.launch {
                            updateProgress = 0f
                            val dest = AppUpdater.targetApkFile(context, rel.apkFileName)
                            try {
                                repo.downloadFileTo(activeEndpoint, "", rel.downloadUrl, dest) { updateProgress = it }
                                val ok = withContext(Dispatchers.IO) { AppUpdater.verifySha256(dest, rel.sha256) }
                                if (!ok) {
                                    dest.delete()
                                    toast("安装包 SHA-256 校验失败，请重试")
                                } else {
                                    val launched = AppUpdater.installApk(context, dest)
                                    if (!launched) toast("请在系统设置中允许安装未知来源应用后重试")
                                }
                            } catch (e: Exception) {
                                dest.delete()
                                toast("下载更新失败：${e.message}")
                            } finally {
                                updateProgress = null
                            }
                        }
                    }
                ) { Text("立即下载更新") }
            },
            dismissButton = {
                if (!rel.forceUpdate && updateProgress == null) {
                    TextButton(onClick = { pendingUpdate = null }) { Text("稍后") }
                }
            }
        )
    }
}

@Composable
fun ServerSetupScreen(
    initialHost: String,
    initialPort: Int,
    history: List<ServerEndpoint>,
    canCancel: Boolean,
    onCancel: () -> Unit,
    onTestAndSave: (ServerEndpoint) -> Unit
) {
    var host by remember { mutableStateOf(initialHost) }
    var port by remember { mutableStateOf(initialPort.toString()) }
    var errorMsg by remember { mutableStateOf<String?>(null) }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Spacer(Modifier.height(16.dp))
        Text("配置局域网群晖服务器", style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
        Text(
            "请手动输入群晖局域网 IP 地址与端口（默认 7700）。配置将独立持久化，应用升级后不会覆盖你的设置。",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )

        OutlinedTextField(
            value = host,
            onValueChange = { host = it; errorMsg = null },
            label = { Text("服务器 IP 地址（如 192.168.1.10）") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth()
        )
        OutlinedTextField(
            value = port,
            onValueChange = { port = it.filter { ch -> ch.isDigit() }; errorMsg = null },
            label = { Text("端口号（默认 7700）") },
            singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
            modifier = Modifier.fillMaxWidth()
        )

        errorMsg?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }

        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            Button(onClick = {
                ServerEndpoint.validate(host, port)
                    .onSuccess { onTestAndSave(it) }
                    .onFailure { errorMsg = it.message }
            }) { Text("测试连接并保存") }
            if (canCancel) {
                OutlinedButton(onClick = onCancel) { Text("返回") }
            }
        }

        if (history.isNotEmpty()) {
            Spacer(Modifier.height(8.dp))
            Text("历史连接记录（点击快速切换）", fontWeight = FontWeight.SemiBold)
            history.forEach { ep ->
                OutlinedCard(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable {
                            host = ep.host
                            port = ep.port.toString()
                            onTestAndSave(ep)
                        }
                ) {
                    Text(ep.displayLabel(), modifier = Modifier.padding(12.dp))
                }
            }
        }
    }
}

@Composable
fun PreviewDialog(
    item: FileItem,
    textContent: String,
    imageUrl: String,
    onDismiss: () -> Unit,
    onDownloadAndOpen: () -> Unit
) {
    val kind = PreviewClassifier.classify(item.name)
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(item.name) },
        text = {
            when (kind) {
                PreviewKind.IMAGE -> {
                    var scale by remember { mutableStateOf(1f) }
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(340.dp)
                            .pointerInput(Unit) {
                                detectTransformGestures { _, _, zoom, _ ->
                                    scale = (scale * zoom).coerceIn(1f, 4f)
                                }
                            },
                        contentAlignment = Alignment.Center
                    ) {
                        AsyncImage(
                            model = imageUrl,
                            contentDescription = item.name,
                            modifier = Modifier
                                .fillMaxSize()
                                .graphicsLayer(scaleX = scale, scaleY = scale)
                        )
                    }
                }
                PreviewKind.TEXT -> {
                    SelectionContainer {
                        Text(
                            text = textContent,
                            fontFamily = FontFamily.Monospace,
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 120.dp, max = 380.dp)
                                .verticalScroll(rememberScrollState())
                        )
                    }
                }
                PreviewKind.OFFICE_UNSUPPORTED -> {
                    Text("Office 套件文档（Word / Excel / PowerPoint）暂不支持内置预览，可点击下方按钮下载或调用系统应用打开。")
                }
                PreviewKind.OTHER_UNSUPPORTED -> {
                    Text("当前仅支持文字类文档与图片直接查看，该格式请下载后使用系统应用打开。")
                }
            }
        },
        confirmButton = {
            Button(onClick = onDownloadAndOpen) { Text("下载 / 系统打开") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("关闭") }
        }
    )
}

private fun roleLabel(id: IdentityInfo?): String = when (id?.role) {
    "admin" -> "管理员 (${id.username})"
    "ip_whitelist" -> "受信任终端 (${id.clientIp})"
    "user" -> "用户 (${id.username})"
    else -> "局域网游客"
}

private fun formatSize(bytes: Long): String {
    if (bytes < 1024) return "$bytes B"
    val kb = bytes / 1024.0
    if (kb < 1024) return "%.1f KB".format(kb)
    val mb = kb / 1024.0
    if (mb < 1024) return "%.2f MB".format(mb)
    return "%.2f GB".format(mb / 1024.0)
}

private fun resolveDisplayName(context: android.content.Context, uri: Uri): String? {
    context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
        if (c.moveToFirst()) return c.getString(0)
    }
    return uri.lastPathSegment
}
