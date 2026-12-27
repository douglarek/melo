package dev.mygo

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PorterDuff
import android.graphics.PorterDuffXfermode
import android.graphics.RectF
import android.graphics.drawable.Icon
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.media.MediaMetadata
import android.media.session.MediaSession
import android.media.session.PlaybackState
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import android.net.wifi.WifiManager
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.PowerManager
import android.util.Base64
import android.util.Log
import org.json.JSONObject
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicLong

/**
 * Shows what Melo plays in Android's media controls, the lock screen and
 * the notification shade, and keeps the app running through a
 * media-playback foreground service.
 */
class MediaSessionPlugin : MyGoPlugin {
    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        try {
            MediaPlayback.init(PluginHost.context)
            when (method) {
                "set" -> {
                    MediaPlayback.setMetadata(args)
                    reply.success(null)
                }
                "playback" -> {
                    MediaPlayback.setPlayback(args)
                    reply.success(null)
                }
                "clear" -> {
                    MediaPlayback.clear()
                    reply.success(null)
                }
                else -> reply.failure(PluginFailure("NoMethod", method))
            }
        } catch (e: Exception) {
            reply.failure(PluginFailure("Playback", e.message ?: e.toString()))
        }
    }
}

internal object MediaPlayback {
    private const val CHANNEL = "melo.playback"
    private const val NOTIFICATION_ID = 0x6d656c6f
    private const val TAG = "mygo"
    private const val PLUGIN = "mediasession"
    private const val MAX_ARTWORK_PX = 512
    private const val WAKE_LOCK_TIMEOUT_MS = 4L * 60L * 60L * 1000L
    private const val RESTORING_TIMEOUT_MS = 15_000L
    private const val ACTION_CUSTOM_LIKE = "dev.mygo.mediasession.TOGGLE_LIKE"

    private var app: Context? = null
    private var session: MediaSession? = null
    private var audioManager: AudioManager? = null
    private var art: Bitmap? = null
    private var defaultArt: Bitmap? = null
    private var title = ""
    private var artist = ""
    private var album = ""
    private var durationMs = 0L
    private var positionMs = 0L
    private var playing = false
    private var liked = false
    private var labelPrevious = "Previous"
    private var labelPlay = "Play"
    private var labelPause = "Pause"
    private var labelNext = "Next"
    private var labelLike = "Like"
    private var labelUnlike = "Unlike"
    private var lastNotifiedPlaying: Boolean? = null
    private var hasTrack = false
    private var serviceStarted = false
    private var askedNotifications = false
    private var focusRequest: AudioFocusRequest? = null
    // A temporary loss paused playback and Android should tell us when the
    // focus comes back, so playback can resume. A permanent loss never does.
    private var resumeOnFocusGain = false
    private var ducked = false
    private var wakeLock: PowerManager.WakeLock? = null
    private var wifiLock: WifiManager.WifiLock? = null
    private var noisyReceiverRegistered = false
    private var smallIcon: Icon? = null
    private val actionIcons = mutableMapOf<String, Icon>()

    internal fun isPlayingNow(): Boolean = playing
    internal fun currentTitle(): String = title
    internal fun currentArtist(): String = artist
    private val mainHandler = Handler(Looper.getMainLooper())
    private val artExecutor = Executors.newSingleThreadExecutor()
    private val artGen = AtomicLong(0)

