package com.wails.app;

import android.app.Activity;
import android.os.Build;
import android.os.Handler;
import android.view.View;
import android.view.WindowInsets;

import org.json.JSONObject;

/**
 * ソフトウェアキーボードの開閉を WindowInsets で監視し、
 * "common:keyboard" イベントとして送出する。
 */
final class KeyboardHelper {
    private final WailsBridge bridge;
    private final Activity activity;
    private final Handler mainHandler;
    private View.OnApplyWindowInsetsListener keyboardListener;

    KeyboardHelper(WailsBridge bridge) {
        this.bridge = bridge;
        this.activity = bridge.getActivity();
        this.mainHandler = bridge.getMainHandler();
    }

    /**
     * Watch (1) / unwatch (0) the soft keyboard, emitting "common:keyboard"
     * {visible,height} (height in px) via an inset listener on the content view.
     */
    void setKeyboardWatch(final int enabled) {
        // Before Android 15 the window is not drawn edge to edge and
        // adjustResize shrinks it for the keyboard, so the IME height is not
        // needed. Installing the listener there would replace the decor
        // view's own insets handling.
        if (Build.VERSION.SDK_INT < 35) return;
        mainHandler.post(() -> {
            final View content = activity.getWindow().getDecorView();
            if (enabled != 0) {
                if (keyboardListener != null) return;
                keyboardListener = (v, insets) -> {
                    int imeHeight = insets.getInsets(WindowInsets.Type.ime()).bottom;
                    boolean visible = insets.isVisible(WindowInsets.Type.ime());
                    emitKeyboard(visible, imeHeight);
                    return insets;
                };
                content.setOnApplyWindowInsetsListener(keyboardListener);
                content.requestApplyInsets();
            } else if (keyboardListener != null) {
                content.setOnApplyWindowInsetsListener(null);
                keyboardListener = null;
            }
        });
    }

    private void emitKeyboard(boolean visible, int height) {
        try {
            bridge.emitEvent("common:keyboard",
                    new JSONObject().put("visible", visible).put("height", height).toString());
        } catch (Exception ignored) {
        }
    }
}
