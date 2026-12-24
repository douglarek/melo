package dev.mygo

import android.app.Activity
import android.content.Context
import android.graphics.Rect
import android.os.Build
import android.view.MotionEvent
import android.view.ViewConfiguration
import android.view.ViewGroup
import android.widget.FrameLayout
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * A left-edge drag pulls MyGo's mobile navigation drawer open.
 *
 * The drawer itself is in Go. This view sits around MyGo's root only to see
 * touches that start at the phone's left edge before the UI does. It does not
 * take taps or vertical scrolls: those pass to the view beneath as usual. A
 * horizontal drag past the slop cancels the UI's press and reports how far
 * the finger has gone, so Go moves the drawer and its scrim with the finger,
 * as a Material DrawerLayout does. Lifting opens the drawer past half way or
 * on a fast rightward flick, and otherwise settles it back closed.
 *
 * Android's gesture navigation uses the left edge for Back. While the drawer
 * is available, the same strip is excluded from that system gesture, as a
 * Material DrawerLayout does; when another screen owns Back it is not.
 */
internal class EdgeSwipeLayout(context: Context) : FrameLayout(context) {
    var swipeEnabled = false
        set(value) {
            field = value
            updateGestureExclusion()
        }

    var drawerWidth = 300f * resources.displayMetrics.density
        set(value) {
            field = value.coerceAtLeast(1f)
        }

    var onOpen: (() -> Unit)? = null
    var onDrag: ((Float) -> Unit)? = null
    var onClose: (() -> Unit)? = null

    private val density = resources.displayMetrics.density
    private val edgePx = 24f * density
    private val triggerPx = max(ViewConfiguration.get(context).scaledTouchSlop.toFloat(), edgePx * 0.5f)
    private var pointerId = MotionEvent.INVALID_POINTER_ID
    private var downX = 0f
    private var downY = 0f
    private var lastX = 0f
    private var lastT = 0L
    private var velocity = 0f
    private var tracking = false
    private var intercepting = false

    override fun dispatchTouchEvent(ev: MotionEvent): Boolean {
        if (!swipeEnabled) {
            reset()
            return super.dispatchTouchEvent(ev)
        }
        when (ev.actionMasked) {
            MotionEvent.ACTION_DOWN -> {
                reset()
                if (ev.x <= edgePx) {
                    pointerId = ev.getPointerId(0)
                    downX = ev.x
                    downY = ev.y
                    lastX = ev.x
                    lastT = ev.eventTime
                    velocity = 0f
                    tracking = true
                    super.dispatchTouchEvent(ev)
                    return true
                }
            }
            MotionEvent.ACTION_MOVE -> {
                if (tracking) {
                    val index = ev.findPointerIndex(pointerId)
                    if (index < 0) {
                        tracking = false
                    } else {
                        val x = ev.getX(index)
                        val dx = x - downX
                        val dy = ev.getY(index) - downY
                        if (abs(dy) > triggerPx && abs(dy) > abs(dx)) {
                            // A vertical drag belongs to the page, not the drawer.
                            tracking = false
                        } else if (dx > triggerPx && dx > abs(dy)) {
                            tracking = false
                            intercepting = true
                            lastX = x
                            lastT = ev.eventTime
                            velocity = 0f
                            cancelChildren(ev)
                            drag(x, ev.eventTime)
                            return true
                        }
                    }
                } else if (intercepting) {
                    val index = ev.findPointerIndex(pointerId)
                    if (index >= 0) {
                        drag(ev.getX(index), ev.eventTime)
                    }
                    return true
                }
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
                if (intercepting) {
                    val index = ev.findPointerIndex(pointerId)
                    val x = if (index >= 0) ev.getX(index) else downX
                    if (ev.actionMasked == MotionEvent.ACTION_UP && index >= 0) {
                        drag(x, ev.eventTime)
                    }
                    val progress = ((x - downX) / drawerWidth).coerceIn(0f, 1f)
                    val open = ev.actionMasked == MotionEvent.ACTION_UP &&
                        (progress > 0.5f || velocity > 800f * density)
                    reset()
                    if (open) onOpen?.invoke() else onClose?.invoke()
                    return true
                }
                reset()
            }
        }
        if (intercepting) return true
        return super.dispatchTouchEvent(ev)
    }

