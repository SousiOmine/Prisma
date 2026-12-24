package com.wails.app;

import android.app.Activity;
import android.content.Context;
import android.hardware.Sensor;
import android.hardware.SensorEvent;
import android.hardware.SensorEventListener;
import android.hardware.SensorManager;
import android.os.Handler;

import org.json.JSONObject;

/**
 * 加速度センサーと近接センサーの購読。バックグラウンドへ回るときは止め、
 * 前面に戻ったら利用者が有効にしていたセンサーを再開する。
 */
final class SensorHelper {
    private final WailsBridge bridge;
    private final Activity activity;
    private final Handler mainHandler;
    private SensorEventListener accelListener;
    private SensorEventListener proximityListener;
    private long lastMotionEmit = 0;
    // Battery: remember the user's intent so sensors paused while the app is
    // backgrounded can be restored on foreground; the torch is switched off.
    // （トーチの消灯は HapticsHelper が行う。）
    private boolean motionWanted = false;
    private boolean proximityWanted = false;

    SensorHelper(WailsBridge bridge) {
        this.bridge = bridge;
        this.activity = bridge.getActivity();
        this.mainHandler = bridge.getMainHandler();
    }

    /** Start (1) / stop (0) accelerometer updates, streamed as "common:motion". */
    void setMotion(final int enabled) {
        motionWanted = enabled != 0;
        mainHandler.post(() -> {
            SensorManager sm = (SensorManager) activity.getSystemService(Context.SENSOR_SERVICE);
            if (sm == null) return;
            if (enabled != 0) {
                if (accelListener != null) return;
                Sensor accel = sm.getDefaultSensor(Sensor.TYPE_ACCELEROMETER);
                if (accel == null) { bridge.emitEvent("common:motion", "{\"available\":false}"); return; }
                accelListener = new SensorEventListener() {
                    @Override public void onSensorChanged(SensorEvent e) {
                        long now = System.currentTimeMillis();
                        if (now - lastMotionEmit < 100) return; // throttle to ~10 Hz
                        lastMotionEmit = now;
                        try {
                            bridge.emitEvent("common:motion", new JSONObject()
                                    .put("x", e.values[0]).put("y", e.values[1])
                                    .put("z", e.values[2]).toString());
                        } catch (Exception ignored) {
                        }
                    }
                    @Override public void onAccuracyChanged(Sensor s, int a) {}
                };
                sm.registerListener(accelListener, accel, SensorManager.SENSOR_DELAY_UI);
            } else if (accelListener != null) {
                sm.unregisterListener(accelListener);
                accelListener = null;
            }
        });
    }

    /** Enable (1) / disable (0) the proximity sensor, reported as "common:proximity". */
    void setProximity(final int enabled) {
        proximityWanted = enabled != 0;
        mainHandler.post(() -> {
            SensorManager sm = (SensorManager) activity.getSystemService(Context.SENSOR_SERVICE);
            if (sm == null) return;
            if (enabled != 0) {
                if (proximityListener != null) return;
                Sensor prox = sm.getDefaultSensor(Sensor.TYPE_PROXIMITY);
                if (prox == null) { bridge.emitEvent("common:proximity", "{\"available\":false}"); return; }
                final float max = prox.getMaximumRange();
                proximityListener = new SensorEventListener() {
                    @Override public void onSensorChanged(SensorEvent e) {
                        boolean near = e.values[0] < max;
                        bridge.emitEvent("common:proximity", "{\"near\":" + (near ? "true" : "false") + "}");
                    }
                    @Override public void onAccuracyChanged(Sensor s, int a) {}
                };
                sm.registerListener(proximityListener, prox, SensorManager.SENSOR_DELAY_NORMAL);
            } else if (proximityListener != null) {
                sm.unregisterListener(proximityListener);
                proximityListener = null;
            }
        });
    }

    /**
     * Called when the activity leaves the foreground (onStop): stop the
     * accelerometer and proximity sensor so they don't drain the battery while
     * the app isn't visible. The "wanted" flags are kept so foregrounding can
     * restore the sensors.
     */
    void pauseForBackground() {
        SensorManager sm = (SensorManager) activity.getSystemService(Context.SENSOR_SERVICE);
        if (sm != null) {
            if (accelListener != null) { sm.unregisterListener(accelListener); accelListener = null; }
            if (proximityListener != null) { sm.unregisterListener(proximityListener); proximityListener = null; }
        }
    }

    /** Re-enable on foreground (onStart) any sensors the user had switched on. */
    void resumeForForeground() {
        if (motionWanted && accelListener == null) setMotion(1);
        if (proximityWanted && proximityListener == null) setProximity(1);
    }
}
