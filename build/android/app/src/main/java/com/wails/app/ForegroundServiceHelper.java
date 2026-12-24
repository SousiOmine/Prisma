package com.wails.app;

import android.app.Activity;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.os.Build;
import android.os.Handler;
import android.util.Log;

import androidx.core.content.ContextCompat;

import org.json.JSONObject;

/**
 * バックグラウンド作業用のフォアグラウンドサービスの開始と停止。
 * WailsBridge の公開メソッドから委譲される。
 */
final class ForegroundServiceHelper {
    private static final String TAG = "WailsBridge";
    private final WailsBridge bridge;
    private final Activity activity;
    private final Handler mainHandler;

    ForegroundServiceHelper(WailsBridge bridge) {
        this.bridge = bridge;
        this.activity = bridge.getActivity();
        this.mainHandler = bridge.getMainHandler();
    }

    /**
     * Start a foreground service that keeps the process alive for long-running
     * background work (with an ongoing notification). json: {"title","text"}.
     */
    void startForegroundService(final String json) {
        mainHandler.post(() -> {
            try {
                String title = "Wails", text = "Running in the background";
                try {
                    JSONObject o = new JSONObject(json);
                    title = o.optString("title", title);
                    text = o.optString("text", text);
                } catch (Exception ignored) {
                }
                if (Build.VERSION.SDK_INT >= 33 && activity.checkSelfPermission(
                        "android.permission.POST_NOTIFICATIONS") != PackageManager.PERMISSION_GRANTED) {
                    activity.requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"}, 1003);
                }
                Intent i = new Intent(activity, WailsForegroundService.class);
                i.setAction(WailsForegroundService.ACTION_START);
                i.putExtra("title", title);
                i.putExtra("text", text);
                ContextCompat.startForegroundService(activity, i);
                bridge.emitEvent("android:foregroundService", "{\"running\":true}");
            } catch (Exception e) {
                Log.e(TAG, "startForegroundService failed", e);
                bridge.emitEvent("android:foregroundService", "{\"running\":false,\"error\":\"failed to start\"}");
            }
        });
    }

    /** Stop the foreground service. */
    void stopForegroundService() {
        mainHandler.post(() -> {
            try {
                activity.stopService(new Intent(activity, WailsForegroundService.class));
                bridge.emitEvent("android:foregroundService", "{\"running\":false}");
            } catch (Exception e) {
                Log.e(TAG, "stopForegroundService failed", e);
            }
        });
    }
}
