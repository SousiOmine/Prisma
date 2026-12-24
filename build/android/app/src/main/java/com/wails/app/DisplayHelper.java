package com.wails.app;

import android.app.Activity;
import android.content.pm.ActivityInfo;
import android.content.res.Configuration;
import android.os.Build;
import android.os.Handler;
import android.provider.Settings;
import android.util.Log;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;

import org.json.JSONObject;

/**
 * 画面の明るさ・向き・常時点灯・ステータスバー・スクリーンショット抑止を扱う。
 * WailsBridge の公開メソッドから委譲される。
 */
final class DisplayHelper {
    private static final String TAG = "WailsBridge";
    private final WailsBridge bridge;
    private final Activity activity;
    private final Handler mainHandler;

    DisplayHelper(WailsBridge bridge) {
        this.bridge = bridge;
        this.activity = bridge.getActivity();
        this.mainHandler = bridge.getMainHandler();
    }

    /**
     * Keep the screen on (1) or release the hold (0) via FLAG_KEEP_SCREEN_ON.
     */
    void setKeepAwake(final int enabled) {
        mainHandler.post(() -> {
            if (enabled != 0) {
                activity.getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
            } else {
                activity.getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
            }
        });
    }

    /**
     * Set window brightness, 0-100. A negative value restores the system default.
     */
    void setBrightness(final int pct) {
        mainHandler.post(() -> {
            try {
                WindowManager.LayoutParams lp = activity.getWindow().getAttributes();
                lp.screenBrightness = pct < 0 ? WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE
                                              : Math.max(0.01f, Math.min(1f, pct / 100f));
                activity.getWindow().setAttributes(lp);
            } catch (Exception e) {
                Log.e(TAG, "setBrightness failed", e);
            }
        });
    }

    /**
     * Current brightness as {"value": 0.0-1.0}. Falls back to the system
     * brightness setting when the window has not overridden it.
     */
    String getBrightnessJson() {
        try {
            float v = activity.getWindow().getAttributes().screenBrightness;
            if (v < 0) {
                int sys = Settings.System.getInt(activity.getContentResolver(),
                        Settings.System.SCREEN_BRIGHTNESS, 128);
                v = sys / 255f;
            }
            return new JSONObject().put("value", v).toString();
        } catch (Exception e) {
            return "{\"value\":-1}";
        }
    }

    /**
     * Lock orientation to "portrait", "landscape" or "auto".
     */
    void setOrientation(final String mode) {
        mainHandler.post(() -> {
            int o = ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED;
            if ("portrait".equals(mode)) o = ActivityInfo.SCREEN_ORIENTATION_PORTRAIT;
            else if ("landscape".equals(mode)) o = ActivityInfo.SCREEN_ORIENTATION_LANDSCAPE;
            activity.setRequestedOrientation(o);
        });
    }

    /**
     * Current orientation as {"orientation":"portrait"|"landscape"}.
     */
    String getOrientationJson() {
        int o = activity.getResources().getConfiguration().orientation;
        String s = o == Configuration.ORIENTATION_LANDSCAPE ? "landscape" : "portrait";
        try {
            return new JSONObject().put("orientation", s).toString();
        } catch (Exception e) {
            return "{\"orientation\":\"" + s + "\"}";
        }
    }

    /**
     * Set status-bar appearance. json: {"style":"light|dark|default","hidden":bool}.
     * "light" = light (white) icons; "dark" = dark icons.
     */
    void setStatusBar(final String json) {
        mainHandler.post(() -> {
            try {
                JSONObject opts = new JSONObject(json);
                String style = opts.optString("style", "default");
                boolean hidden = opts.optBoolean("hidden", false);

                String color = opts.has("color") ? opts.optString("color") : null;

                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                    WindowInsetsController c = activity.getWindow().getInsetsController();
                    if (c != null) {
                        if ("dark".equals(style)) {
                            c.setSystemBarsAppearance(
                                    WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS,
                                    WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS);
                        } else if ("light".equals(style)) {
                            c.setSystemBarsAppearance(0,
                                    WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS);
                        }
                        if (hidden) c.hide(WindowInsets.Type.statusBars());
                        else c.show(WindowInsets.Type.statusBars());
                    }
                } else {
                    int vis = activity.getWindow().getDecorView().getSystemUiVisibility();
                    if ("dark".equals(style)) vis |= View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR;
                    else if ("light".equals(style)) vis &= ~View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR;
                    if (hidden) vis |= View.SYSTEM_UI_FLAG_FULLSCREEN;
                    else vis &= ~View.SYSTEM_UI_FLAG_FULLSCREEN;
                    activity.getWindow().getDecorView().setSystemUiVisibility(vis);
                }

                // appicon color
                if (color != null && !color.isEmpty()) {
                    try {
                        activity.getWindow().setStatusBarColor(android.graphics.Color.parseColor(color));
                    } catch (IllegalArgumentException e) {
                        Log.e(TAG, "setStatusBar: invalid color \"" + color + "\"", e);
                    }
                }
            } catch (Exception e) {
                Log.e(TAG, "setStatusBar failed", e);
            }
        });
    }

    /**
     * Toggle FLAG_SECURE (blocks screenshots & screen recording). Reports the new
     * state as "common:screenCapture" {protected}.
     */
    void setScreenProtect(final int enabled) {
        mainHandler.post(() -> {
            if (enabled != 0) {
                activity.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
            } else {
                activity.getWindow().clearFlags(WindowManager.LayoutParams.FLAG_SECURE);
            }
            bridge.emitEvent("common:screenCapture",
                    "{\"protected\":" + (enabled != 0 ? "true" : "false") + "}");
        });
    }
}