    /** drag reports how far the finger is from where it touched down. */
    private fun drag(x: Float, t: Long) {
        val dt = t - lastT
        if (dt > 0) {
            val inst = (x - lastX) / dt * 1000f
            velocity = velocity * 0.6f + inst * 0.4f
            lastX = x
            lastT = t
        }
        onDrag?.invoke(((x - downX) / drawerWidth).coerceIn(0f, 1f))
    }

    private fun cancelChildren(ev: MotionEvent) {
        val cancel = MotionEvent.obtain(ev).apply { action = MotionEvent.ACTION_CANCEL }
        super.dispatchTouchEvent(cancel)
        cancel.recycle()
    }

    private fun reset() {
        tracking = false
        intercepting = false
        pointerId = MotionEvent.INVALID_POINTER_ID
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        updateGestureExclusion()
    }

    override fun onDetachedFromWindow() {
        clearGestureExclusion()
        super.onDetachedFromWindow()
    }

    override fun onLayout(changed: Boolean, left: Int, top: Int, right: Int, bottom: Int) {
        super.onLayout(changed, left, top, right, bottom)
        updateGestureExclusion()
    }

    private fun updateGestureExclusion() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return
        if (!swipeEnabled || !isAttachedToWindow || width <= 0 || height <= 0) {
            clearGestureExclusion()
            return
        }
        val right = min(width, edgePx.roundToInt())
        // Android 10+ caps system gesture exclusion per side at 200dp.
        // Place the exclusion strip in the lower-middle thumb zone so the
        // system doesn't unpredictably clip it from the edges.
        val maxH = (200f * density).roundToInt()
        val exH = min(height, maxH)
        val top = ((height - exH) * 0.65f).roundToInt().coerceIn(0, max(0, height - exH))
        val bottom = min(height, top + exH)
        setSystemGestureExclusionRects(mutableListOf(Rect(0, top, right, bottom)))
    }

    private fun clearGestureExclusion() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            setSystemGestureExclusionRects(mutableListOf<Rect>())
        }
    }
}

/** The one edge view wrapping MyGo's root, for the current Activity. */
internal object EdgeSwipe {
    private const val PLUGIN = "appcontrol"

    fun set(activity: Activity?, enabled: Boolean, widthDp: Float): Boolean {
        if (activity == null) return false
        val root = HostImpl.root
        val existing = root.parent as? EdgeSwipeLayout
        if (existing != null) {
            existing.drawerWidth = widthDp * existing.resources.displayMetrics.density
            existing.swipeEnabled = enabled
            return true
        }
        if (!enabled) return true
        val parent = root.parent as? ViewGroup ?: return false
        val edge = EdgeSwipeLayout(activity).apply {
            drawerWidth = widthDp * resources.displayMetrics.density
            swipeEnabled = enabled
            onOpen = { PluginHost.emit(PLUGIN, "drawerOpen", null) }
            onDrag = { progress ->
                PluginHost.emit(PLUGIN, "drawerDrag", mapOf("progress" to progress.toDouble()))
            }
            onClose = { PluginHost.emit(PLUGIN, "drawerClose", null) }
        }
        val params = root.layoutParams ?: ViewGroup.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.MATCH_PARENT,
        )
        parent.removeView(root)
        edge.addView(root, FrameLayout.LayoutParams(
            FrameLayout.LayoutParams.MATCH_PARENT,
            FrameLayout.LayoutParams.MATCH_PARENT,
        ))
        parent.addView(edge, params)
        edge.requestApplyInsets()
        root.requestApplyInsets()
        return true
    }
}
