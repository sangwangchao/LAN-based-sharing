package com.lanfileshare.app

import com.lanfileshare.app.data.KeyValueStore
import com.lanfileshare.app.data.ServerConfigManager
import com.lanfileshare.app.data.ServerEndpoint
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

private class InMemoryKeyValueStore : KeyValueStore {
    private val strings = mutableMapOf<String, String>()
    private val ints = mutableMapOf<String, Int>()

    override suspend fun getString(key: String): String? = strings[key]
    override suspend fun getInt(key: String): Int? = ints[key]
    override suspend fun putString(key: String, value: String) { strings[key] = value }
    override suspend fun putInt(key: String, value: Int) { ints[key] = value }
    override suspend fun remove(key: String) {
        strings.remove(key)
        ints.remove(key)
    }
}

class ServerConfigUpgradeTest {

    @Test
    fun manualIpAndPortValidation() {
        val valid = ServerEndpoint.validate("192.168.10.25", "9090")
        assertTrue(valid.isSuccess)
        assertEquals("http://192.168.10.25:9090", valid.getOrThrow().baseUrl())

        assertTrue(ServerEndpoint.validate("", "7700").isFailure)
        assertTrue(ServerEndpoint.validate("192.168.1.10", "0").isFailure)
        assertTrue(ServerEndpoint.validate("192.168.1.10", "70000").isFailure)
    }

    @Test
    fun customIpAndPortMustNeverBeOverwrittenAcrossAppUpgrades() = runTest {
        val backingStore = InMemoryKeyValueStore()

        // 模拟 v10001 首次安装启动
        val v1Manager = ServerConfigManager(backingStore)
        val initial = v1Manager.onAppStart(currentAppVersionCode = 10001)
        assertEquals(7700, initial.currentPort)

        // 用户手动配置自定义 IP 与非默认端口 9090，以及第二个历史记录
        v1Manager.saveEndpoint(ServerEndpoint("192.168.1.10", 7700))
        v1Manager.saveEndpoint(ServerEndpoint("192.168.10.25", 9090))
        v1Manager.saveAuthToken("test-token-123")

        // 模拟应用内覆盖升级到 v10002 并冷启动
        val v2Manager = ServerConfigManager(backingStore)
        val afterV2 = v2Manager.onAppStart(currentAppVersionCode = 10002)
        assertEquals("192.168.10.25", afterV2.currentHost)
        assertEquals(9090, afterV2.currentPort)
        assertEquals(2, afterV2.history.size)
        assertEquals(10002, afterV2.lastSeenAppVersionCode)

        // 再次跨大版本升级到 v20000，并执行退出登录，确认 IP 与端口仍原样保留
        val v3Manager = ServerConfigManager(backingStore)
        v3Manager.onAppStart(currentAppVersionCode = 20000)
        v3Manager.clearAuthToken()
        val afterLogout = v3Manager.load()
        assertEquals("192.168.10.25", afterLogout.currentHost)
        assertEquals(9090, afterLogout.currentPort)
        assertEquals("", afterLogout.authToken)
    }
}
