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
import dev.mygo.PluginHost

fun makeWidgets(): Widgets = AndroidWidgets()

private class AndroidWidgets : Widgets {
    override fun update(state: State) {
        val ctx = PluginHost.context
        WidgetStore.save(state)
        WidgetRenderer.updateAll(ctx)
    }

    override fun clear() {
        val ctx = PluginHost.context
        WidgetStore.clear()
        WidgetRenderer.updateAll(ctx)
    }
}

internal object WidgetStore {
    @Volatile
    var current: State? = null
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
    private var lastBgSmall: Bitmap? = null
    private var lastBgMedium: Bitmap? = null
    private var lastBgSquare: Bitmap? = null

    fun roundedCover(kind: String): Bitmap? = when (kind) {
        "small" -> lastRoundedSmall
        "medium" -> lastRoundedMedium
        else -> lastRoundedSquare
    }

    fun roundedBg(kind: String): Bitmap? = when (kind) {
        "small" -> lastBgSmall
        "medium" -> lastBgMedium
        else -> lastBgSquare
    }

    @Synchronized
    fun save(state: State) {
        current = state
        val bytes = state.artwork
        if (bytes.isEmpty()) {
            coverBitmap = null
            lastArtworkBytes = null
            lastRoundedSmall = null
            lastRoundedMedium = null
            lastRoundedSquare = null
            lastBgSmall = null
            lastBgMedium = null
            lastBgSquare = null
            tintColor = Color.rgb(28, 28, 34)
            return
        }
        val prevArt = lastArtworkBytes
        if (prevArt != null && prevArt.contentEquals(bytes) && coverBitmap != null) {
            return
        }
        lastArtworkBytes = bytes.copyOf()
        val bmp = decodeDownsampled(bytes, 384)
        coverBitmap = bmp
        val tint = if (bmp != null) computeTonalBg(bmp) else Color.rgb(28, 28, 34)
        tintColor = tint
        lastBgSmall = WidgetRenderer.roundedColorBitmap(480, 108, 22f * 1.5f, tint)
        lastBgMedium = WidgetRenderer.roundedColorBitmap(480, 200, 26f * 1.5f, tint)
        lastBgSquare = WidgetRenderer.roundedColorBitmap(240, 240, 28f * 1.5f, tint)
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
    fun clear() {
        current = null
        coverBitmap = null
        lastArtworkBytes = null
        lastRoundedSmall = null
        lastRoundedMedium = null
        lastRoundedSquare = null
        lastBgSmall = null
        lastBgMedium = null
        lastBgSquare = null
        tintColor = Color.rgb(28, 28, 34)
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

        val bgBmp = WidgetStore.roundedBg(kind)
        if (bgBmp != null && hasTrack) {
            views.setImageViewBitmap(R.id.widget_bg, bgBmp)
        } else {
            views.setImageViewResource(R.id.widget_bg, R.drawable.melo_widget_bg)
        }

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

    internal fun roundedColorBitmap(w: Int, h: Int, radius: Float, color: Int): Bitmap {
        val out = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(out)
        val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply { this.color = color }
        canvas.drawRoundRect(RectF(0f, 0f, w.toFloat(), h.toFloat()), radius, radius, paint)
        return out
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
 * Routes home-screen widget button taps. When no track is loaded in memory
 * (for example after process death), it opens Melo instead of starting
 * MediaPlaybackService without a notification, which crashes on Android 12+.
 */
class MeloWidgetActionReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val action = intent.action ?: return
        if (WidgetStore.current == null) {
            runCatching { context.startActivity(WidgetRenderer.openAppIntent(context)) }
            return
        }
        val serviceIntent = Intent().apply {
            setClassName(context, WidgetRenderer.SERVICE_CLASS)
            this.action = action
        }
        runCatching { context.startForegroundService(serviceIntent) }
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
