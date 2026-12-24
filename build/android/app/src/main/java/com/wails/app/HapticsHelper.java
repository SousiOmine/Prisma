package com.wails.app;

import android.app.Activity;
import android.content.Context;
import android.hardware.camera2.CameraCharacteristics;
import android.hardware.camera2.CameraManager;
import android.os.Build;
import android.os.Handler;
import android.os.VibrationEffect;
import android.os.Vibrator;
import android.util.Log;

/**
 * バイブレーション・ハプティクス・カメラのライト（トーチ）。
 * トーチの点灯状態はこのクラスが持つ。
 */
final class HapticsHelper {
    private static final String TAG = "WailsBridge";
    private final WailsBridge bridge;
    private final Activity activity;
    private final Handler mainHandler;
    private boolean torchOn = false;

    HapticsHelper(WailsBridge bridge) {
        this.bridge = bridge;
        this.activity = bridge.getActivity();
        this.mainHandler = bridge.getMainHandler();
    }

    void vibrate(int durationMs) {
        try {
            Vibrator vibrator = (Vibrator) activity.getSystemService(Context.VIBRATOR_SERVICE);
            if (vibrator == null || !vibrator.hasVibrator()) {
                return;
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                vibrator.vibrate(VibrationEffect.createOneShot(durationMs, VibrationEffect.DEFAULT_AMPLITUDE));
            } else {
                vibrator.vibrate(durationMs);
            }
        } catch (Exception e) {
            Log.e(TAG, "vibrate failed", e);
        }
    }

    /**
     * Toggle the camera flash (torch). Emits "common:torch" with the resulting
     * state and availability.
     */
    void setTorch(final int enabled) {
        mainHandler.post(() -> {
            try {
                CameraManager cm = (CameraManager) activity.getSystemService(Context.CAMERA_SERVICE);
                String flashId = null;
                for (String id : cm.getCameraIdList()) {
                    Boolean hasFlash = cm.getCameraCharacteristics(id)
                            .get(CameraCharacteristics.FLASH_INFO_AVAILABLE);
                    if (Boolean.TRUE.equals(hasFlash)) {
                        flashId = id;
                        break;
                    }
                }
                if (flashId == null) {
                    bridge.emitEvent("common:torch", "{\"on\":false,\"available\":false}");
                    return;
                }
                cm.setTorchMode(flashId, enabled != 0);
                torchOn = enabled != 0;
                bridge.emitEvent("common:torch",
                        enabled != 0 ? "{\"on\":true,\"available\":true}"
                                     : "{\"on\":false,\"available\":true}");
            } catch (Exception e) {
                Log.e(TAG, "setTorch failed", e);
                bridge.emitEvent("common:torch", "{\"on\":false,\"available\":false}");
            }
        });
    }

    /**
     * Play a haptic pattern via the Vibrator. type: impact-light|impact-medium|
     * impact-heavy|success|warning|error|selection.
     */
    void haptic(final String type) {
        try {
            Vibrator vibrator = (Vibrator) activity.getSystemService(Context.VIBRATOR_SERVICE);
            if (vibrator == null || !vibrator.hasVibrator()) return;
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                int effect;
                switch (type) {
                    case "impact-heavy": case "error":
                        effect = VibrationEffect.EFFECT_HEAVY_CLICK; break;
                    case "impact-light": case "selection":
                        effect = VibrationEffect.EFFECT_TICK; break;
                    case "success": case "warning": case "impact-medium": default:
                        effect = VibrationEffect.EFFECT_CLICK; break;
                }
                vibrator.vibrate(VibrationEffect.createPredefined(effect));
            } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                long ms = "impact-heavy".equals(type) || "error".equals(type) ? 40
                        : "impact-light".equals(type) || "selection".equals(type) ? 10 : 20;
                vibrator.vibrate(VibrationEffect.createOneShot(ms, VibrationEffect.DEFAULT_AMPLITUDE));
            } else {
                vibrator.vibrate(20);
            }
        } catch (Exception e) {
            Log.e(TAG, "haptic failed", e);
        }
    }

    /**
     * Called on the main thread when the activity leaves the foreground: switch
     * the torch off if it was on so it does not drain the battery while the app
     * isn't visible.
     */
    void pauseForBackground() {
        if (torchOn) {
            setTorch(0); // turns the torch off, emits common:torch and clears torchOn
        }
    }
}
