package com.lanfileshare.app

import com.lanfileshare.app.ui.PreviewClassifier
import com.lanfileshare.app.ui.PreviewKind
import com.lanfileshare.app.updater.AppUpdater
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class AppUpdaterTest {

    @Test
    fun versionCodeComparisonWorks() {
        assertTrue(AppUpdater.isUpdateAvailable(10001, 10002))
        assertFalse(AppUpdater.isUpdateAvailable(10002, 10002))
        assertFalse(AppUpdater.isUpdateAvailable(10003, 10002))
    }

    @Test
    fun sha256VerificationDetectsValidAndCorruptedApk() {
        val tmp = File.createTempFile("lan-apk-test", ".apk")
        try {
            tmp.writeText("dummy-apk-payload-v1.0.1")
            val digest = AppUpdater.computeSha256(tmp)
            assertTrue(AppUpdater.verifySha256(tmp, digest))
            assertFalse(AppUpdater.verifySha256(tmp, "0000000000000000000000000000000000000000000000000000000000000000"))
        } finally {
            tmp.delete()
        }
    }

    @Test
    fun previewClassifierStrictlyAllowsTextAndImagesOnly() {
        assertEquals(PreviewKind.TEXT, PreviewClassifier.classify("notes.txt"))
        assertEquals(PreviewKind.TEXT, PreviewClassifier.classify("README.md"))
        assertEquals(PreviewKind.IMAGE, PreviewClassifier.classify("photo.JPG"))
        assertEquals(PreviewKind.OFFICE_UNSUPPORTED, PreviewClassifier.classify("report.docx"))
        assertEquals(PreviewKind.OFFICE_UNSUPPORTED, PreviewClassifier.classify("budget.xlsx"))
        assertEquals(PreviewKind.OFFICE_UNSUPPORTED, PreviewClassifier.classify("slides.pptx"))
        assertEquals(PreviewKind.OTHER_UNSUPPORTED, PreviewClassifier.classify("manual.pdf"))
        assertFalse(PreviewClassifier.isDirectPreviewSupported("report.docx"))
        assertFalse(PreviewClassifier.isDirectPreviewSupported("movie.mp4"))
        assertTrue(PreviewClassifier.isDirectPreviewSupported("diagram.png"))
    }
}
