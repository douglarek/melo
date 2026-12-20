package dev.mygo

import android.webkit.CookieManager
import android.webkit.WebStorage
import org.json.JSONObject

class WebCookiesPlugin : MyGoPlugin {
    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        when (method) {
            "cookies" -> {
                val url = args.optString("url")
                val cookies = CookieManager.getInstance().getCookie(url) ?: ""
                reply.success(JSONObject().put("cookies", cookies))
            }
            "clear" -> {
                CookieManager.getInstance().removeAllCookies {
                    WebStorage.getInstance().deleteAllData()
                    reply.success(null)
                }
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }
}
