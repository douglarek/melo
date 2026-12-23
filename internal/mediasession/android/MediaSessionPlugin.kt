package dev.mygo

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Path
import android.graphics.drawable.Icon
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.media.MediaMetadata
import android.media.session.MediaSession
import android.media.session.PlaybackState
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.PowerManager
import android.util.Base64
import android.util.Log
import org.json.JSONObject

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

    private var app: Context? = null
    private var session: MediaSession? = null
    private var audioManager: AudioManager? = null
    private var art: Bitmap? = null
    private var title = ""
    private var artist = ""
    private var album = ""
    private var durationMs = 0L
    private var positionMs = 0L
    private var playing = false
    private var hasTrack = false
    private var serviceStarted = false
    private var askedNotifications = false
    private var focusRequest: AudioFocusRequest? = null
    // A temporary loss paused playback and Android should tell us when the
    // focus comes back, so playback can resume. A permanent loss never does.
    private var resumeOnFocusGain = false
    private var wakeLock: PowerManager.WakeLock? = null
    private var smallIcon: Icon? = null

    private val focusListener = AudioManager.OnAudioFocusChangeListener { change ->
        when (change) {
            AudioManager.AUDIOFOCUS_LOSS -> {
                resumeOnFocusGain = false
                abandonFocus()
                command("pause")
            }
            AudioManager.AUDIOFOCUS_LOSS_TRANSIENT -> {
                // Keep the focus request while paused, so Android can send
                // AUDIOFOCUS_GAIN once the other app lets go of it.
                resumeOnFocusGain = playing
                command("pause")
            }
            AudioManager.AUDIOFOCUS_GAIN -> {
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
        val encoded = args.optString("artwork")
        art = if (encoded.isEmpty()) {
            null
        } else {
            runCatching {
                val bytes = Base64.decode(encoded, Base64.DEFAULT)
                BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
            }.getOrNull()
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

    fun setPlayback(args: JSONObject) {
        app ?: return
        playing = args.optBoolean("playing")
        positionMs = args.optLong("positionMs")
        publishPlaybackState()
        applyAudioState()
        if (hasTrack) {
            updateNotification()
        }
    }

    fun clear() {
        val ctx = app ?: return
        resumeOnFocusGain = false
        abandonFocus()
        releaseWakeLock()
        session?.let {
            it.setActive(false)
            it.release()
        }
        session = null
        hasTrack = false
        playing = false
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
        val notification = buildNotification(service)
        if (!hasTrack || notification == null) {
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
        }
    }

    fun onServiceDestroyed() {
        if (hasTrack) {
            command("pause")
            clear()
        }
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
        val actions = PlaybackState.ACTION_PLAY or PlaybackState.ACTION_PAUSE or
            PlaybackState.ACTION_PLAY_PAUSE or PlaybackState.ACTION_STOP or
            PlaybackState.ACTION_SKIP_TO_NEXT or PlaybackState.ACTION_SKIP_TO_PREVIOUS or
            PlaybackState.ACTION_SEEK_TO
        val state = PlaybackState.Builder()
            .setActions(actions)
            .setState(
                if (playing) PlaybackState.STATE_PLAYING else PlaybackState.STATE_PAUSED,
                positionMs,
                if (playing) 1f else 0f,
            )
            .build()
        s.setPlaybackState(state)
    }

    private fun applyAudioState() {
        if (playing) {
            // Someone started a track, so an earlier interruption is over.
            resumeOnFocusGain = false
            requestFocus()
            acquireWakeLock()
        } else {
            // A temporary loss keeps its focus request: Android needs it to
            // deliver AUDIOFOCUS_GAIN when the other app has finished.
            if (!resumeOnFocusGain) {
                abandonFocus()
            }
            releaseWakeLock()
        }
    }

    private fun requestFocus() {
        val am = audioManager ?: return
        if (focusRequest != null) {
            return
        }
        val attrs = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_MEDIA)
            .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC)
            .build()
        val req = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN)
            .setAudioAttributes(attrs)
            .setOnAudioFocusChangeListener(focusListener)
            .build()
        runCatching {
            am.requestAudioFocus(req)
            focusRequest = req
        }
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
        if (wakeLock?.isHeld == true) {
            return
        }
        val pm = ctx.getSystemService(Context.POWER_SERVICE) as? PowerManager ?: return
        val lock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "melo:playback")
        lock.setReferenceCounted(false)
        lock.acquire()
        wakeLock = lock
    }

    private fun releaseWakeLock() {
        wakeLock?.let {
            if (it.isHeld) {
                it.release()
            }
        }
        wakeLock = null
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
            .setOngoing(true)
            .setStyle(
                Notification.MediaStyle()
                    .setMediaSession(s.sessionToken)
                    .setShowActionsInCompactView(0, 1, 2),
            )
        art?.let { b.setLargeIcon(it) }
        b.addAction(
            Notification.Action.Builder(
                Icon.createWithResource(ctx, android.R.drawable.ic_media_previous),
                "Previous",
                serviceIntent(ctx, MediaPlaybackService.ACTION_PREVIOUS, 1),
            ).build(),
        )
        b.addAction(
            Notification.Action.Builder(
                Icon.createWithResource(
                    ctx,
                    if (playing) android.R.drawable.ic_media_pause else android.R.drawable.ic_media_play,
                ),
                if (playing) "Pause" else "Play",
                serviceIntent(ctx, if (playing) MediaPlaybackService.ACTION_PAUSE else MediaPlaybackService.ACTION_PLAY, 2),
            ).build(),
        )
        b.addAction(
            Notification.Action.Builder(
                Icon.createWithResource(ctx, android.R.drawable.ic_media_next),
                "Next",
                serviceIntent(ctx, MediaPlaybackService.ACTION_NEXT, 3),
            ).build(),
        )
        return b.build()
    }

    /**
     * Android renders a notification's small icon as a monochrome mask, so
     * the launcher icon (a filled squircle) becomes a white square. Draw
     * the white ring and play of Melo's logo on transparency instead.
     */
    private fun notificationSmallIcon(ctx: Context): Icon {
        smallIcon?.let { return it }
        val size = maxOf(96, (ctx.resources.displayMetrics.density * 48).toInt())
        val bitmap = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.WHITE
        }
        val cx = size / 2f
        val cy = size / 2f
        paint.style = Paint.Style.STROKE
        paint.strokeWidth = size * 0.075f
        canvas.drawCircle(cx, cy, size * 0.325f, paint)
        paint.style = Paint.Style.FILL
        val play = Path().apply {
            moveTo(cx - size * 0.115f, cy - size * 0.16f)
            lineTo(cx - size * 0.115f, cy + size * 0.16f)
            lineTo(cx + size * 0.175f, cy)
            close()
        }
        canvas.drawPath(play, paint)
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
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        MediaPlayback.init(applicationContext)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        MediaPlayback.init(applicationContext)
        when (intent?.action) {
            ACTION_PLAY -> MediaPlayback.command("play")
            ACTION_PAUSE -> MediaPlayback.command("pause")
            ACTION_NEXT -> MediaPlayback.command("next")
            ACTION_PREVIOUS -> MediaPlayback.command("previous")
        }
        MediaPlayback.onServiceStarted(this)
        return START_NOT_STICKY
    }

    /**
     * stopWithTask normally stops the service without calling this; Android
     * builds that still deliver the callback get the same cleanup here.
     * Swiping the app's task away is the user ending it, not a request to
     * keep a headless playback service alive.
     */
    override fun onTaskRemoved(rootIntent: Intent?) {
        MediaPlayback.command("pause")
        MediaPlayback.clear()
        stopSelf()
        super.onTaskRemoved(rootIntent)
    }

    override fun onDestroy() {
        MediaPlayback.onServiceDestroyed()
        super.onDestroy()
    }
}
