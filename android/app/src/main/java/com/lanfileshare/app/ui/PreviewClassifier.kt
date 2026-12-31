package com.lanfileshare.app.ui

enum class PreviewKind {
    IMAGE,
    TEXT,
    OFFICE_UNSUPPORTED,
    OTHER_UNSUPPORTED
}

/**
 * 双端严格统一预览范围：仅文字类文档与图片支持直接查看；Office 套件、PDF、音视频均不内置预览。
 */
object PreviewClassifier {
    private val imageExts = setOf("jpg", "jpeg", "png", "gif", "webp", "svg", "bmp")
    private val textExts = setOf(
        "txt", "md", "markdown", "json", "yaml", "yml", "xml", "ini", "conf", "cfg",
        "log", "csv", "tsv", "sql", "sh", "bash", "ps1", "bat", "go", "js", "ts",
        "kt", "kts", "java", "py", "c", "h", "cpp", "rs", "php", "html", "css", "toml"
    )
    private val officeExts = setOf("doc", "docx", "xls", "xlsx", "ppt", "pptx", "odt", "ods", "odp")

    fun classify(fileName: String): PreviewKind {
        val ext = fileName.substringAfterLast('.', "").lowercase()
        return when {
            ext in imageExts -> PreviewKind.IMAGE
            ext in textExts -> PreviewKind.TEXT
            ext in officeExts -> PreviewKind.OFFICE_UNSUPPORTED
            else -> PreviewKind.OTHER_UNSUPPORTED
        }
    }

    fun isDirectPreviewSupported(fileName: String): Boolean {
        val kind = classify(fileName)
        return kind == PreviewKind.IMAGE || kind == PreviewKind.TEXT
    }
}
