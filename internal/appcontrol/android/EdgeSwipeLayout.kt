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
 * A left-edge swipe opens MyGo's mobile navigation drawer.
 *
 * The drawer itself is in Go. This view sits around MyGo's root only to see
 * touches that start at the phone's left edge before the UI does. It does not
 * take taps or vertical scrolls: those pass to the view beneath as usual. A
 * horizontal swipe past the slop cancels the UI's press and tells Go to open
 * the drawer, so the list under the finger does not also scroll or click.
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

    var onSwipe: (() -> Unit)? = null

    private val density = resources.displayMetrics.density
    private val edgePx = 24f * density
    private val triggerPx = max(ViewConfiguration.get(context).scaledTouchSlop.toFloat(), edgePx * 0.5f)
    private var pointerId = MotionEvent.INVALID_POINTER_ID
    private var downX = 0f
    private var downY = 0f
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
                    tracking = true
                    super.dispatchTouchEvent(ev)
                    return true
                }
            }
            MotionEvent.ACTION_MOVE -> if (tracking) {
                val index = ev.findPointerIndex(pointerId)
                if (index < 0) {
                    tracking = false
                } else {
                    val dx = ev.getX(index) - downX
                    val dy = ev.getY(index) - downY
                    if (abs(dy) > triggerPx && abs(dy) > abs(dx)) {
                        // A vertical drag belongs to the page, not the drawer.
                        tracking = false
                    } else if (!intercepting && dx > triggerPx && dx > abs(dy)) {
                        tracking = false
                        intercepting = true
                        cancelChildren(ev)
                        onSwipe?.invoke()
                        return true
                    }
                }
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
                if (intercepting) {
                    reset()
                    return true
                }
                reset()
            }
        }
        if (intercepting) return true
        return super.dispatchTouchEvent(ev)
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
        setSystemGestureExclusionRects(mutableListOf(Rect(0, 0, right, height)))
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

    fun set(activity: Activity?, enabled: Boolean): Boolean {
        if (activity == null) return false
        val root = HostImpl.root
        val existing = root.parent as? EdgeSwipeLayout
        if (existing != null) {
            existing.swipeEnabled = enabled
            return true
        }
        if (!enabled) return true
        val parent = root.parent as? ViewGroup ?: return false
        val edge = EdgeSwipeLayout(activity).apply {
            swipeEnabled = enabled
            onSwipe = { PluginHost.emit(PLUGIN, "drawerOpen", null) }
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
