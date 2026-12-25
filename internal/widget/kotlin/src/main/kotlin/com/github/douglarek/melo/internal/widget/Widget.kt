package com.github.douglarek.melo.internal.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.BitmapShader
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Matrix
import android.graphics.Paint
import android.graphics.RectF
import android.graphics.Shader
import android.widget.RemoteViews
import dev.mygo.HostImpl
import dev.mygo.PluginHost
import java.io.File

fun makeWidgets(): Widgets = AndroidWidgets()

private class AndroidWidgets : Widgets {
    override fun update(state: State) {
        val ctx = PluginHost.context
        WidgetStore.save(ctx, state)
        WidgetRenderer.updateAll(ctx)
    }

    override fun clear() {
        val ctx = PluginHost.context
        WidgetStore.clear(ctx)
        WidgetRenderer.updateAll(ctx)
    }

    override fun takePendingAction(): String = WidgetStore.takePendingAction(PluginHost.context)
}

internal object WidgetStore {
    private const val PREFS = "melo_widget"
    private const val KEY_TITLE = "title"
    private const val KEY_ARTIST = "artist"
    private const val KEY_PLAYING = "playing"
    private const val KEY_LIKED = "liked"
    private const val KEY_DURATION_MS = "durationMs"
    private const val KEY_POSITION_MS = "positionMs"
    private const val KEY_HAS_ARTWORK = "hasArtwork"
    private const val KEY_PENDING_ACTION = "pendingAction"
    private const val ARTWORK_FILE = "melo_widget_cover"

    @Volatile
    var current: State? = null
        private set

    // Whether Go has written the current state in this process, rather than
    // this object restoring it from disk after the process died.
    @Volatile
    var live: Boolean = false
        private set

    @Volatile
    var coverBitmap: Bitmap? = null
        private set

    @Volatile
    var tintColor: Int = Color.rgb(28, 28, 34)
        private set

    private var lastArtworkBytes: ByteArray? = null
    private var lastRoundedSmall: Bitmap? = null
    private var lastRoundedMedium: Bitmap? = null
    private var lastRoundedSquare: Bitmap? = null

    fun roundedCover(kind: String): Bitmap? = when (kind) {
        "small" -> lastRoundedSmall
        "medium" -> lastRoundedMedium
        else -> lastRoundedSquare
    }

    private fun prefs(context: Context) = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    @Synchronized
    fun save(context: Context, state: State) {
        current = state
        live = true
        val bytes = state.artwork
        val prevArt = lastArtworkBytes
        val artworkChanged = prevArt == null || !prevArt.contentEquals(bytes)
        if (artworkChanged) {
            applyArtwork(bytes)
        }
        persist(context, state, artworkChanged)
    }

    private fun applyArtwork(bytes: ByteArray) {
        lastArtworkBytes = bytes.copyOf()
        if (bytes.isEmpty()) {
            coverBitmap = null
            lastRoundedSmall = null
            lastRoundedMedium = null
            lastRoundedSquare = null
            tintColor = Color.rgb(28, 28, 34)
            return
        }
        val bmp = decodeDownsampled(bytes, 384)
        coverBitmap = bmp
        val tint = if (bmp != null) computeTonalBg(bmp) else Color.rgb(28, 28, 34)
        tintColor = tint
        if (bmp != null) {
            lastRoundedSmall = WidgetRenderer.roundedCenterCrop(bmp, 128, 128, 28f)
            lastRoundedMedium = WidgetRenderer.roundedCenterCrop(bmp, 224, 224, 42f)
            lastRoundedSquare = WidgetRenderer.roundedCenterCrop(bmp, 360, 360, 56f)
        } else {
            lastRoundedSmall = null
            lastRoundedMedium = null
            lastRoundedSquare = null
        }
    }

