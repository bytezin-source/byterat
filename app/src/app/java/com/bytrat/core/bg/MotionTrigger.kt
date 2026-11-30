package com.bytrat.core.bg

import android.content.Context
import android.hardware.Sensor
import android.hardware.SensorEvent
import android.hardware.SensorEventListener
import android.hardware.SensorManager
import android.hardware.TriggerEvent
import android.hardware.TriggerEventListener
import com.bytrat.core.App
import com.bytrat.core.bg.vpn.VpnScheduler
import com.bytrat.core.net.WsClient
import kotlin.math.abs

/**
 * Trigger for device movement. The main path is TYPE_SIGNIFICANT_MOTION:
 * hardware wake-up sensor, triggered from deep sleep almost without battery.
 * Fallback is a regular accelerometer with detection of sudden changes in vector.
 * On the move: reconnect WebSocket + VPN scheduler tick.
 */
object MotionTrigger {

    private const val MIN_INTERVAL_MS = 30_000L
    private const val ACCEL_DELTA = 1.8f

    private var sensorManager: SensorManager? = null
    private var significantMotion: Sensor? = null
    // We store the link so that cancelTriggerSensor does not receive null.
    private var triggerListener: TriggerEventListener? = null
    private var accelListener: SensorEventListener? = null
    // @Volatile: onSensorChanged is called from the sensor thread, visibility between cores is needed.
    @Volatile private var active = false
    @Volatile private var lastFiredAt = 0L
    private var lastX = 0f
    private var lastY = 0f
    private var lastZ = 0f
    private var hasBaseline = false

    @Synchronized
    fun start(context: Context) {
        if (sensorManager != null) return
        val sm = context.getSystemService(SensorManager::class.java) ?: return
        active = true
        sensorManager = sm

        val appContext = context.applicationContext
        val sigMotion = sm.getDefaultSensor(Sensor.TYPE_SIGNIFICANT_MOTION)
        if (sigMotion != null) {
            significantMotion = sigMotion
            requestSignificantMotion(appContext, sm, sigMotion)
        } else {
            startAccelerometer(appContext, sm)
        }
    }

    @Synchronized
    fun stop(context: Context) {
        active = false
        val sm = sensorManager ?: return
        significantMotion?.let { sensor ->
            triggerListener?.let { sm.cancelTriggerSensor(it, sensor) }
        }
        accelListener?.let { sm.unregisterListener(it) }
        significantMotion = null
        triggerListener = null
        accelListener = null
        sensorManager = null
        hasBaseline = false
    }

    private fun requestSignificantMotion(context: Context, sm: SensorManager, sensor: Sensor) {
        val listener = object : TriggerEventListener() {
            override fun onTrigger(event: TriggerEvent) {
                onMotion(context)
                // The sensor is disposable - we re-query after each operation,
                // but only if stop() has not yet been called (race check).
                if (active) requestSignificantMotion(context, sm, sensor)
            }
        }
        triggerListener = listener
        try { sm.requestTriggerSensor(listener, sensor) } catch (_: Exception) { startAccelerometer(context, sm) }
    }

    private fun startAccelerometer(context: Context, sm: SensorManager) {
        val accel = sm.getDefaultSensor(Sensor.TYPE_ACCELEROMETER) ?: return
        val listener = object : SensorEventListener {
            override fun onSensorChanged(event: SensorEvent) {
                if (event.values.size < 3) return
                val x = event.values[0]
                val y = event.values[1]
                val z = event.values[2]
                if (hasBaseline) {
                    val delta = abs(x - lastX) + abs(y - lastY) + abs(z - lastZ)
                    if (delta > ACCEL_DELTA) onMotion(context)
                }
                lastX = x
                lastY = y
                lastZ = z
                hasBaseline = true
            }

            override fun onAccuracyChanged(sensor: Sensor?, accuracy: Int) = Unit
        }
        accelListener = listener
        try {
            // maxReportLatencyUs=30 s: CPU rises no more than once every 30 s instead of 5 Hz.
            sm.registerListener(listener, accel, SensorManager.SENSOR_DELAY_NORMAL, 30_000_000)
        } catch (_: Exception) {
            // An old device without batch support - we fall back to normal mode.
            try { sm.registerListener(listener, accel, SensorManager.SENSOR_DELAY_NORMAL) } catch (_: Exception) {}
        }
    }

    private fun onMotion(context: Context) {
        val now = System.currentTimeMillis()
        if (now - lastFiredAt < MIN_INTERVAL_MS) return
        lastFiredAt = now
        val ws = (context as? App)?.wsClient
            ?: (context.applicationContext as? App)?.wsClient
        if (ws != null && ws.state != WsClient.State.ONLINE) {
            try { ws.start() } catch (_: Exception) {}
        }
        try { VpnScheduler.tick(context) } catch (_: Exception) {}
    }
}
