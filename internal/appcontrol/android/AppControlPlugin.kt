package dev.mygo

import org.json.JSONObject

class AppControlPlugin : MyGoPlugin {
    override fun call(method: String, args: JSONObject, reply: PluginReply) {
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
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }
}