    @Synchronized
    fun load(context: Context): State? {
        current?.let { return it }
        val p = prefs(context)
        val title = p.getString(KEY_TITLE, null) ?: return null
        val artwork = if (p.getBoolean(KEY_HAS_ARTWORK, false)) {
            runCatching { File(context.filesDir, ARTWORK_FILE).readBytes() }.getOrDefault(ByteArray(0))
        } else {
            ByteArray(0)
        }
        val state = State(
            title = title,
            artist = p.getString(KEY_ARTIST, "").orEmpty(),
            artwork = artwork,
            playing = p.getBoolean(KEY_PLAYING, false),
            liked = p.getBoolean(KEY_LIKED, false),
            durationMs = p.getLong(KEY_DURATION_MS, 0L),
            positionMs = p.getLong(KEY_POSITION_MS, 0L),
        )
        current = state
        live = false
        applyArtwork(artwork)
        return state
    }

    @Synchronized
    fun clear(context: Context) {
        current = null
        live = false
        coverBitmap = null
        lastArtworkBytes = null
        lastRoundedSmall = null
        lastRoundedMedium = null
        lastRoundedSquare = null
        tintColor = Color.rgb(28, 28, 34)
        runCatching { prefs(context).edit().clear().apply() }
        runCatching { File(context.filesDir, ARTWORK_FILE).delete() }
    }

    private fun persist(context: Context, state: State, artworkChanged: Boolean) {
        if (artworkChanged) {
            val file = File(context.filesDir, ARTWORK_FILE)
            runCatching {
                if (state.artwork.isEmpty()) {
                    file.delete()
                } else {
                    val tmp = File(context.filesDir, "$ARTWORK_FILE.tmp")
                    tmp.writeBytes(state.artwork)
                    if (!tmp.renameTo(file)) {
                        tmp.copyTo(file, overwrite = true)
                        tmp.delete()
                    }
                }
            }
        }
        prefs(context).edit()
            .putString(KEY_TITLE, state.title)
            .putString(KEY_ARTIST, state.artist)
            .putBoolean(KEY_PLAYING, state.playing)
            .putBoolean(KEY_LIKED, state.liked)
            .putLong(KEY_DURATION_MS, state.durationMs)
            .putLong(KEY_POSITION_MS, state.positionMs)
            .putBoolean(KEY_HAS_ARTWORK, state.artwork.isNotEmpty())
            .apply()
    }

    @Synchronized
    fun queueAction(context: Context, action: String) {
        val name = action.substringAfterLast('.').lowercase()
        if (name !in setOf("play", "pause", "next", "previous", "like")) {
            return
        }
        prefs(context).edit().putString(KEY_PENDING_ACTION, name).apply()
    }

    @Synchronized
    fun takePendingAction(context: Context): String {
        val p = prefs(context)
        val action = p.getString(KEY_PENDING_ACTION, "").orEmpty()
        if (action.isNotEmpty()) {
            p.edit().remove(KEY_PENDING_ACTION).apply()
        }
        return action
    }

    @Synchronized
    fun clearPendingAction(context: Context) {
        prefs(context).edit().remove(KEY_PENDING_ACTION).apply()
    }

    private fun decodeDownsampled(bytes: ByteArray, maxPx: Int): Bitmap? = runCatching {
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
        var sample = 1
        val largest = maxOf(bounds.outWidth, bounds.outHeight)
        while (largest / sample > maxPx * 2) {
            sample *= 2
        }
        BitmapFactory.decodeByteArray(
            bytes,
            0,
            bytes.size,
            BitmapFactory.Options().apply { inSampleSize = sample },
        )
    }.getOrNull()

    private fun computeTonalBg(bmp: Bitmap): Int {
        val w = bmp.width
        val h = bmp.height
        val stepX = maxOf(1, w / 8)
        val stepY = maxOf(1, h / 8)
        var r = 0L
        var g = 0L
        var b = 0L
        var n = 0L
        var y = 0
        while (y < h) {
            var x = 0
            while (x < w) {
                val px = bmp.getPixel(x, y)
                r += Color.red(px)
                g += Color.green(px)
                b += Color.blue(px)
                n++
                x += stepX
            }
            y += stepY
        }
        if (n == 0L) return Color.rgb(28, 28, 34)
        // Blend 32% cover hue into dark tonal surface #1C1C22 for crisp text contrast.
        val mix = 0.32f
        val tr = (28 * (1 - mix) + (r / n) * mix).toInt().coerceIn(0, 255)
        val tg = (28 * (1 - mix) + (g / n) * mix).toInt().coerceIn(0, 255)
        val tb = (34 * (1 - mix) + (b / n) * mix).toInt().coerceIn(0, 255)
        return Color.rgb(tr, tg, tb)
    }
}

