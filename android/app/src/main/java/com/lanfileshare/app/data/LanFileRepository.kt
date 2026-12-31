package com.lanfileshare.app.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.net.URLEncoder
import java.util.concurrent.TimeUnit

class LanFileRepository {
    private val client = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(120, TimeUnit.SECONDS)
        .writeTimeout(120, TimeUnit.SECONDS)
        .build()

    private val jsonMediaType = "application/json; charset=utf-8".toMediaType()

    private fun buildRequest(baseUrl: String, path: String, token: String): Request.Builder {
        val b = Request.Builder()
            .url(baseUrl.trimEnd('/') + path)
            .header("X-Client-Type", "android")
        if (token.isNotBlank()) {
            b.header("Authorization", "Bearer $token")
        }
        return b
    }

    private fun enc(v: String): String = URLEncoder.encode(v, "UTF-8")

    fun buildDownloadUrl(endpoint: ServerEndpoint, relPath: String, inline: Boolean = false): String {
        val suffix = if (inline) "&inline=1" else ""
        return "${endpoint.baseUrl()}/api/files/download?path=${enc(relPath)}$suffix"
    }

    suspend fun fetchBootstrap(endpoint: ServerEndpoint, token: String = ""): BootstrapInfo = withContext(Dispatchers.IO) {
        val req = buildRequest(endpoint.baseUrl(), "/api/ext/bootstrap", token).get().build()
        val obj = executeJson(req)
        val idObj = obj.optJSONObject("identity") ?: JSONObject()
        val setObj = obj.optJSONObject("settings") ?: JSONObject()
        BootstrapInfo(
            identity = IdentityInfo(
                username = idObj.optString("username"),
                role = idObj.optString("role", "guest"),
                clientIp = idObj.optString("client_ip"),
                allowPermanentDelete = idObj.optBoolean("allow_permanent_delete", false)
            ),
            settings = SystemSettingsInfo(
                siteTitle = setObj.optString("site_title", "局域网文件共享系统"),
                globalDupCheckEnabled = setObj.optBoolean("global_dup_filename_check_enabled", true)
            )
        )
    }

    suspend fun login(endpoint: ServerEndpoint, username: String, password: String): String = withContext(Dispatchers.IO) {
        val payload = JSONObject()
            .put("username", username)
            .put("password", password)
            .put("client_type", "android")
            .put("device_name", android.os.Build.MODEL ?: "Android")
        val req = buildRequest(endpoint.baseUrl(), "/api/ext/auth/login", "")
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        val obj = executeJson(req)
        obj.optString("token")
    }

    suspend fun listFiles(endpoint: ServerEndpoint, token: String, dirPath: String): FileListResult = withContext(Dispatchers.IO) {
        val req = buildRequest(endpoint.baseUrl(), "/api/files/list?path=${enc(dirPath)}", token).get().build()
        val obj = executeJson(req)
        val perms = parsePerms(obj.optJSONObject("permissions"))
        val items = parseItems(obj.optJSONArray("items"))
        FileListResult(path = obj.optString("path", dirPath), permissions = perms, items = items)
    }

    suspend fun searchFiles(endpoint: ServerEndpoint, token: String, query: String): List<FileItem> = withContext(Dispatchers.IO) {
        val req = buildRequest(endpoint.baseUrl(), "/api/ext/search?q=${enc(query)}", token).get().build()
        val obj = executeJson(req)
        parseItems(obj.optJSONArray("items"))
    }

    suspend fun getQuota(endpoint: ServerEndpoint, token: String, dirPath: String): QuotaInfo = withContext(Dispatchers.IO) {
        val req = buildRequest(endpoint.baseUrl(), "/api/ext/quota?path=${enc(dirPath)}", token).get().build()
        val obj = executeJson(req)
        QuotaInfo(
            effectiveUsedBytes = obj.optLong("effective_used_bytes", 0L),
            effectiveLimitBytes = obj.optLong("effective_limit_bytes", 0L)
        )
    }

