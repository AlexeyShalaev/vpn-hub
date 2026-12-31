package io.github.alexeyshalaev.vpnhub

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.util.Log
import android.util.SizeF
import android.view.View
import android.widget.RemoteViews
import core.Core
import io.flutter.plugin.common.MethodChannel
import org.json.JSONObject
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

/**
 * The switch on the home screen. There are three of them only in the list of widgets, so that a person sees what they
 * can look like. On the screen every one takes the look that suits its size.
 */
open class HubWidget : AppWidgetProvider() {
    // Not exported: only Android and the intents below come here.
    override fun onReceive(context: Context, intent: Intent) {
        val work: () -> Unit = when (intent.action) {
            // What the person saw is what they want to change. A plain "switch" would do the opposite of it when the
            // widget is a moment late.
            ON -> { { turnOn(context) } }
            OFF -> { { Vpn.stop(context) } }
            CITY -> { { choose(context, intent.getStringExtra("hub").orEmpty(), intent.getStringExtra("city").orEmpty()) } }
            else -> return super.onReceive(context, intent)
        }
        inBackground {
            work()
            show(context)
        }
    }

    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) = inBackground { show(context) }

    override fun onAppWidgetOptionsChanged(context: Context, manager: AppWidgetManager, id: Int, options: Bundle) =
        inBackground { show(context) }

    private fun inBackground(work: () -> Unit) {
        val end = goAsync()
        background.execute {
            runCatching(work).onFailure { Log.w(TAG, "widget: ${it.message}") }
            end.finish()
        }
    }

    private fun turnOn(context: Context) {
        if (Vpn.state != Vpn.State.OFF) return
        if (Vpn.ready(context)) return Vpn.start(context)
        context.startActivity(Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }

    private enum class Shape { ROW, WIDE, SQUARE, LARGE }

    companion object {
        private const val TAG = "VpnHub"
        private const val ON = "io.github.alexeyshalaev.vpnhub.ON"
        private const val OFF = "io.github.alexeyshalaev.vpnhub.OFF"
        private const val CITY = "io.github.alexeyshalaev.vpnhub.CITY"
        private const val COLUMNS = 3
        private const val MOST_ROWS = 5

        // in dp, see the layouts
        private const val WIDE = 250f
        private const val TALL = 118f
        private const val HEAD = 80f
        private const val LINE = 46f
        private val background = Executors.newSingleThreadExecutor()
        private val waiting = AtomicBoolean()

        private val all = mapOf(
            "small" to HubWidget::class.java, "wide" to HubWidgetWide::class.java, "large" to HubWidgetLarge::class.java,
        )

        /** Asks the home screen for a place, and the home screen asks the person. */
        fun add(context: Context, kind: String): Boolean = AppWidgetManager.getInstance(context)
            .requestPinAppWidget(ComponentName(context, all.getValue(kind)), null, null)

        /** Several changes in a row become one. */
        fun update(context: Context) {
            val app = context.applicationContext
            if (!waiting.compareAndSet(false, true)) return
            background.execute {
                waiting.set(false)
                runCatching { show(app) }.onFailure { Log.w(TAG, "widget: ${it.message}") }
            }
        }

        private fun show(context: Context) {
            val manager = AppWidgetManager.getInstance(context) ?: return
            val rows = mutableMapOf<Int, Int>()
            for (kind in all.values) {
                // one line of cities only where the person asked for them, the others keep "Change" at that height
                val least = if (kind == HubWidgetLarge::class.java) 1 else 2
                for (id in manager.getAppWidgetIds(ComponentName(context, kind))) rows[id] = least
            }
            if (rows.isEmpty()) return
            val now = Now.load(context)
            val ready = Vpn.state != Vpn.State.OFF || Vpn.ready(context)
            for ((id, least) in rows) {
                fun views(width: Float, height: Float) =
                    draw(context, now, ready, shape(width, height, least), ((height - HEAD) / LINE).toInt())
                val views = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                    // the home screen itself takes the largest that fits
                    RemoteViews(sizes(least).associateWith { views(it.width, it.height) })
                } else {
                    val size = manager.getAppWidgetOptions(id)
                    fun side(name: String) = size.getInt(name).toFloat()
                    RemoteViews(
                        views(side(AppWidgetManager.OPTION_APPWIDGET_MAX_WIDTH), side(AppWidgetManager.OPTION_APPWIDGET_MIN_HEIGHT)),
                        views(side(AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH), side(AppWidgetManager.OPTION_APPWIDGET_MAX_HEIGHT)),
                    )
                }
                manager.updateAppWidget(id, views)
            }
        }

        private fun sizes(least: Int) =
            listOf(
                SizeF(100f, 40f), SizeF(WIDE, 40f), SizeF(100f, TALL), SizeF(WIDE, TALL), // the last one is still wide
            ) + (least..MOST_ROWS).map { SizeF(WIDE, HEAD + it * LINE) }

        private fun shape(width: Float, height: Float, least: Int) = when {
            width >= WIDE && height >= HEAD + least * LINE -> Shape.LARGE
            width >= WIDE -> Shape.WIDE
            height >= TALL -> Shape.SQUARE
            else -> Shape.ROW
        }

        private fun draw(context: Context, now: Now, ready: Boolean, shape: Shape, rows: Int): RemoteViews {
            val words = Words.of(context)
            val views = RemoteViews(
                context.packageName,
                when (shape) {
                    Shape.ROW -> R.layout.widget_row
                    Shape.WIDE -> R.layout.widget_wide
                    Shape.SQUARE -> R.layout.widget_square
                    Shape.LARGE -> R.layout.widget_large
                },
            )
            views.setTextViewText(R.id.city, now.city)
            views.setTextViewText(R.id.state, now.text)
            views.setImageViewResource(
                R.id.pin,
                when (now.look) {
                    Now.Look.OFF -> R.drawable.pin_off
                    Now.Look.WAIT -> R.drawable.pin_wait
                    Now.Look.ON -> R.drawable.pin_on
                    Now.Look.TROUBLE -> R.drawable.pin_trouble
                },
            )
            val off = Vpn.state == Vpn.State.OFF
            views.setContentDescription(R.id.pin, words.getString(if (off) R.string.turn_on else R.string.turn_off))
            views.setOnClickPendingIntent(
                R.id.pin, if (ready) tell(context, if (off) ON else OFF) else HubVpnService.openApp(context),
            )
            views.setOnClickPendingIntent(android.R.id.background, HubVpnService.openApp(context))
            if (shape == Shape.WIDE) {
                views.setTextViewText(R.id.change, words.getString(R.string.change))
                views.setContentDescription(R.id.change, words.getString(R.string.change_city))
                views.setOnClickPendingIntent(R.id.change, MainActivity.open(context, MainActivity.CITIES))
                views.setViewVisibility(R.id.change, if (now.cities.isEmpty()) View.GONE else View.VISIBLE)
            }
            if (shape == Shape.LARGE) {
                drawCities(context, words, views, now, rows.coerceAtMost(MOST_ROWS))
            }
            return views
        }

        private fun drawCities(context: Context, words: Context, views: RemoteViews, now: Now, rows: Int) {
            views.removeAllViews(R.id.cities)
            val room = rows * COLUMNS
            val shown = now.cities.take(if (now.cities.size > room) room - 1 else room).toMutableList()
            val chosen = now.cities.firstOrNull { it.id == now.chosen }
            if (chosen != null && chosen !in shown) shown[shown.lastIndex] = chosen
            val tiles = shown.map { city ->
                val isChosen = city.id == now.chosen
                RemoteViews(
                    context.packageName, if (isChosen) R.layout.widget_city_chosen else R.layout.widget_city,
                ).apply {
                    setTextViewText(R.id.name, city.name)
                    if (isChosen) setContentDescription(R.id.name, words.getString(R.string.chosen, city.name))
                    setOnClickPendingIntent(R.id.name, tell(context, CITY, now.hub, city.id))
                }
            }.toMutableList()
            if (shown.size < now.cities.size) {
                tiles += RemoteViews(context.packageName, R.layout.widget_city).apply {
                    setTextViewText(R.id.name, words.getString(R.string.more))
                    setContentDescription(R.id.name, words.getString(R.string.change_city))
                    setOnClickPendingIntent(R.id.name, MainActivity.open(context, MainActivity.CITIES))
                }
            }
            for (line in tiles.chunked(COLUMNS)) {
                val row = RemoteViews(context.packageName, R.layout.widget_cities)
                line.forEach { row.addView(R.id.line, it) }
                repeat(COLUMNS - line.size) { // keeps the columns
                    row.addView(
                        R.id.line,
                        RemoteViews(context.packageName, R.layout.widget_city)
                            .apply { setViewVisibility(R.id.name, View.INVISIBLE) },
                    )
                }
                views.addView(R.id.cities, row)
            }
        }

        private fun tell(context: Context, action: String, hub: String = "", city: String = ""): PendingIntent =
            PendingIntent.getBroadcast(
                context, 0,
                Intent(context, HubWidget::class.java).setAction(action)
                    // intents that differ only in their extras are the same for Android
                    .setData(Uri.Builder().scheme("widget").authority("city").appendPath(hub).appendPath(city).build())
                    .putExtra("hub", hub).putExtra("city", city),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
            )

        /**
         * The same as a tap on a city in the app. A running app does it itself: it keeps the choices in memory and
         * would later write its own over these.
         */
        private fun choose(context: Context, hub: String, city: String) {
            if (askApp(hub, city)) return
            var changed = false
            Store(context).edit("state") { text ->
                val state = JSONObject(text)
                if (hub == Core.Alone) {
                    if (state.objects("hubs").isNotEmpty()) return@edit null
                    state.put("alone", Plan.place(state)?.put("server", city))
                } else {
                    val chosen = state.objects("hubs").firstOrNull { it.optString("id") == hub } ?: return@edit null
                    chosen.put("server", city)
                    state.put("active", hub)
                }
                changed = true
                state.toString()
            }
            if (changed) Vpn.restart(context)
        }

        private fun askApp(hub: String, city: String): Boolean {
            val app = MainActivity.app ?: return false
            val answered = CountDownLatch(1)
            var done = false
            Handler(Looper.getMainLooper()).post {
                app.invokeMethod(
                    "city", mapOf("hub" to hub, "city" to city),
                    object : MethodChannel.Result {
                        override fun success(result: Any?) {
                            done = result == true
                            answered.countDown()
                        }

                        override fun error(code: String, message: String?, details: Any?) = answered.countDown()

                        override fun notImplemented() = answered.countDown()
                    },
                )
            }
            return answered.await(4, TimeUnit.SECONDS) && done // an app that was just closed does not answer
        }
    }
}

class HubWidgetWide : HubWidget()

class HubWidgetLarge : HubWidget()