internal object WidgetRenderer {
    internal const val SERVICE_CLASS = "dev.mygo.MediaPlaybackService"
    internal const val ACTIVITY_CLASS = "dev.mygo.MyGoActivity"

    internal const val ACTION_START = "dev.mygo.mediasession.START"
    internal const val ACTION_PLAY = "dev.mygo.mediasession.PLAY"
    internal const val ACTION_PAUSE = "dev.mygo.mediasession.PAUSE"
    internal const val ACTION_NEXT = "dev.mygo.mediasession.NEXT"
    internal const val ACTION_PREVIOUS = "dev.mygo.mediasession.PREVIOUS"
    internal const val ACTION_LIKE = "dev.mygo.mediasession.LIKE"

    fun updateAll(context: Context) {
        val mgr = AppWidgetManager.getInstance(context) ?: return
        updateProvider(context, mgr, MeloWidgetSmallProvider::class.java, R.layout.melo_widget_small, kind = "small")
        updateProvider(context, mgr, MeloWidgetMediumProvider::class.java, R.layout.melo_widget_medium, kind = "medium")
        updateProvider(context, mgr, MeloWidgetSquareProvider::class.java, R.layout.melo_widget_square, kind = "square")
    }

    fun updateProvider(
        context: Context,
        mgr: AppWidgetManager,
        provider: Class<out AppWidgetProvider>,
        layoutId: Int,
        kind: String,
    ) {
        val ids = mgr.getAppWidgetIds(ComponentName(context, provider))
        if (ids.isEmpty()) return
        WidgetStore.load(context)
        val views = buildViews(context, layoutId, kind)
        for (id in ids) {
            mgr.updateAppWidget(id, views)
        }
    }

    private fun buildViews(context: Context, layoutId: Int, kind: String): RemoteViews {
        val views = RemoteViews(context.packageName, layoutId)
        val state = WidgetStore.current
        val hasTrack = state != null && state.title.isNotEmpty()
        val playing = state?.playing == true
        val liked = state?.liked == true

        val title = if (state != null && state.title.isNotEmpty()) state.title else context.getString(R.string.melo_widget_empty_title)
        val artist = if (state != null && state.title.isNotEmpty()) state.artist else context.getString(R.string.melo_widget_empty_artist)

        views.setTextViewText(R.id.widget_title, title)
        views.setTextViewText(R.id.widget_artist, artist)
        views.setImageViewResource(
            R.id.widget_play,
            if (playing) R.drawable.ic_melo_pause else R.drawable.ic_melo_play,
        )

        views.setImageViewResource(R.id.widget_bg, R.drawable.melo_widget_bg_tintable)
        views.setInt(R.id.widget_bg, "setColorFilter", WidgetStore.tintColor)

        val cover = WidgetStore.roundedCover(kind)
        if (cover != null && hasTrack) {
            views.setImageViewBitmap(R.id.widget_cover, cover)
        } else {
            views.setImageViewResource(R.id.widget_cover, R.drawable.ic_melo_cover_placeholder)
        }

        if (kind == "small" || kind == "medium") {
            val dur = state?.durationMs ?: 0L
            val pos = state?.positionMs ?: 0L
            val progress = if (dur > 0L) ((pos * 1000L) / dur).toInt().coerceIn(0, 1000) else 0
            views.setProgressBar(R.id.widget_progress, 1000, progress, false)
            views.setOnClickPendingIntent(R.id.widget_prev, actionPI(context, ACTION_PREVIOUS, 101))
            views.setOnClickPendingIntent(R.id.widget_next, actionPI(context, ACTION_NEXT, 103))
        }

        if (kind == "medium" || kind == "square") {
            views.setImageViewResource(
                R.id.widget_like,
                if (liked) R.drawable.ic_melo_heart_fill else R.drawable.ic_melo_heart,
            )
            views.setOnClickPendingIntent(R.id.widget_like, actionPI(context, ACTION_LIKE, 104))
        }

        val playAction = if (playing) ACTION_PAUSE else ACTION_PLAY
        views.setOnClickPendingIntent(R.id.widget_play, actionPI(context, playAction, 102))

        val openApp = openAppPI(context)
        views.setOnClickPendingIntent(R.id.widget_cover, openApp)
        views.setOnClickPendingIntent(R.id.widget_info, openApp)
        return views
    }

