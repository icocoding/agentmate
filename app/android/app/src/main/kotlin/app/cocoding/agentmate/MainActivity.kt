package app.cocoding.agentmate

import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.pdf.PdfRenderer
import android.os.ParcelFileDescriptor
import io.flutter.plugin.common.MethodCall
import java.io.File
import android.Manifest
import android.app.Activity
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.provider.OpenableColumns
import java.io.ByteArrayOutputStream
import java.util.concurrent.Executors
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

class MainActivity : FlutterActivity() {
    private val worker = Executors.newSingleThreadExecutor()
    private var attachment: MethodChannel.Result? = null
    private var approvalPermission: MethodChannel.Result? = null

    override fun configureFlutterEngine(engine: FlutterEngine) {
        super.configureFlutterEngine(engine)
        val state by lazy { PrivateDeviceState(applicationContext) }
        MethodChannel(engine.dartExecutor.binaryMessenger, "link.agentmate.companion/private")
            .setMethodCallHandler { call, result ->
                try {
                    when (call.method) {
                        "appInfo" -> {
                            val info = packageManager.getPackageInfo(packageName, PackageManager.PackageInfoFlags.of(0))
                            result.success(mapOf(
                                "version" to (info.versionName ?: ""),
                                "build" to info.longVersionCode.toString(),
                                "identifier" to packageName,
                                "system" to "Android ${Build.VERSION.RELEASE}",
                                "device" to Build.MODEL
                            ))
                        }
                        "requestApprovalNotifications" -> {
                            if (approvalPermission == null &&
                                checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
                            ) {
                                approvalPermission = result
                                requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 623)
                            } else {
                                result.success(null)
                            }
                        }
                        "showApprovalNotification" -> {
                            val id = call.argument<String>("id")
                            val title = call.argument<String>("title")
                            val body = call.argument<String>("body")
                            if (id != null && title != null && body != null &&
                                checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
                            ) {
                                showApprovalNotification(id, title, body)
                            }
                            result.success(null)
                        }
                        "openMessageLink" -> openMessageLink(call.arguments as? String, result)
                        "readState" -> result.success(state.read())
                        "writeState" -> {
                            state.write(call.arguments as String)
                            result.success(null)
                        }
                        "renderAttachmentPdfPage" -> renderAttachmentPdfPage(call, result)
                        "pickAttachment" -> pickAttachment(call.arguments == true, result)
                        else -> result.notImplemented()
                    }
                } catch (error: Exception) {
                    result.error("STORAGE_FAILED", null, null)
                }
            }
    }
    override fun onRequestPermissionsResult(
        requestCode: Int, permissions: Array<out String>, grantResults: IntArray
    ) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (requestCode == 623) {
            approvalPermission?.success(null)
            approvalPermission = null
        }
    }

    private fun showApprovalNotification(threadId: String, title: String, body: String) {
        val manager = getSystemService(NotificationManager::class.java)
        val channelId = "codex_approvals"
        manager.createNotificationChannel(
            NotificationChannel(channelId, title, NotificationManager.IMPORTANCE_HIGH)
        )
        val showApp = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP
        }
        val content = PendingIntent.getActivity(this, 0, showApp, PendingIntent.FLAG_IMMUTABLE)
        val notice = Notification.Builder(this, channelId)
            .setSmallIcon(android.R.drawable.ic_dialog_info)
            .setContentTitle(title)
            .setContentText(body)
            .setVisibility(Notification.VISIBILITY_PRIVATE)
            .setContentIntent(content)
            .setAutoCancel(true)
            .build()
        manager.notify(threadId, 1, notice)
    }

    private fun openMessageLink(address: String?, result: MethodChannel.Result) {
        try {
            val uri = Uri.parse(requireNotNull(address))
            require(uri.scheme in setOf("http", "https") && !uri.host.isNullOrEmpty())
            require(uri.userInfo == null)
            startActivity(Intent(Intent.ACTION_VIEW, uri))
            result.success(null)
        } catch (_: Exception) {
            result.error("LINK_UNAVAILABLE", null, null)
        }
    }

    private fun renderAttachmentPdfPage(call: MethodCall, result: MethodChannel.Result) {
        val bytes = call.argument<ByteArray>("bytes")
        val index = call.argument<Int>("page")
        if (bytes == null || bytes.isEmpty() || bytes.size > 8 * 1024 * 1024 || index == null || index < 0) {
            result.error("FILE_UNAVAILABLE", null, null)
            return
        }
        worker.execute {
            val preview = runCatching {
                val file = File.createTempFile("preview-", ".pdf", cacheDir)
                try {
                    file.writeBytes(bytes)
                    val descriptor = ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY)
                    val renderer = try {
                        PdfRenderer(descriptor)
                    } catch (error: Exception) {
                        descriptor.close()
                        throw error
                    }
                    renderer.use {
                        it.openPage(index).use { page ->
                            val scale = 1600.0 / maxOf(page.width, page.height).coerceAtLeast(1)
                            val bitmap = Bitmap.createBitmap(
                                (page.width * scale).toInt().coerceAtLeast(1),
                                (page.height * scale).toInt().coerceAtLeast(1),
                                Bitmap.Config.ARGB_8888
                            )
                            try {
                                bitmap.eraseColor(Color.WHITE)
                                page.render(bitmap, null, null, PdfRenderer.Page.RENDER_MODE_FOR_DISPLAY)
                                val output = ByteArrayOutputStream()
                                bitmap.compress(Bitmap.CompressFormat.JPEG, 90, output)
                                mapOf("count" to it.pageCount, "image" to output.toByteArray())
                            } finally {
                                bitmap.recycle()
                            }
                        }
                    }
                } finally {
                    file.delete()
                }
            }
            runOnUiThread {
                preview.fold(result::success) { result.error("FILE_UNAVAILABLE", null, null) }
            }
        }
    }

    @Suppress("DEPRECATION")
    private fun pickAttachment(photo: Boolean, result: MethodChannel.Result) {
        if (attachment != null) {
            result.error("ATTACHMENT_UNAVAILABLE", null, null)
            return
        }
        val intent = Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
            addCategory(Intent.CATEGORY_OPENABLE)
            type = if (photo) "image/*" else "*/*"
        }
        try {
            attachment = result
            startActivityForResult(intent, PICK_ATTACHMENT)
        } catch (_: ActivityNotFoundException) {
            attachment = null
            result.error("ATTACHMENT_UNAVAILABLE", null, null)
        }
    }

    @Deprecated("Receives the system document picker result")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode != PICK_ATTACHMENT) return
        val result = attachment ?: return
        attachment = null
        val uri = data?.data
        if (resultCode != Activity.RESULT_OK || uri == null) {
            result.success(null)
            return
        }
        worker.execute {
            try {
                val name = contentResolver.query(
                    uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null
                )?.use { cursor -> if (cursor.moveToFirst()) cursor.getString(0) else null }
                val stream = requireNotNull(contentResolver.openInputStream(uri))
                val bytes = stream.use { input ->
                    val output = ByteArrayOutputStream()
                    val buffer = ByteArray(8192)
                    while (true) {
                        val count = input.read(buffer)
                        if (count < 0) break
                        if (output.size() + count > ATTACHMENT_LIMIT) {
                            result.error("ATTACHMENT_SIZE", null, null)
                            return@execute
                        }
                        output.write(buffer, 0, count)
                    }
                    output.toByteArray()
                }
                require(bytes.isNotEmpty())
                result.success(mapOf("name" to (name ?: "attachment"), "bytes" to bytes))
            } catch (_: Exception) {
                result.error("ATTACHMENT_UNAVAILABLE", null, null)
            }
        }
    }

    override fun onDestroy() {
        attachment?.success(null)
        attachment = null
        worker.shutdown()
        super.onDestroy()
    }

    private companion object {
        const val PICK_ATTACHMENT = 794
        const val ATTACHMENT_LIMIT = 8 * 1024 * 1024
    }
}