    suspend fun uploadPreflight(
        endpoint: ServerEndpoint,
        token: String,
        dirPath: String,
        files: List<Pair<String, Long>>
    ): UploadPreflightResult = withContext(Dispatchers.IO) {
        val arr = JSONArray()
        files.forEach { (name, size) ->
            arr.put(JSONObject().put("name", name).put("size", size))
        }
        val payload = JSONObject().put("dir_path", dirPath).put("files", arr)
        val req = buildRequest(endpoint.baseUrl(), "/api/ext/upload-preflight", token)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        val obj = executeJson(req)
        val resArr = obj.optJSONArray("results") ?: JSONArray()
        val list = buildList {
            for (i in 0 until resArr.length()) {
                val r = resArr.getJSONObject(i)
                val g = r.optJSONObject("global_duplicates")?.let { parseGlobalDup(it) }
                add(
                    PreflightFileResult(
                        name = r.optString("name"),
                        rejected = r.optBoolean("rejected", false),
                        rejectReason = r.optString("reject_reason"),
                        sameDirConflict = r.optBoolean("same_dir_conflict", false),
                        globalDuplicates = g
                    )
                )
            }
        }
        UploadPreflightResult(
            allowed = obj.optBoolean("allowed", false),
            reason = obj.optString("reason"),
            canOverwrite = obj.optBoolean("can_overwrite", false),
            results = list
        )
    }

    suspend fun uploadFile(
        endpoint: ServerEndpoint,
        token: String,
        dirPath: String,
        fileName: String,
        bytes: ByteArray,
        conflict: String = "normal"
    ) = withContext(Dispatchers.IO) {
        val body = MultipartBody.Builder()
            .setType(MultipartBody.FORM)
            .addFormDataPart("path", dirPath)
            .addFormDataPart("conflict", conflict)
            .addFormDataPart("file", fileName, bytes.toRequestBody("application/octet-stream".toMediaType()))
            .build()
        val req = buildRequest(endpoint.baseUrl(), "/api/files/upload", token).post(body).build()
        executeJson(req)
    }

    suspend fun globalDuplicateCheck(
        endpoint: ServerEndpoint,
        token: String,
        filename: String,
        excludePath: String = ""
    ): GlobalDuplicateInfo = withContext(Dispatchers.IO) {
        val payload = JSONObject().put("filename", filename).put("exclude_path", excludePath)
        val req = buildRequest(endpoint.baseUrl(), "/api/ext/global-duplicate-check", token)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        parseGlobalDup(executeJson(req))
    }

    suspend fun createItem(
        endpoint: ServerEndpoint,
        token: String,
        dirPath: String,
        name: String,
        isDir: Boolean,
        content: String = ""
    ) = withContext(Dispatchers.IO) {
        val payload = JSONObject()
            .put("dir_path", dirPath)
            .put("name", name)
            .put("is_dir", isDir)
            .put("content", content)
        val req = buildRequest(endpoint.baseUrl(), "/api/files/create", token)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        executeJson(req)
    }

    suspend fun renameItem(endpoint: ServerEndpoint, token: String, path: String, newName: String) = withContext(Dispatchers.IO) {
        val payload = JSONObject().put("path", path).put("new_name", newName)
        val req = buildRequest(endpoint.baseUrl(), "/api/files/rename", token)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        executeJson(req)
    }

    suspend fun deleteItem(endpoint: ServerEndpoint, token: String, path: String, permanent: Boolean) = withContext(Dispatchers.IO) {
        val payload = JSONObject().put("path", path).put("permanent", permanent)
        val req = buildRequest(endpoint.baseUrl(), "/api/files/delete", token)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        executeJson(req)
    }