    internal fun openAppIntent(context: Context): Intent = Intent().apply {
        setClassName(context, ACTIVITY_CLASS)
        flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
    }

    private fun openAppPI(context: Context): PendingIntent {
        val intent = Intent().apply {
            setClassName(context, ACTIVITY_CLASS)
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        return PendingIntent.getActivity(
            context,
            100,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    private fun actionPI(context: Context, action: String, reqCode: Int): PendingIntent {
        val intent = Intent(context, MeloWidgetActionReceiver::class.java).apply {
            this.action = action
        }
        return PendingIntent.getBroadcast(
            context,
            reqCode,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    internal fun roundedCenterCrop(src: Bitmap, targetW: Int, targetH: Int, radius: Float): Bitmap {
        val out = Bitmap.createBitmap(targetW, targetH, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(out)
        val shader = BitmapShader(src, Shader.TileMode.CLAMP, Shader.TileMode.CLAMP)
        val scale = maxOf(targetW.toFloat() / src.width, targetH.toFloat() / src.height)
        val dx = (targetW - src.width * scale) * 0.5f
        val dy = (targetH - src.height * scale) * 0.5f
        val matrix = Matrix().apply {
            setScale(scale, scale)
            postTranslate(dx, dy)
        }
        shader.setLocalMatrix(matrix)
        val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply { this.shader = shader }
        canvas.drawRoundRect(RectF(0f, 0f, targetW.toFloat(), targetH.toFloat()), radius, radius, paint)
        return out
    }
}

/**
 * Routes home-screen widget button taps. After process death, the last state
 * comes from disk and the player is restored headlessly; a control tapped in
 * that state is queued for Go to run once the session is back. With Go
 * already alive, the media service handles the action directly.
 */
class MeloWidgetActionReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val action = intent.action ?: return
        WidgetStore.load(context)
        if (WidgetStore.current == null) {
            openApp(context)
            return
        }
        if (WidgetStore.live) {
            // Go is in this process: the media service's usual command path
            // reaches the player without involving the activity.
            WidgetStore.clearPendingAction(context)
            if (!startService(context, action)) {
                openApp(context)
            }
            return
        }
        // The process is cold. Keep the pending control across the restore,
        // wake Go without an activity, and start a foreground service with a
        // short placeholder notification so Android does not reject the
        // widget's service start while Go is still starting.
        WidgetStore.queueAction(context, action)
        val started = runCatching {
            HostImpl.startHeadless(context)
            startService(context, WidgetRenderer.ACTION_START)
        }.getOrDefault(false)
        if (!started) {
            WidgetStore.clearPendingAction(context)
            openApp(context)
        }
    }

    private fun startService(context: Context, action: String): Boolean = runCatching {
        val serviceIntent = Intent().apply {
            setClassName(context, WidgetRenderer.SERVICE_CLASS)
            this.action = action
        }
        context.startForegroundService(serviceIntent)
    }.isSuccess

    private fun openApp(context: Context) {
        runCatching { context.startActivity(WidgetRenderer.openAppIntent(context)) }
    }
}

class MeloWidgetSmallProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, appWidgetManager: AppWidgetManager, appWidgetIds: IntArray) {
        WidgetRenderer.updateProvider(context, appWidgetManager, MeloWidgetSmallProvider::class.java, R.layout.melo_widget_small, "small")
    }
}

class MeloWidgetMediumProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, appWidgetManager: AppWidgetManager, appWidgetIds: IntArray) {
        WidgetRenderer.updateProvider(context, appWidgetManager, MeloWidgetMediumProvider::class.java, R.layout.melo_widget_medium, "medium")
    }
}

class MeloWidgetSquareProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, appWidgetManager: AppWidgetManager, appWidgetIds: IntArray) {
        WidgetRenderer.updateProvider(context, appWidgetManager, MeloWidgetSquareProvider::class.java, R.layout.melo_widget_square, "square")
    }
}
