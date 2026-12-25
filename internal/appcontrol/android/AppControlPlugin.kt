package dev.mygo

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.content.pm.ShortcutInfo
import android.content.pm.ShortcutManager
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Path
import android.graphics.drawable.Icon
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.view.HapticFeedbackConstants
import android.window.OnBackInvokedCallback
import android.window.OnBackInvokedDispatcher
import org.json.JSONObject
import java.io.File
import java.io.FileInputStream

class AppControlPlugin : MyGoPlugin {
    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        AppControlHost.ensureNetworkCallback(PluginHost.context)
        when (method) {
            "background" -> {
                val a = PluginHost.activity
                if (a == null) {
                    reply.failure(PluginFailure("NoActivity", "the app has no activity"))
                    return
                }
                a.moveTaskToBack(true)
                reply.success(null)
            }
            "haptic" -> {
                val view = PluginHost.activity?.window?.decorView
                if (view != null) {
                    val code = when (args.optString("kind")) {
                        "confirm" -> if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                            HapticFeedbackConstants.CONFIRM
                        } else {
                            HapticFeedbackConstants.VIRTUAL_KEY
                        }
                        "longPress" -> HapticFeedbackConstants.LONG_PRESS
                        else -> HapticFeedbackConstants.CLOCK_TICK
                    }
                    view.post { view.performHapticFeedback(code) }
                }
                reply.success(null)
            }
            "predictiveBack" -> {
                AppControlHost.setPredictiveBack(PluginHost.activity, args.optBoolean("enabled", false))
                reply.success(null)
            }
            "shortcuts" -> {
                AppControlHost.setShortcuts(PluginHost.context, args.optJSONArray("items"))
                reply.success(null)
            }
            "launchRoute" -> {
                val route = AppControlHost.consumeLaunchRoute(PluginHost.activity)
                reply.success(JSONObject().put("route", route))
            }
            "installAPK" -> {
                val path = args.optString("path")
                if (path.isEmpty()) {
                    reply.failure(PluginFailure("InvalidArg", "empty APK path"))
                    return
                }
                val ctx = PluginHost.context
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && !ctx.packageManager.canRequestPackageInstalls()) {
                    runCatching {
                        val permIntent = Intent(
                            Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                            Uri.parse("package:${ctx.packageName}"),
                        ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                        (PluginHost.activity ?: ctx).startActivity(permIntent)
                    }
                    reply.failure(PluginFailure("NeedInstallPermission", "NeedInstallPermission"))
                    return
                }
                runCatching {
                    AppControlHost.installAPK(ctx, path)
                }.onSuccess {
                    reply.success(null)
                }.onFailure { e ->
                    reply.failure(PluginFailure("Install", e.message ?: e.toString()))
                }
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }
}

internal object AppControlHost {
    private const val PLUGIN = "appcontrol"
    private const val EXTRA_ROUTE = "melo_route"
    private var networkRegistered = false
    private var backCallback: Any? = null
    private var backEnabled = false

