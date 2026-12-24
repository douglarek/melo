package dev.mygo

import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.content.pm.ShortcutInfo
import android.content.pm.ShortcutManager
import android.graphics.drawable.Icon
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.os.Build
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
            "edgeSwipe" -> {
                val enabled = args.optBoolean("enabled", false)
                val width = args.optDouble("width", 300.0).toFloat()
                if (EdgeSwipe.set(PluginHost.activity, enabled, width)) {
                    reply.success(null)
                } else {
                    reply.failure(PluginFailure("NoActivity", "the app's view is not ready"))
                }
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
                runCatching {
                    AppControlHost.installAPK(PluginHost.context, path)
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
                .setIcon(Icon.createWithResource(context, context.applicationInfo.icon))
                .setIntent(intent)
                .build()
            list.add(info)
        }
        runCatching { sm.dynamicShortcuts = list }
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
            val intent = Intent(context, MyGoActivity::class.java).apply {
                action = "dev.mygo.INSTALL_STATUS"
                flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
            }
            val flags = PendingIntent.FLAG_UPDATE_CURRENT or if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                PendingIntent.FLAG_MUTABLE
            } else {
                0
            }
            val pi = PendingIntent.getActivity(context, sessionId, intent, flags)
            session.commit(pi.intentSender)
        }
    }
}
