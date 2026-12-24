package com.wails.app;

import android.app.Activity;
import android.content.Intent;
import android.net.Uri;
import android.util.Log;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient.FileChooserParams;

import androidx.annotation.Nullable;

import java.util.ArrayList;
import java.util.List;

/**
 * ファイル選択（ACTION_OPEN_DOCUMENT）と、WebView の <input type="file">
 * によるファイル選択の結果を扱う。待機中のコールバックと変換 ID はこのクラスが持つ。
 */
final class FilePickerController {
    private static final String TAG = "WailsActivity";
    private static final boolean DEBUG = BuildConfig.DEBUG;
    static final int FILE_PICKER_REQUEST = 7001;
    static final int WEBVIEW_FILE_CHOOSER_REQUEST = 7004;

    private final Activity activity;
    private final WailsBridge bridge;
    private final ContentUriCache cache;
    // The Go-side dialog ID of the in-flight file picker (-1 when idle)
    private int pendingFilePickerCallbackID = -1;
    // In-flight callback for an HTML <input type="file"> chooser opened by the
    // WebView's WebChromeClient (null when idle).
    private ValueCallback<Uri[]> webViewFileChooserCallback;

    FilePickerController(Activity activity, WailsBridge bridge, ContentUriCache cache) {
        this.activity = activity;
        this.bridge = bridge;
        this.cache = cache;
    }

    /**
     * Launch the system document picker. Results are copied into the app's
     * cache directory so Go receives real filesystem paths. Called by
     * WailsBridge on the main thread.
     */
    void launchFilePicker(int callbackID, boolean multiple) {
        synchronized (this) {
            if (pendingFilePickerCallbackID != -1) {
                // Only one picker can be in flight
                bridge.filePickerDone(callbackID);
                return;
            }
            pendingFilePickerCallbackID = callbackID;
        }

        Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT);
        intent.addCategory(Intent.CATEGORY_OPENABLE);
        intent.setType("*/*");
        intent.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, multiple);
        try {
            activity.startActivityForResult(intent, FILE_PICKER_REQUEST);
        } catch (Exception e) {
            Log.e(TAG, "Failed to launch file picker", e);
            pendingFilePickerCallbackID = -1;
            bridge.filePickerDone(callbackID);
        }
    }

    /**
     * WebView の WebChromeClient から呼ばれる。以前の待機中 chooser を
     * 取り消してからシステムのファイル選択を開く。
     */
    boolean onShowFileChooser(ValueCallback<Uri[]> filePathCallback,
                              FileChooserParams fileChooserParams) {
        // Cancel any previous, still-pending chooser before starting a new one.
        if (webViewFileChooserCallback != null) {
            webViewFileChooserCallback.onReceiveValue(null);
        }
        webViewFileChooserCallback = filePathCallback;

        Intent intent = fileChooserParams.createIntent();
        try {
            activity.startActivityForResult(intent, WEBVIEW_FILE_CHOOSER_REQUEST);
        } catch (android.content.ActivityNotFoundException e) {
            webViewFileChooserCallback = null;
            filePathCallback.onReceiveValue(null);
            return false;
        }
        return true;
    }

    /** WEBVIEW_FILE_CHOOSER_REQUEST の結果を WebView のコールバックへ返す。 */
    void handleWebViewFileChooserResult(int resultCode, @Nullable Intent data) {
        if (webViewFileChooserCallback == null) {
            return;
        }
        Uri[] results = null;
        if (resultCode == Activity.RESULT_OK && data != null) {
            if (data.getClipData() != null) {
                // Multiple selection (<input type="file" multiple>) is
                // returned as ClipData. FileChooserParams.parseResult only
                // reads getData(), so it would drop all but one (and return
                // null when getData() is empty) — read every item explicitly.
                int count = data.getClipData().getItemCount();
                java.util.List<Uri> validated = new java.util.ArrayList<>(count);
                for (int i = 0; i < count; i++) {
                    Uri uri = data.getClipData().getItemAt(i).getUri();
                    if (isFileChooserUriSafe(uri)) validated.add(uri);
                }
                if (!validated.isEmpty()) {
                    results = validated.toArray(new Uri[0]);
                }
            } else if (data.getData() != null) {
                Uri uri = data.getData();
                if (isFileChooserUriSafe(uri)) {
                    results = new Uri[]{ uri };
                }
            }
        }
        if (results == null) {
            // Fallback for pickers that report the result differently.
            results = FileChooserParams.parseResult(resultCode, data);
        }
        webViewFileChooserCallback.onReceiveValue(results);
        webViewFileChooserCallback = null;
    }

    /** FILE_PICKER_REQUEST の結果をキャッシュへコピーし、Go へ通知する。 */
    void handleFilePickerResult(int resultCode, @Nullable Intent data) {
        final int callbackID = pendingFilePickerCallbackID;
        pendingFilePickerCallbackID = -1;
        if (callbackID == -1) {
            return;
        }

        final List<Uri> uris = new ArrayList<>();
        if (resultCode == Activity.RESULT_OK && data != null) {
            if (data.getClipData() != null) {
                for (int i = 0; i < data.getClipData().getItemCount(); i++) {
                    uris.add(data.getClipData().getItemAt(i).getUri());
                }
            } else if (data.getData() != null) {
                uris.add(data.getData());
            }
        }

        // Copy the documents off the main thread, then notify Go
        new Thread(() -> {
            for (Uri uri : uris) {
                String path = cache.copyUriToCache(uri);
                if (path != null) {
                    bridge.filePickerResult(callbackID, path);
                }
            }
            bridge.filePickerDone(callbackID);
        }).start();
    }

    /**
     * Validate that a file-chooser URI is safe to pass to the WebView.
     * Rejects file:// URIs pointing at the app's own private data (a malicious
     * third-party picker could return such URIs to exfiltrate sensitive files).
     * Only content:// URIs (the standard document-picker output) are accepted.
     */
    private boolean isFileChooserUriSafe(Uri uri) {
        if (uri == null) return false;
        String scheme = uri.getScheme();
        // content:// URIs are the standard, safe output of document pickers.
        if ("content".equals(scheme)) return true;
        // Reject file:// URIs — they can point at app-private data.
        // Also reject anything else (null scheme, unknown schemes).
        if (DEBUG) Log.w(TAG, "Rejected unsafe file-chooser URI: " + uri);
        return false;
    }
}
