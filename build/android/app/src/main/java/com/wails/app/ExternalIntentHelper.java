package com.wails.app;

import android.app.Activity;
import android.content.Intent;
import android.net.Uri;
import android.os.Handler;
import android.util.Log;

import org.json.JSONObject;

/**
 * 共有シートと外部ブラウザの起動。WailsBridge から委譲される。
 */
final class ExternalIntentHelper {
    private static final String TAG = "WailsBridge";
    private final Activity activity;
    private final Handler mainHandler;

    ExternalIntentHelper(WailsBridge bridge) {
        this.activity = bridge.getActivity();
        this.mainHandler = bridge.getMainHandler();
    }

    /**
     * Present the Android share chooser. json: {"text": "...", "url": "..."}.
     */
    void share(final String json) {
        mainHandler.post(() -> {
            try {
                JSONObject opts = new JSONObject(json);
                String text = opts.optString("text", "");
                String url = opts.optString("url", "");
                StringBuilder body = new StringBuilder();
                if (!text.isEmpty()) body.append(text);
                if (!url.isEmpty()) {
                    if (body.length() > 0) body.append("\n");
                    body.append(url);
                }
                if (body.length() == 0) return;
                Intent send = new Intent(Intent.ACTION_SEND);
                send.setType("text/plain");
                send.putExtra(Intent.EXTRA_TEXT, body.toString());
                Intent chooser = Intent.createChooser(send, null);
                chooser.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                activity.startActivity(chooser);
            } catch (Exception e) {
                Log.e(TAG, "share failed", e);
            }
        });
    }

    /**
     * Open a URL in the system browser.
     */
    void openURL(final String url) {
        mainHandler.post(() -> {
            try {
                Intent view = new Intent(Intent.ACTION_VIEW, Uri.parse(url));
                view.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                activity.startActivity(view);
            } catch (Exception e) {
                Log.e(TAG, "openURL failed", e);
            }
        });
    }
}
