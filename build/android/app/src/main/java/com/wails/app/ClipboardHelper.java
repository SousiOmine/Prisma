package com.wails.app;

import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.util.Log;

/**
 * クリップボードの読み書き。WailsBridge の公開メソッドから委譲される。
 * 読み取りは Android 10 以降フォーカスが必要になる点は従来どおり。
 */
final class ClipboardHelper {
    private static final String TAG = "WailsBridge";
    private final WailsBridge bridge;

    ClipboardHelper(WailsBridge bridge) {
        this.bridge = bridge;
    }

    void setClipboardText(String text) {
        try {
            ClipboardManager cm = (ClipboardManager) bridge.getActivity().getSystemService(Context.CLIPBOARD_SERVICE);
            cm.setPrimaryClip(ClipData.newPlainText("wails", text));
        } catch (Exception e) {
            Log.e(TAG, "setClipboardText failed", e);
        }
    }

    String getClipboardText() {
        try {
            ClipboardManager cm = (ClipboardManager) bridge.getActivity().getSystemService(Context.CLIPBOARD_SERVICE);
            ClipData clip = cm.getPrimaryClip();
            if (clip != null && clip.getItemCount() > 0) {
                CharSequence text = clip.getItemAt(0).coerceToText(bridge.getActivity());
                return text != null ? text.toString() : "";
            }
        } catch (Exception e) {
            Log.e(TAG, "getClipboardText failed", e);
        }
        return "";
    }
}
