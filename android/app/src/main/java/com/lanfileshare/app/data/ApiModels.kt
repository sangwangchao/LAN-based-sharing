package com.lanfileshare.app.data

data class IdentityInfo(
    val username: String = "",
    val role: String = "guest",
    val clientIp: String = "",
    val allowPermanentDelete: Boolean = false
)

data class SystemSettingsInfo(
    val siteTitle: String = "局域网文件共享系统",
    val globalDupCheckEnabled: Boolean = true
)

data class BootstrapInfo(
    val identity: IdentityInfo,
    val settings: SystemSettingsInfo
)

data class DirPermissions(
    val canRead: Boolean = false,
    val canDownload: Boolean = false,
    val canUpload: Boolean = false,
    val canCreate: Boolean = false,
    val canOverwrite: Boolean = false,
    val canRename: Boolean = false,
    val canDelete: Boolean = false
)

data class FileTag(
    val id: Long,
    val name: String,
    val color: String
)

data class FileItem(
    val name: String,
    val path: String,
    val isDir: Boolean,
    val size: Long,
    val modTime: String,
    val note: String = "",
    val tags: List<FileTag> = emptyList(),
    val permissions: DirPermissions = DirPermissions()
)

data class FileListResult(
    val path: String,
    val permissions: DirPermissions,
    val items: List<FileItem>
)

data class QuotaInfo(
    val effectiveUsedBytes: Long = 0,
    val effectiveLimitBytes: Long = 0
)

data class GlobalDuplicateInfo(
    val hasDuplicate: Boolean = false,
    val visiblePaths: List<String> = emptyList(),
    val restrictedMatchCount: Int = 0
)

data class PreflightFileResult(
    val name: String,
    val rejected: Boolean = false,
    val rejectReason: String = "",
    val sameDirConflict: Boolean = false,
    val globalDuplicates: GlobalDuplicateInfo? = null
)

data class UploadPreflightResult(
    val allowed: Boolean,
    val reason: String = "",
    val canOverwrite: Boolean = false,
    val results: List<PreflightFileResult> = emptyList()
)

data class AndroidReleaseInfo(
    val available: Boolean = false,
    val id: Long = 0,
    val versionCode: Int = 0,
    val versionName: String = "",
    val releaseNotes: String = "",
    val apkFileName: String = "",
    val fileSizeBytes: Long = 0,
    val sha256: String = "",
    val forceUpdate: Boolean = false,
    val downloadUrl: String = ""
)