    suspend fun fetchTextContent(endpoint: ServerEndpoint, token: String, path: String): String = withContext(Dispatchers.IO) {
        val req = buildRequest(endpoint.baseUrl(), "/api/files/download?path=${enc(path)}&inline=1", token).get().build()
        client.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) throw IllegalStateException("读取文档失败 (${resp.code})")
            resp.body?.string().orEmpty()
        }
    }

    suspend fun checkLatestAndroidRelease(endpoint: ServerEndpoint): AndroidReleaseInfo = withContext(Dispatchers.IO) {
        val req = buildRequest(endpoint.baseUrl(), "/api/ext/app/android/latest", "").get().build()
        val obj = executeJson(req)
        AndroidReleaseInfo(
            available = obj.optBoolean("available", false),
            id = obj.optLong("id", 0L),
            versionCode = obj.optInt("version_code", 0),
            versionName = obj.optString("version_name"),
            releaseNotes = obj.optString("release_notes"),
            apkFileName = obj.optString("apk_file_name"),
            fileSizeBytes = obj.optLong("file_size_bytes", 0L),
            sha256 = obj.optString("sha256"),
            forceUpdate = obj.optBoolean("force_update", false),
            downloadUrl = obj.optString("download_url")
        )
    }

    suspend fun downloadFileTo(
        endpoint: ServerEndpoint,
        token: String,
        relativeUrl: String,
        destFile: File,
        onProgress: (Float) -> Unit
    ) = withContext(Dispatchers.IO) {
        destFile.parentFile?.mkdirs()
        val req = buildRequest(endpoint.baseUrl(), relativeUrl, token).get().build()
        client.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) throw IllegalStateException("下载失败 (${resp.code})")
            val body = resp.body ?: throw IllegalStateException("响应体为空")
            val total = body.contentLength()
            body.byteStream().use { input ->
                FileOutputStream(destFile).use { output ->
                    val buf = ByteArray(16 * 1024)
                    var copied = 0L
                    while (true) {
                        val n = input.read(buf)
                        if (n <= 0) break
                        output.write(buf, 0, n)
                        copied += n
                        if (total > 0) {
                            onProgress((copied.toFloat() / total.toFloat()).coerceIn(0f, 1f))
                        }
                    }
                    output.flush()
                }
            }
            onProgress(1f)
        }
    }

    private fun executeJson(req: Request): JSONObject {
        client.newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            val obj = runCatching { JSONObject(raw) }.getOrNull()
            if (!resp.isSuccessful) {
                val msg = obj?.optString("error")?.takeIf { it.isNotBlank() } ?: "请求失败 (${resp.code})"
                throw IllegalStateException(msg)
            }
            return obj ?: JSONObject()
        }
    }

    private fun parsePerms(obj: JSONObject?): DirPermissions {
        if (obj == null) return DirPermissions()
        return DirPermissions(
            canRead = obj.optBoolean("can_read", false),
            canDownload = obj.optBoolean("can_download", false),
            canUpload = obj.optBoolean("can_upload", false),
            canCreate = obj.optBoolean("can_create", false),
            canOverwrite = obj.optBoolean("can_overwrite", false),
            canRename = obj.optBoolean("can_rename", false),
            canDelete = obj.optBoolean("can_delete", false)
        )
    }

    private fun parseItems(arr: JSONArray?): List<FileItem> {
        if (arr == null) return emptyList()
        return buildList {
            for (i in 0 until arr.length()) {
                val o = arr.getJSONObject(i)
                val tagsArr = o.optJSONArray("tags")
                val tags = buildList {
                    if (tagsArr != null) {
                        for (j in 0 until tagsArr.length()) {
                            val t = tagsArr.getJSONObject(j)
                            add(FileTag(t.optLong("id"), t.optString("name"), t.optString("color", "#2563eb")))
                        }
                    }
                }
                add(
                    FileItem(
                        name = o.optString("name"),
                        path = o.optString("path"),
                        isDir = o.optBoolean("is_dir", false),
                        size = o.optLong("size", 0L),
                        modTime = o.optString("mod_time"),
                        note = o.optString("note"),
                        tags = tags,
                        permissions = parsePerms(o.optJSONObject("permissions"))
                    )
                )
            }
        }
    }

    private fun parseGlobalDup(o: JSONObject): GlobalDuplicateInfo {
        val arr = o.optJSONArray("visible_paths")
        val paths = buildList {
            if (arr != null) {
                for (i in 0 until arr.length()) add(arr.optString(i))
            }
        }
        return GlobalDuplicateInfo(
            hasDuplicate = o.optBoolean("has_duplicate", false),
            visiblePaths = paths,
            restrictedMatchCount = o.optInt("restricted_match_count", 0)
        )
    }
}
