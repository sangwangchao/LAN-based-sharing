package com.lanfileshare.app.data

import android.content.Context
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.intPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import kotlinx.coroutines.flow.first
import org.json.JSONArray
import org.json.JSONObject

/**
 * 独立持久化存储文件 `server_connection_prefs`，与缓存/临时更新目录完全隔离。
 * 严格约定：仅在全新安装（键不存在）时使用默认端口 7700；任何跨版本覆盖升级绝不覆写已配置的 IP 与端口。
 */
private val Context.serverConnectionDataStore by preferencesDataStore(name = "server_connection_prefs")

data class ServerEndpoint(
    val host: String,
    val port: Int = DEFAULT_PORT
) {
    fun baseUrl(): String = "http://${host.trim()}:$port"
    fun displayLabel(): String = "${host.trim()}:$port"

    companion object {
        const val DEFAULT_PORT = 7700

        fun validate(rawHost: String, rawPort: String): Result<ServerEndpoint> {
            val host = rawHost.trim()
                .removePrefix("http://")
                .removePrefix("https://")
                .trimEnd('/')
            if (host.isEmpty() || host.contains("/") || host.contains(" ")) {
                return Result.failure(IllegalArgumentException("请输入有效的服务器 IP 或主机地址"))
            }
            val port = rawPort.trim().toIntOrNull()
                ?: return Result.failure(IllegalArgumentException("端口必须为 1-65535 之间的数字"))
            if (port !in 1..65535) {
                return Result.failure(IllegalArgumentException("端口范围必须为 1-65535"))
            }
            return Result.success(ServerEndpoint(host = host, port = port))
        }
    }
}

data class PersistedServerConfig(
    val currentHost: String = "",
    val currentPort: Int = ServerEndpoint.DEFAULT_PORT,
    val history: List<ServerEndpoint> = emptyList(),
    val authToken: String = "",
    val lastSeenAppVersionCode: Int = 0
) {
    val isConfigured: Boolean get() = currentHost.isNotBlank() && currentPort in 1..65535
    fun currentEndpoint(): ServerEndpoint? = if (isConfigured) ServerEndpoint(currentHost, currentPort) else null
}

/**
 * 抽象键值存储接口，确保跨版本升级持久化保障可在纯 JVM JUnit 测试中直接验证。
 */
interface KeyValueStore {
    suspend fun getString(key: String): String?
    suspend fun getInt(key: String): Int?
    suspend fun putString(key: String, value: String)
    suspend fun putInt(key: String, value: Int)
    suspend fun remove(key: String)
}

class AndroidDataStoreKeyValue(private val context: Context) : KeyValueStore {
    override suspend fun getString(key: String): String? {
        val prefs: Preferences = context.serverConnectionDataStore.data.first()
        return prefs[stringPreferencesKey(key)]
    }

    override suspend fun getInt(key: String): Int? {
        val prefs: Preferences = context.serverConnectionDataStore.data.first()
        return prefs[intPreferencesKey(key)]
    }

    override suspend fun putString(key: String, value: String) {
        context.serverConnectionDataStore.edit { it[stringPreferencesKey(key)] = value }
    }

    override suspend fun putInt(key: String, value: Int) {
        context.serverConnectionDataStore.edit { it[intPreferencesKey(key)] = value }
    }

    override suspend fun remove(key: String) {
        context.serverConnectionDataStore.edit {
            it.remove(stringPreferencesKey(key))
            it.remove(intPreferencesKey(key))
        }
    }
}

/**
 * 连接配置管理器：
 * 1. 所有键名保持向后兼容、只增不删；
 * 2. onAppStart(currentVersionCode) 在版本升级时仅更新 last_seen_app_version，
 *    绝对不会重置或覆盖用户已手动配置的 server_host / server_port / server_history_json。
 */
class ServerConfigManager(private val kv: KeyValueStore) {

    companion object {
        const val KEY_SERVER_HOST = "server_host"
        const val KEY_SERVER_PORT = "server_port"
        const val KEY_SERVER_HISTORY = "server_history_json"
        const val KEY_AUTH_TOKEN = "auth_token"
        const val KEY_LAST_APP_VERSION = "last_seen_app_version"
        private const val MAX_HISTORY = 8
    }

    suspend fun onAppStart(currentAppVersionCode: Int): PersistedServerConfig {
        // 仅当端口键完全不存在（全新安装）时初始化默认端口 7700，绝不覆盖已有配置
        if (kv.getInt(KEY_SERVER_PORT) == null) {
            kv.putInt(KEY_SERVER_PORT, ServerEndpoint.DEFAULT_PORT)
        }
        val prevVersion = kv.getInt(KEY_LAST_APP_VERSION) ?: 0
        if (currentAppVersionCode > prevVersion) {
            kv.putInt(KEY_LAST_APP_VERSION, currentAppVersionCode)
        }
        return load()
    }

    suspend fun load(): PersistedServerConfig {
        val host = kv.getString(KEY_SERVER_HOST).orEmpty()
        val port = kv.getInt(KEY_SERVER_PORT) ?: ServerEndpoint.DEFAULT_PORT
        val history = parseHistory(kv.getString(KEY_SERVER_HISTORY))
        val token = kv.getString(KEY_AUTH_TOKEN).orEmpty()
        val lastVer = kv.getInt(KEY_LAST_APP_VERSION) ?: 0
        return PersistedServerConfig(
            currentHost = host,
            currentPort = port,
            history = history,
            authToken = token,
            lastSeenAppVersionCode = lastVer
        )
    }

    suspend fun saveEndpoint(endpoint: ServerEndpoint): PersistedServerConfig {
        kv.putString(KEY_SERVER_HOST, endpoint.host)
        kv.putInt(KEY_SERVER_PORT, endpoint.port)

        val currentHistory = parseHistory(kv.getString(KEY_SERVER_HISTORY)).toMutableList()
        currentHistory.removeAll { it.host.equals(endpoint.host, ignoreCase = true) && it.port == endpoint.port }
        currentHistory.add(0, endpoint)
        val trimmed = currentHistory.take(MAX_HISTORY)
        kv.putString(KEY_SERVER_HISTORY, serializeHistory(trimmed))
        return load()
    }

    suspend fun saveAuthToken(token: String) {
        kv.putString(KEY_AUTH_TOKEN, token)
    }

    suspend fun clearAuthToken() {
        // 退出登录仅清除 Token，绝不影响已配置的服务器 IP 与端口
        kv.remove(KEY_AUTH_TOKEN)
    }

    private fun parseHistory(raw: String?): List<ServerEndpoint> {
        if (raw.isNullOrBlank()) return emptyList()
        return runCatching {
            val arr = JSONArray(raw)
            buildList {
                for (i in 0 until arr.length()) {
                    val o = arr.getJSONObject(i)
                    val h = o.optString("host").trim()
                    val p = o.optInt("port", ServerEndpoint.DEFAULT_PORT)
                    if (h.isNotEmpty() && p in 1..65535) {
                        add(ServerEndpoint(h, p))
                    }
                }
            }
        }.getOrDefault(emptyList())
    }

    private fun serializeHistory(items: List<ServerEndpoint>): String {
        val arr = JSONArray()
        items.forEach {
            arr.put(JSONObject().put("host", it.host).put("port", it.port))
        }
        return arr.toString()
    }
}