    fun ensureNetworkCallback(context: Context) {
        if (networkRegistered || Build.VERSION.SDK_INT < Build.VERSION_CODES.N) {
            return
        }
        val cm = context.applicationContext.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return
        runCatching {
            cm.registerDefaultNetworkCallback(object : ConnectivityManager.NetworkCallback() {
                override fun onAvailable(network: Network) {
                    PluginHost.emit(PLUGIN, "network", JSONObject().put("online", true))
                }

                override fun onLost(network: Network) {
                    val active = cm.activeNetwork
                    val caps = if (active != null) cm.getNetworkCapabilities(active) else null
                    val online = caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) == true
                    if (!online) {
                        PluginHost.emit(PLUGIN, "network", JSONObject().put("online", false))
                    }
                }
            })
            networkRegistered = true
        }
    }

    fun setPredictiveBack(activity: android.app.Activity?, enabled: Boolean) {
        if (activity == null || Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) {
            return
        }
        if (enabled == backEnabled) {
            return
        }
        val dispatcher = activity.onBackInvokedDispatcher
        if (enabled) {
            val cb = OnBackInvokedCallback {
                PluginHost.emit(PLUGIN, "back", null)
            }
            dispatcher.registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT, cb)
            backCallback = cb
            backEnabled = true
        } else {
            (backCallback as? OnBackInvokedCallback)?.let {
                dispatcher.unregisterOnBackInvokedCallback(it)
            }
            backCallback = null
            backEnabled = false
        }
    }

    fun setShortcuts(context: Context, items: org.json.JSONArray?) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.N_MR1 || items == null) {
            return
        }
        val sm = context.getSystemService(ShortcutManager::class.java) ?: return
        val list = mutableListOf<ShortcutInfo>()
        for (i in 0 until minOf(items.length(), 4)) {
            val obj = items.optJSONObject(i) ?: continue
            val id = obj.optString("id")
            val label = obj.optString("label")
            if (id.isEmpty() || label.isEmpty()) continue
            val intent = Intent(context, MyGoActivity::class.java).apply {
                action = Intent.ACTION_VIEW
                putExtra(EXTRA_ROUTE, id)
                flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
            }
            val info = ShortcutInfo.Builder(context, id)
                .setShortLabel(label)
                .setLongLabel(label)
                .setIcon(shortcutIcon(context, id))
                .setIntent(intent)
                .build()
            list.add(info)
        }
        runCatching { sm.dynamicShortcuts = list }
    }

    private fun shortcutIcon(context: Context, id: String): Icon {
        val size = maxOf(96, (context.resources.displayMetrics.density * 48).toInt())
        val bitmap = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        val s = size.toFloat()
        val bgPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.FILL
            color = if (id == "liked") Color.rgb(124, 27, 42) else Color.rgb(16, 11, 13)
        }
        canvas.drawCircle(s / 2f, s / 2f, s * 0.46f, bgPaint)

        val fgPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.WHITE
            strokeWidth = s * 0.065f
            strokeCap = Paint.Cap.ROUND
            strokeJoin = Paint.Join.ROUND
        }
        when (id) {
            "liked" -> {
                fgPaint.style = Paint.Style.FILL
                val heart = Path().apply {
                    moveTo(s * 0.50f, s * 0.72f)
                    cubicTo(s * 0.24f, s * 0.55f, s * 0.24f, s * 0.30f, s * 0.38f, s * 0.30f)
                    cubicTo(s * 0.44f, s * 0.30f, s * 0.48f, s * 0.34f, s * 0.50f, s * 0.39f)
                    cubicTo(s * 0.52f, s * 0.34f, s * 0.56f, s * 0.30f, s * 0.62f, s * 0.30f)
                    cubicTo(s * 0.76f, s * 0.30f, s * 0.76f, s * 0.55f, s * 0.50f, s * 0.72f)
                    close()
                }
                canvas.drawPath(heart, fgPaint)
            }
            "charts" -> {
                fgPaint.style = Paint.Style.STROKE
                val trend = Path().apply {
                    moveTo(s * 0.25f, s * 0.62f)
                    lineTo(s * 0.42f, s * 0.44f)
                    lineTo(s * 0.54f, s * 0.54f)
                    lineTo(s * 0.74f, s * 0.34f)
                }
                canvas.drawPath(trend, fgPaint)
                val arrow = Path().apply {
                    moveTo(s * 0.59f, s * 0.34f)
                    lineTo(s * 0.74f, s * 0.34f)
                    lineTo(s * 0.74f, s * 0.49f)
                }
                canvas.drawPath(arrow, fgPaint)
            }
            "library" -> {
                fgPaint.style = Paint.Style.STROKE
                canvas.drawRoundRect(s * 0.30f, s * 0.26f, s * 0.70f, s * 0.74f, s * 0.05f, s * 0.05f, fgPaint)
                canvas.drawLine(s * 0.41f, s * 0.42f, s * 0.59f, s * 0.42f, fgPaint)
                canvas.drawLine(s * 0.41f, s * 0.55f, s * 0.59f, s * 0.55f, fgPaint)
            }
            else -> {
                return Icon.createWithResource(context, context.applicationInfo.icon)
            }
        }
        return Icon.createWithBitmap(bitmap)
    }

    fun consumeLaunchRoute(activity: android.app.Activity?): String {
        val intent = activity?.intent ?: return ""
        val route = intent.getStringExtra(EXTRA_ROUTE) ?: return ""
        intent.removeExtra(EXTRA_ROUTE)
        return route
    }

    fun installAPK(context: Context, path: String) {
        val file = File(path)
        require(file.exists() && file.length() > 0) { "APK file missing" }
        val installer = context.packageManager.packageInstaller
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            params.setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_REQUIRED)
        }
        val sessionId = installer.createSession(params)
        installer.openSession(sessionId).use { session ->
            FileInputStream(file).use { input ->
                session.openWrite("melo-update.apk", 0, file.length()).use { out ->
                    input.copyTo(out)
                    session.fsync(out)
                }
            }
            val intent = Intent(context, InstallStatusReceiver::class.java).apply {
                action = "dev.mygo.INSTALL_STATUS"
                putExtra("apk_path", path)
            }
            val flags = PendingIntent.FLAG_UPDATE_CURRENT or if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                PendingIntent.FLAG_MUTABLE
            } else {
                0
            }
            val pi = PendingIntent.getBroadcast(context, sessionId, intent, flags)
            session.commit(pi.intentSender)
        }
    }
}

/**
 * Receives PackageInstaller session callbacks. Android delivers
 * STATUS_PENDING_USER_ACTION with the real confirmation Intent in EXTRA_INTENT;
 * starting that Intent pops up the system update confirmation dialog.
 */
class InstallStatusReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)
        val apkPath = intent.getStringExtra("apk_path")
        when (status) {
            PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                val confirm = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    intent.getParcelableExtra(Intent.EXTRA_INTENT, Intent::class.java)
                } else {
                    @Suppress("DEPRECATION")
                    intent.getParcelableExtra(Intent.EXTRA_INTENT)
                }
                if (confirm != null) {
                    runCatching {
                        context.startActivity(confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                    }.onFailure { e ->
                        PluginHost.emit(
                            "appcontrol",
                            "installStatus",
                            JSONObject().put("ok", false).put("message", e.message ?: "OpenInstallerFailed"),
                        )
                    }
                } else {
                    PluginHost.emit(
                        "appcontrol",
                        "installStatus",
                        JSONObject().put("ok", false).put("message", "NoConfirmIntent"),
                    )
                }
            }
            PackageInstaller.STATUS_SUCCESS -> {
                if (!apkPath.isNullOrEmpty()) {
                    runCatching { File(apkPath).delete() }
                }
                PluginHost.emit("appcontrol", "installStatus", JSONObject().put("ok", true))
            }
            else -> {
                val msg = intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE) ?: "code $status"
                PluginHost.emit(
                    "appcontrol",
                    "installStatus",
                    JSONObject().put("ok", false).put("message", msg),
                )
            }
        }
    }
}
