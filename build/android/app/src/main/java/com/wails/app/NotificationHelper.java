package com.wails.app;

import android.app.Activity;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.content.Context;
import android.content.pm.PackageManager;
import android.os.Build;
import android.os.Handler;
import android.util.Log;
import android.widget.Toast;

import androidx.core.app.NotificationCompat;

import org.json.JSONObject;

/**
 * トースト表示とローカル通知の投稿。WailsBridge から委譲される。
 */
final class NotificationHelper {
    private static final String TAG = "WailsBridge";
    private final WailsBridge bridge;
    private final Activity activity;
    private final Handler mainHandler;

    NotificationHelper(WailsBridge bridge) {
        this.bridge = bridge;
        this.activity = bridge.getActivity();
        this.mainHandler = bridge.getMainHandler();
    }

    void showToast(final String message) {
        mainHandler.post(() -> Toast.makeText(activity, message, Toast.LENGTH_SHORT).show());
    }

    /**
     * Post a local notification. json: {"title","body"}. Requests the
     * POST_NOTIFICATIONS runtime permission on Android 13+.
     */
    void postNotification(final String json) {
        mainHandler.post(() -> {
            try {
                JSONObject opts = new JSONObject(json);
                String title = opts.optString("title", "Notification");
                String body = opts.optString("body", "");
                String channelId = "wails_default";
                NotificationManager nm =
                        (NotificationManager) activity.getSystemService(Context.NOTIFICATION_SERVICE);
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    NotificationChannel ch = new NotificationChannel(
                            channelId, "General", NotificationManager.IMPORTANCE_DEFAULT);
                    nm.createNotificationChannel(ch);
                }
                if (Build.VERSION.SDK_INT >= 33 && activity.checkSelfPermission(
                        "android.permission.POST_NOTIFICATIONS") != PackageManager.PERMISSION_GRANTED) {
                    activity.requestPermissions(
                            new String[]{"android.permission.POST_NOTIFICATIONS"}, 1001);
                }
                Notification n = new NotificationCompat.Builder(activity, channelId)
                        .setSmallIcon(android.R.drawable.ic_dialog_info)
                        .setContentTitle(title)
                        .setContentText(body)
                        .setAutoCancel(true)
                        .build();
                nm.notify((int) (System.currentTimeMillis() & 0x0fffffff), n);
                bridge.emitEvent("common:notification", "{\"ok\":true}");
            } catch (Exception e) {
                Log.e(TAG, "postNotification failed", e);
                bridge.emitEvent("common:notification", "{\"ok\":false}");
            }
        });
    }
}