    private val noisyReceiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context?, intent: Intent?) {
            if (intent?.action == AudioManager.ACTION_AUDIO_BECOMING_NOISY && playing) {
                command("pause")
            }
        }
    }

    private val focusListener = AudioManager.OnAudioFocusChangeListener { change ->
        when (change) {
            AudioManager.AUDIOFOCUS_LOSS -> {
                resumeOnFocusGain = false
                setDucked(false)
                abandonFocus()
                command("pause")
            }
            AudioManager.AUDIOFOCUS_LOSS_TRANSIENT -> {
                // Keep the focus request while paused, so Android can send
                // AUDIOFOCUS_GAIN once the other app lets go of it.
                resumeOnFocusGain = playing
                setDucked(false)
                command("pause")
            }
            AudioManager.AUDIOFOCUS_LOSS_TRANSIENT_CAN_DUCK -> {
                if (playing) {
                    setDucked(true)
                }
            }
            AudioManager.AUDIOFOCUS_GAIN -> {
                setDucked(false)
                if (resumeOnFocusGain) {
                    resumeOnFocusGain = false
                    command("play")
                }
            }
        }
    }

    fun init(context: Context) {
        if (app == null) {
            app = context.applicationContext
        }
        if (audioManager == null) {
            audioManager = app?.getSystemService(Context.AUDIO_SERVICE) as? AudioManager
        }
        if (session != null) {
            return
        }
        val ctx = app ?: return
        val s = MediaSession(ctx, "Melo")
        @Suppress("DEPRECATION")
        s.setFlags(MediaSession.FLAG_HANDLES_MEDIA_BUTTONS or MediaSession.FLAG_HANDLES_TRANSPORT_CONTROLS)
        s.setCallback(object : MediaSession.Callback() {
            override fun onPlay() = command("play")
            override fun onPause() = command("pause")
            override fun onStop() = command("pause")
            override fun onSkipToNext() = command("next")
            override fun onSkipToPrevious() = command("previous")
            override fun onSeekTo(pos: Long) = command("seek", pos)
            override fun onCustomAction(action: String, extras: android.os.Bundle?) {
                if (action == ACTION_CUSTOM_LIKE) {
                    PluginHost.emit(PLUGIN, "like", null)
                }
            }
        }, Handler(Looper.getMainLooper()))
        session = s
    }

    fun setMetadata(args: JSONObject) {
        val ctx = app ?: return
        title = args.optString("title")
        artist = args.optString("artist")
        album = args.optString("album")
        durationMs = args.optLong("durationMs")
        positionMs = args.optLong("positionMs")
        playing = args.optBoolean("playing")
        liked = args.optBoolean("liked")
        args.optString("labelPrevious").takeIf { it.isNotEmpty() }?.let { labelPrevious = it }
        args.optString("labelPlay").takeIf { it.isNotEmpty() }?.let { labelPlay = it }
        args.optString("labelPause").takeIf { it.isNotEmpty() }?.let { labelPause = it }
        args.optString("labelNext").takeIf { it.isNotEmpty() }?.let { labelNext = it }
        args.optString("labelLike").takeIf { it.isNotEmpty() }?.let { labelLike = it }
        args.optString("labelUnlike").takeIf { it.isNotEmpty() }?.let { labelUnlike = it }
        val encoded = args.optString("artwork")
        val gen = artGen.incrementAndGet()
        if (encoded.isEmpty()) {
            art = defaultArtwork(ctx)
        } else {
            decodeArtworkAsync(encoded, gen)
        }
        hasTrack = true
        val s = session ?: return
        s.setMetadata(buildMetadata())
        s.setActive(true)
        publishPlaybackState()
        applyAudioState()
        ensureService()
        ensureNotificationPermission(ctx)
        updateNotification()
    }

    private fun decodeArtworkAsync(encoded: String, gen: Long) {
        artExecutor.execute {
            val bmp = runCatching {
                val bytes = Base64.decode(encoded, Base64.DEFAULT)
                val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
                BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
                var sample = 1
                val largest = maxOf(bounds.outWidth, bounds.outHeight)
                while (largest / sample > MAX_ARTWORK_PX * 2) {
                    sample *= 2
                }
                val opts = BitmapFactory.Options().apply { inSampleSize = sample }
                BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opts)
            }.getOrNull()
            mainHandler.post {
                if (!hasTrack || artGen.get() != gen) {
                    return@post
                }
                art = bmp ?: app?.let { defaultArtwork(it) }
                session?.setMetadata(buildMetadata())
                updateNotification()
            }
        }
    }

    /**
     * The cover template for a track with no artwork: the same SOLARIS
     * placeholder the home-screen widget shows, so the media controls show
     * Melo's mark instead of an empty dark square.
     */
    private fun defaultArtwork(ctx: Context): Bitmap? {
        defaultArt?.let { return it }
        val id = ctx.resources.getIdentifier("ic_melo_cover_placeholder", "drawable", ctx.packageName)
        if (id == 0) {
            return null
        }
        val drawable = ctx.getDrawable(id) ?: return null
        val size = MAX_ARTWORK_PX
        val bitmap = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        drawable.setBounds(0, 0, size, size)
        drawable.draw(canvas)
        defaultArt = bitmap
        return bitmap
    }

    fun setPlayback(args: JSONObject) {
        app ?: return
        val nextPlaying = args.optBoolean("playing")
        val playingChanged = lastNotifiedPlaying != nextPlaying
        playing = nextPlaying
        positionMs = args.optLong("positionMs")
        publishPlaybackState()
        applyAudioState()
        if (hasTrack && playingChanged) {
            updateNotification()
        }
    }

    fun clear() {
        val ctx = app ?: return
        artGen.incrementAndGet()
        resumeOnFocusGain = false
        setDucked(false)
        unregisterNoisyReceiver(ctx)
        abandonFocus()
        releaseWakeLock()
        session?.let {
            // Give SystemUI an empty description before releasing: otherwise
            // its media resumption keeps the old title and a play card after
            // the task is gone.
            it.setMetadata(MediaMetadata.Builder().build())
            it.setPlaybackState(
                PlaybackState.Builder()
                    .setState(PlaybackState.STATE_NONE, 0L, 0f)
                    .setActions(0)
                    .build(),
            )
            it.setActive(false)
            it.release()
        }
        session = null
        hasTrack = false
        playing = false
        lastNotifiedPlaying = null
        art = null
        title = ""
        artist = ""
        album = ""
        durationMs = 0L
        positionMs = 0L
        serviceStarted = false
        runCatching { ctx.stopService(Intent(ctx, MediaPlaybackService::class.java)) }
        ctx.getSystemService(NotificationManager::class.java)?.cancel(NOTIFICATION_ID)
    }

    fun command(name: String, positionMs: Long = 0) {
        val data = JSONObject().put("command", name)
        if (name == "seek") {
            data.put("positionMs", positionMs)
        }
        PluginHost.emit(PLUGIN, "command", data)
    }

    fun onServiceStarted(service: Service) {
        serviceStarted = true
        // A home-screen widget may start playback while Go is still restoring
        // the saved player session. Keep the foreground service alive with a
        // placeholder until Set replaces it with the real media notification.
        val notification = buildNotification(service) ?: buildPendingNotification(service)
        if (notification == null) {
            serviceStarted = false
            service.stopSelf()
            return
        }
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                service.startForeground(NOTIFICATION_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK)
            } else {
                service.startForeground(NOTIFICATION_ID, notification)
            }
        } catch (e: Exception) {
            serviceStarted = false
            Log.w(TAG, "mediasession: startForeground: ${e.message}")
            service.stopSelf()
            return
        }
        if (!hasTrack) {
            mainHandler.postDelayed({
                if (!hasTrack) {
                    service.stopSelf()
                }
            }, RESTORING_TIMEOUT_MS)
        }
    }

    fun onServiceDestroyed() {
        if (hasTrack) {
            PluginHost.emit(PLUGIN, "taskRemoved", null)
        }
        clear()
        serviceStarted = false
    }

    private fun buildMetadata(): MediaMetadata {
        val b = MediaMetadata.Builder()
            .putString(MediaMetadata.METADATA_KEY_TITLE, title)
            .putString(MediaMetadata.METADATA_KEY_ARTIST, artist)
            .putString(MediaMetadata.METADATA_KEY_ALBUM, album)
            .putLong(MediaMetadata.METADATA_KEY_DURATION, durationMs)
        art?.let {
            b.putBitmap(MediaMetadata.METADATA_KEY_ART, it)
            b.putBitmap(MediaMetadata.METADATA_KEY_ALBUM_ART, it)
        }
        return b.build()
    }

    private fun publishPlaybackState() {
        val s = session ?: return
        val ctx = app ?: return
        val actions = PlaybackState.ACTION_PLAY or PlaybackState.ACTION_PAUSE or
            PlaybackState.ACTION_PLAY_PAUSE or PlaybackState.ACTION_STOP or
            PlaybackState.ACTION_SKIP_TO_NEXT or PlaybackState.ACTION_SKIP_TO_PREVIOUS or
            PlaybackState.ACTION_SEEK_TO
        val state = PlaybackState.Builder()
            .setActions(actions)
            .addCustomAction(
                PlaybackState.CustomAction.Builder(
                    ACTION_CUSTOM_LIKE,
                    if (liked) labelUnlike else labelLike,
                    likeIcon(ctx, liked),
                ).build(),
            )
            .setState(
                if (playing) PlaybackState.STATE_PLAYING else PlaybackState.STATE_PAUSED,
                positionMs,
                if (playing) 1f else 0f,
            )
            .build()
        s.setPlaybackState(state)
    }

    private fun applyAudioState() {
        val ctx = app
        if (playing) {
            // Someone started a track, so an earlier interruption is over.
            resumeOnFocusGain = false
            setDucked(false)
            if (!requestFocus()) {
                command("pause")
                return
            }
            if (ctx != null) {
                registerNoisyReceiver(ctx)
            }
            acquireWakeLock()
        } else {
            // A temporary loss keeps its focus request: Android needs it to
            // deliver AUDIOFOCUS_GAIN when the other app has finished.
            if (!resumeOnFocusGain) {
                abandonFocus()
            }
            if (ctx != null) {
                unregisterNoisyReceiver(ctx)
            }
            releaseWakeLock()
        }
    }

    private fun setDucked(next: Boolean) {
        if (ducked == next) {
            return
        }
        ducked = next
        PluginHost.emit(PLUGIN, "duck", JSONObject().put("ducked", next))
    }

    private fun registerNoisyReceiver(ctx: Context) {
        if (noisyReceiverRegistered) {
            return
        }
        val filter = IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY)
        runCatching {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                ctx.registerReceiver(noisyReceiver, filter, Context.RECEIVER_NOT_EXPORTED)
            } else {
                ctx.registerReceiver(noisyReceiver, filter)
            }
            noisyReceiverRegistered = true
        }
    }

    private fun unregisterNoisyReceiver(ctx: Context) {
        if (!noisyReceiverRegistered) {
            return
        }
        runCatching { ctx.unregisterReceiver(noisyReceiver) }
        noisyReceiverRegistered = false
    }

    private fun requestFocus(): Boolean {
        val am = audioManager ?: return true
        if (focusRequest != null) {
            return true
        }
        val attrs = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_MEDIA)
            .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC)
            .build()
        val req = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN)
            .setAudioAttributes(attrs)
            .setOnAudioFocusChangeListener(focusListener)
            .build()
        return runCatching {
            val res = am.requestAudioFocus(req)
            if (res == AudioManager.AUDIOFOCUS_REQUEST_GRANTED) {
                focusRequest = req
                true
            } else {
                false
            }
        }.getOrDefault(false)
    }

    private fun abandonFocus() {
        val am = audioManager ?: return
        focusRequest?.let {
            runCatching { am.abandonAudioFocusRequest(it) }
        }
        focusRequest = null
    }

    private fun acquireWakeLock() {
        val ctx = app ?: return
        if (wakeLock?.isHeld != true) {
            val pm = ctx.getSystemService(Context.POWER_SERVICE) as? PowerManager
            if (pm != null) {
                val lock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "melo:playback")
                lock.setReferenceCounted(false)
                lock.acquire(WAKE_LOCK_TIMEOUT_MS)
                wakeLock = lock
            }
        }
        if (wifiLock?.isHeld != true) {
            val wm = ctx.applicationContext.getSystemService(Context.WIFI_SERVICE) as? WifiManager
            if (wm != null) {
                val mode = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    WifiManager.WIFI_MODE_FULL_LOW_LATENCY
                } else {
                    @Suppress("DEPRECATION")
                    WifiManager.WIFI_MODE_FULL_HIGH_PERF
                }
                runCatching {
                    val wl = wm.createWifiLock(mode, "melo:playback")
                    wl.setReferenceCounted(false)
                    wl.acquire()
                    wifiLock = wl
                }
            }
        }
    }

    private fun releaseWakeLock() {
        wakeLock?.let {
            if (it.isHeld) {
                it.release()
            }
        }
        wakeLock = null
        wifiLock?.let {
            if (it.isHeld) {
                it.release()
            }
        }
        wifiLock = null
    }

    private fun ensureService() {
        val ctx = app ?: return
        if (serviceStarted) {
            return
        }
        serviceStarted = true
        try {
            ctx.startForegroundService(
                Intent(ctx, MediaPlaybackService::class.java)
                    .setAction(MediaPlaybackService.ACTION_START),
            )
        } catch (e: Exception) {
            serviceStarted = false
            Log.w(TAG, "mediasession: startForegroundService: ${e.message}")
        }
    }

    private fun ensureNotificationPermission(ctx: Context) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) {
            return
        }
        if (ctx.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED) {
            return
        }
        if (askedNotifications || PluginHost.activity == null) {
            return
        }
        askedNotifications = true
        PluginHost.requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS)) { granted ->
            if (granted) {
                updateNotification()
            }
        }
    }

    private fun updateNotification() {
        val ctx = app ?: return
        if (!hasTrack) {
            return
        }
        if (!serviceStarted) {
            ensureService()
        }
        val notification = buildNotification(ctx) ?: return
        lastNotifiedPlaying = playing
        runCatching {
            ctx.getSystemService(NotificationManager::class.java)?.notify(NOTIFICATION_ID, notification)
        }
    }

    private fun buildNotification(ctx: Context): Notification? {
        if (!hasTrack) {
            return null
        }
        val nm = ctx.getSystemService(NotificationManager::class.java) ?: return null
        if (nm.getNotificationChannel(CHANNEL) == null) {
            val name = ctx.applicationInfo.loadLabel(ctx.packageManager).toString()
            val channel = NotificationChannel(CHANNEL, name, NotificationManager.IMPORTANCE_LOW)
            channel.description = "Melo playback controls"
            channel.setShowBadge(false)
            nm.createNotificationChannel(channel)
        }
        val s = session ?: return null
        val b = Notification.Builder(ctx, CHANNEL)
            .setSmallIcon(notificationSmallIcon(ctx))
            .setContentTitle(title)
            .setContentText(artist)
            .setSubText(album)
            .setContentIntent(openAppIntent(ctx))
            .setVisibility(Notification.VISIBILITY_PUBLIC)
            .setCategory(Notification.CATEGORY_TRANSPORT)
            .setShowWhen(false)
            .setOnlyAlertOnce(true)
            .setOngoing(playing)
            .setStyle(
                Notification.MediaStyle()
                    .setMediaSession(s.sessionToken)
                    .setShowActionsInCompactView(0, 1, 2),
            )
        art?.let { b.setLargeIcon(it) }
        b.addAction(
            Notification.Action.Builder(
                actionIcon(ctx, "prev"),
                labelPrevious,
                serviceIntent(ctx, MediaPlaybackService.ACTION_PREVIOUS, 1),
            ).build(),
        )
        b.addAction(
            Notification.Action.Builder(
                actionIcon(ctx, if (playing) "pause" else "play"),
                if (playing) labelPause else labelPlay,
                serviceIntent(ctx, if (playing) MediaPlaybackService.ACTION_PAUSE else MediaPlaybackService.ACTION_PLAY, 2),
            ).build(),
        )
        b.addAction(
            Notification.Action.Builder(
                actionIcon(ctx, "next"),
                labelNext,
                serviceIntent(ctx, MediaPlaybackService.ACTION_NEXT, 3),
            ).build(),
        )
        b.addAction(
            Notification.Action.Builder(
                actionIcon(ctx, if (liked) "heart_fill" else "heart"),
                if (liked) labelUnlike else labelLike,
                serviceIntent(ctx, MediaPlaybackService.ACTION_LIKE, 4),
            ).build(),
        )
        return b.build()
    }

    /**
     * PlaybackState.CustomAction takes a drawable resource id, not an Icon.
     * Use Melo's heart vectors from the widget module (merged into the app's
     * resources) and fall back to the system icons only if they are absent.
     */
    private fun likeIcon(ctx: Context, liked: Boolean): Int {
        val name = if (liked) "ic_melo_heart_fill" else "ic_melo_heart"
        val id = ctx.resources.getIdentifier(name, "drawable", ctx.packageName)
        if (id != 0) {
            return id
        }
        return if (liked) android.R.drawable.btn_star_big_on else android.R.drawable.btn_star_big_off
    }

    /** A neutral foreground notification while a cold widget action resumes. */
    private fun buildPendingNotification(ctx: Context): Notification? {
        val nm = ctx.getSystemService(NotificationManager::class.java) ?: return null
        if (nm.getNotificationChannel(CHANNEL) == null) {
            val name = ctx.applicationInfo.loadLabel(ctx.packageManager).toString()
            val channel = NotificationChannel(CHANNEL, name, NotificationManager.IMPORTANCE_LOW)
            channel.description = "Melo playback controls"
            channel.setShowBadge(false)
            nm.createNotificationChannel(channel)
        }
        val restoringId = ctx.resources.getIdentifier("melo_widget_restoring", "string", ctx.packageName)
        val text = if (restoringId != 0) ctx.getString(restoringId) else ""
        return Notification.Builder(ctx, CHANNEL)
            .setSmallIcon(notificationSmallIcon(ctx))
            .setContentTitle(ctx.applicationInfo.loadLabel(ctx.packageManager).toString())
            .setContentText(text)
            .setContentIntent(openAppIntent(ctx))
            .setVisibility(Notification.VISIBILITY_PUBLIC)
            .setCategory(Notification.CATEGORY_TRANSPORT)
            .setShowWhen(false)
            .setOnlyAlertOnce(true)
            .setOngoing(true)
            .build()
    }

    private fun actionIcon(ctx: Context, kind: String): Icon {
        actionIcons[kind]?.let { return it }
        val size = maxOf(64, (ctx.resources.displayMetrics.density * 24).toInt())
        val bitmap = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.WHITE
            style = Paint.Style.FILL
        }
        val s = size.toFloat()
        when (kind) {
            "play" -> {
                val p = Path().apply {
                    moveTo(s * 0.28f, s * 0.18f)
                    lineTo(s * 0.28f, s * 0.82f)
                    lineTo(s * 0.82f, s * 0.50f)
                    close()
                }
                canvas.drawPath(p, paint)
            }
            "pause" -> {
                canvas.drawRoundRect(s * 0.24f, s * 0.20f, s * 0.42f, s * 0.80f, s * 0.05f, s * 0.05f, paint)
                canvas.drawRoundRect(s * 0.58f, s * 0.20f, s * 0.76f, s * 0.80f, s * 0.05f, s * 0.05f, paint)
            }
            "next" -> {
                val p = Path().apply {
                    moveTo(s * 0.20f, s * 0.22f)
                    lineTo(s * 0.20f, s * 0.78f)
                    lineTo(s * 0.64f, s * 0.50f)
                    close()
                }
                canvas.drawPath(p, paint)
                canvas.drawRoundRect(s * 0.68f, s * 0.22f, s * 0.80f, s * 0.78f, s * 0.04f, s * 0.04f, paint)
            }
            "prev" -> {
                canvas.drawRoundRect(s * 0.20f, s * 0.22f, s * 0.32f, s * 0.78f, s * 0.04f, s * 0.04f, paint)
                val p = Path().apply {
                    moveTo(s * 0.80f, s * 0.22f)
                    lineTo(s * 0.80f, s * 0.78f)
                    lineTo(s * 0.36f, s * 0.50f)
                    close()
                }
                canvas.drawPath(p, paint)
            }
            "heart", "heart_fill" -> {
                val p = Path().apply {
                    moveTo(s * 0.50f, s * 0.80f)
                    cubicTo(s * 0.14f, s * 0.54f, s * 0.14f, s * 0.22f, s * 0.34f, s * 0.22f)
                    cubicTo(s * 0.43f, s * 0.22f, s * 0.48f, s * 0.28f, s * 0.50f, s * 0.34f)
                    cubicTo(s * 0.52f, s * 0.28f, s * 0.57f, s * 0.22f, s * 0.66f, s * 0.22f)
                    cubicTo(s * 0.86f, s * 0.22f, s * 0.86f, s * 0.54f, s * 0.50f, s * 0.80f)
                    close()
                }
                if (kind == "heart") {
                    paint.style = Paint.Style.STROKE
                    paint.strokeWidth = s * 0.08f
                    paint.strokeJoin = Paint.Join.ROUND
                }
                canvas.drawPath(p, paint)
            }
        }
        return Icon.createWithBitmap(bitmap).also { actionIcons[kind] = it }
    }

    /**
     * Android renders a notification's small icon as a monochrome mask, so
     * the launcher icon (a filled squircle) becomes a white square. Draw
     * Melo's record-and-tonearm mark on transparency instead.
     */
    private fun notificationSmallIcon(ctx: Context): Icon {
        smallIcon?.let { return it }
        val size = maxOf(96, (ctx.resources.displayMetrics.density * 48).toInt())
        val bitmap = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        val s = size.toFloat()
        val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.WHITE
        }

        // The eclipse arc sits behind the record, as in the app icon.
        paint.style = Paint.Style.STROKE
        paint.strokeWidth = s * 0.0583f
        paint.strokeCap = Paint.Cap.ROUND
        canvas.drawArc(
            RectF(s * 0.2389f, s * 0.2167f, s * 0.8055f, s * 0.7833f),
            20f,
            92f,
            false,
            paint,
        )

        // The black vinyl becomes a white disc in the notification mask.
        paint.style = Paint.Style.FILL
        val discX = s * 0.4278f
        val discY = s * 0.4444f
        canvas.drawCircle(discX, discY, s * 0.25f, paint)

        // Cut two grooves and the spindle hole back out of the disc.
        val cut = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.TRANSPARENT
            style = Paint.Style.STROKE
            strokeWidth = s * 0.025f
            xfermode = PorterDuffXfermode(PorterDuff.Mode.CLEAR)
        }
        canvas.drawCircle(discX, discY, s * 0.1806f, cut)
        canvas.drawCircle(discX, discY, s * 0.1028f, cut)
        cut.style = Paint.Style.FILL
        canvas.drawCircle(discX, discY, s * 0.0361f, cut)

        // The tonearm crosses the record from its pivot at the top right.
        paint.style = Paint.Style.STROKE
        paint.strokeWidth = s * 0.0583f
        paint.strokeCap = Paint.Cap.ROUND
        val arm = Path().apply {
            moveTo(s * 0.775f, s * 0.1944f)
            quadTo(s * 0.7306f, s * 0.3833f, s * 0.5833f, s * 0.5722f)
        }
        canvas.drawPath(arm, paint)
        paint.style = Paint.Style.FILL
        canvas.drawCircle(s * 0.775f, s * 0.1944f, s * 0.0694f, paint)
        canvas.save()
        canvas.translate(s * 0.5833f, s * 0.5722f)
        canvas.rotate(30f)
        canvas.drawRoundRect(
            RectF(-s * 0.05f, -s * 0.0583f, s * 0.05f, s * 0.0917f),
            s * 0.0333f,
            s * 0.0333f,
            paint,
        )
        canvas.restore()
        return Icon.createWithBitmap(bitmap).also { smallIcon = it }
    }

    private fun openAppIntent(ctx: Context): PendingIntent {
        val intent = Intent(ctx, MyGoActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        return PendingIntent.getActivity(
            ctx,
            0,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    private fun serviceIntent(ctx: Context, action: String, requestCode: Int): PendingIntent {
        val intent = Intent(ctx, MediaPlaybackService::class.java).setAction(action)
        return PendingIntent.getService(
            ctx,
            requestCode,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }
}

class MediaPlaybackService : Service() {
    companion object {
        const val ACTION_START = "dev.mygo.mediasession.START"
        const val ACTION_PLAY = "dev.mygo.mediasession.PLAY"
        const val ACTION_PAUSE = "dev.mygo.mediasession.PAUSE"
        const val ACTION_NEXT = "dev.mygo.mediasession.NEXT"
        const val ACTION_PREVIOUS = "dev.mygo.mediasession.PREVIOUS"
        const val ACTION_LIKE = "dev.mygo.mediasession.LIKE"
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        MediaPlayback.init(applicationContext)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        MediaPlayback.init(applicationContext)
        when (intent?.action) {
            ACTION_START -> PluginHost.emit("mediasession", "widgetAction", null)
            ACTION_PLAY -> MediaPlayback.command("play")
            ACTION_PAUSE -> MediaPlayback.command("pause")
            ACTION_NEXT -> MediaPlayback.command("next")
            ACTION_PREVIOUS -> MediaPlayback.command("previous")
            ACTION_LIKE -> PluginHost.emit("mediasession", "like", null)
        }
        MediaPlayback.onServiceStarted(this)
        return START_NOT_STICKY
    }

    /**
     * The service declares stopWithTask="false" so Android delivers this
     * callback instead of silently stopping the service without cleanup.
     * Swiping the app's task away is the user ending it: pause playback,
     * release the MediaSession and remove the foreground notification.
     */
    override fun onTaskRemoved(rootIntent: Intent?) {
        PluginHost.emit("mediasession", "taskRemoved", null)
        MediaPlayback.clear()
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf()
        super.onTaskRemoved(rootIntent)
    }

    override fun onDestroy() {
        MediaPlayback.onServiceDestroyed()
        stopForeground(STOP_FOREGROUND_REMOVE)
        super.onDestroy()
    }
}

/** Quick Settings tile to toggle Melo playback from the notification shade. */
class MeloTileService : TileService() {
    override fun onStartListening() {
        super.onStartListening()
        refreshTile()
    }

    override fun onClick() {
        super.onClick()
        if (MediaPlayback.isPlayingNow()) {
            MediaPlayback.command("pause")
        } else {
            MediaPlayback.command("play")
        }
        refreshTile()
    }

    private fun refreshTile() {
        val tile = qsTile ?: return
        val playing = MediaPlayback.isPlayingNow()
        tile.state = if (playing) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
        tile.label = MediaPlayback.currentTitle().ifEmpty { "Melo" }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            tile.subtitle = MediaPlayback.currentArtist()
        }
        tile.updateTile()
    }
}
