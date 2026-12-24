package com.wails.app;

import android.annotation.SuppressLint;
import android.content.Intent;
import android.content.res.Configuration;
import android.net.Uri;
import android.os.Bundle;
import android.util.Log;
import android.webkit.ConsoleMessage;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebChromeClient.FileChooserParams;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;

import androidx.activity.OnBackPressedCallback;
import androidx.annotation.Nullable;
import androidx.appcompat.app.AppCompatActivity;

import org.json.JSONObject;

/**
 * MainActivity hosts the WebView and manages the Wails application lifecycle.
 * It uses WebViewAssetLoader to serve assets from the Go library without
 * requiring a network server.
 *
 * 端末機能のうちカメラ撮影・ファイル選択・フォルダ選択・システムイベント・
 * リクエスト振り分けは同じパッケージのヘルパークラスへ分けている。
 */
public class MainActivity extends AppCompatActivity {
    private static final String TAG = "WailsActivity";
    private static final boolean DEBUG = BuildConfig.DEBUG;
    private static final String WAILS_SCHEME = "https";
    private static final String WAILS_HOST = "wails.localhost";

    private WebView webView;
    private Uri devServer;
    private WailsBridge bridge;
    private AssetRequestRouter assetRouter;
    private SystemEvents systemEvents;
    private CaptureController captureController;
    private LibraryFolderPicker folderPicker;
    private FilePickerController filePickerController;

    // Text shared into Prisma from another app (ACTION_SEND). It is held
    // until the page has loaded, then emitted as the "prisma:share" event.
    private String pendingShareText;
    private String pendingShareSubject;
    private boolean pageReady = false;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_main);

        String devURL = WailsBridge.devServerURL(this);
        if (devURL != null) devServer = Uri.parse(devURL);

        // Initialize the native Go library
        bridge = new WailsBridge(this);
        bridge.initialize();

        // 端末機能のコントローラーを用意してから WebView を設定する
        ContentUriCache uriCache = new ContentUriCache(this);
        captureController = new CaptureController(this, bridge, uriCache);
        filePickerController = new FilePickerController(this, bridge, uriCache);
        folderPicker = new LibraryFolderPicker(this, bridge);
        systemEvents = new SystemEvents(this, bridge);
        assetRouter = new AssetRequestRouter(bridge, devServer, captureController);

        // Set up WebView
        setupWebView();

        // Route the back gesture through the AndroidX dispatcher. On Android
        // 16 the predictive back gesture no longer calls onBackPressed(), so
        // an override there would never run and back would finish the app
        // even from the editor.
        getOnBackPressedDispatcher().addCallback(this, new OnBackPressedCallback(true) {
            @Override
            public void handleOnBackPressed() {
                handleBack();
            }
        });

        // Load the application
        loadApplication();

        // The app may have been started by the system share sheet.
        deliverShareIntent(getIntent());
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        deliverShareIntent(intent);
    }

    /** Reads an ACTION_SEND text intent and queues its text for the frontend. */
    private void deliverShareIntent(Intent intent) {
        if (intent == null || !Intent.ACTION_SEND.equals(intent.getAction())) return;
        String type = intent.getType();
        if (type == null || !type.startsWith("text/")) return;
        String text = intent.getStringExtra(Intent.EXTRA_TEXT);
        if (text == null || text.trim().isEmpty()) return;
        pendingShareText = text;
        pendingShareSubject = intent.getStringExtra(Intent.EXTRA_SUBJECT);
        emitPendingShare();
    }

    private void emitPendingShare() {
        if (!pageReady || bridge == null || pendingShareText == null) return;
        String text = pendingShareText;
        String subject = pendingShareSubject;
        pendingShareText = null;
        pendingShareSubject = null;
        try {
            JSONObject json = new JSONObject();
            json.put("text", text);
            if (subject != null && !subject.isEmpty()) json.put("subject", subject);
            bridge.emitEvent("prisma:share", json.toString());
        } catch (Exception e) {
            Log.e(TAG, "prisma:share: " + e.getMessage());
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    private void setupWebView() {
        webView = findViewById(R.id.webview);
        bridge.setWebView(webView);

        // Configure WebView settings
        WebSettings settings = webView.getSettings();
        settings.setJavaScriptEnabled(true);
        settings.setDomStorageEnabled(true);
        settings.setDatabaseEnabled(true);
        settings.setAllowFileAccess(false);
        settings.setAllowContentAccess(false);
        settings.setMediaPlaybackRequiresUserGesture(false);
        settings.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);

        // Enable debugging in debug builds
        if (DEBUG) {
            WebView.setWebContentsDebuggingEnabled(true);
        }

        // Set up WebView client to intercept requests
        webView.setWebViewClient(new WebViewClient() {
            @Nullable
            @Override
            public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest request) {
                WebResourceResponse response = assetRouter.intercept(request);
                if (response != null) {
                    return response;
                }
                return super.shouldInterceptRequest(view, request);
            }

            @Override
            public void onPageFinished(WebView view, String url) {
                super.onPageFinished(view, url);
                if (DEBUG) Log.d(TAG, "Page loaded: " + url);
                bridge.onPageFinished(url);
                pageReady = true;
                emitPendingShare();
                // Now that JS listeners are mounted, push a snapshot of the
                // current battery / network / theme so the UI starts populated.
                systemEvents.emitSnapshot();
            }
        });

        // Add JavaScript interface for Go communication
        webView.addJavascriptInterface(new WailsJSBridge(bridge, webView, this), "wails");

        // A WebChromeClient is required for HTML <input type="file"> elements to
        // work; without onShowFileChooser the WebView silently ignores clicks on
        // file inputs. It also forwards JS console messages to logcat for
        // debugging. Note: in-page permission prompts (geolocation, getUserMedia)
        // require an onPermissionRequest override which is not provided here;
        // those requests will be denied by the default implementation until a
        // scoped permissions handler is added.
        webView.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onConsoleMessage(ConsoleMessage msg) {
                if (DEBUG) {
                    Log.d(TAG, "[WebView] " + msg.messageLevel() + ": " + msg.message()
                            + " (" + msg.sourceId() + ":" + msg.lineNumber() + ")");
                }
                return true;
            }

            @Override
            public boolean onShowFileChooser(WebView view,
                                             ValueCallback<Uri[]> filePathCallback,
                                             FileChooserParams fileChooserParams) {
                return filePickerController.onShowFileChooser(filePathCallback, fileChooserParams);
            }
        });
    }

    private void loadApplication() {
        String url = devServer != null ? devServer.toString() + "/" : WAILS_SCHEME + "://" + WAILS_HOST + "/";
        if (DEBUG) Log.d(TAG, "Loading URL: " + url);
        webView.loadUrl(url);
    }

    /**
     * Launch the system camera to capture a photo (video=false) or a video
     * (video=true). The capture is written to a FileProvider URI in the cache and
     * the result is delivered to JS as a "common:capture" event.
     */
    public void launchCameraCapture(boolean video) {
        captureController.launchCameraCapture(video);
    }

    @Override
    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] grantResults) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults);
        if (requestCode == CaptureController.CAMERA_PERMISSION_REQUEST) {
            captureController.onCameraPermissionResult(grantResults);
            return;
        }
        if (requestCode == LibraryFolderPicker.STORAGE_PERMISSION_REQUEST) {
            folderPicker.onStoragePermissionResult();
            return;
        }
        if (bridge != null) {
            bridge.onRequestPermissionsResult(requestCode, grantResults);
        }
    }

    /**
     * Launch the system document picker. Results are copied into the app's
     * cache directory so Go receives real filesystem paths. Called by
     * WailsBridge on the main thread.
     */
    public void launchFilePicker(int callbackID, boolean multiple) {
        filePickerController.launchFilePicker(callbackID, multiple);
    }

    /**
     * Starts the picker flow for an existing library folder. Called from JS
     * through WailsJSBridge on a background thread, so the work is posted to
     * the UI thread. The result goes to JS as the "prisma:library-folder"
     * event: {"path": "..."}, {"cancelled": true} or {"error": "..."}.
     */
    public void pickLibraryFolder() {
        folderPicker.pickLibraryFolder();
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, @Nullable Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == LibraryFolderPicker.LIBRARY_FOLDER_REQUEST) {
            folderPicker.handleLibraryFolderResult(resultCode, data);
            return;
        }
        if (requestCode == LibraryFolderPicker.ALL_FILES_ACCESS_REQUEST) {
            folderPicker.handleAllFilesAccessResult();
            return;
        }
        if (requestCode == CaptureController.PHOTO_CAPTURE_REQUEST
                || requestCode == CaptureController.VIDEO_CAPTURE_REQUEST) {
            captureController.handleCaptureResult(resultCode, data);
            return;
        }
        if (requestCode == FilePickerController.WEBVIEW_FILE_CHOOSER_REQUEST) {
            filePickerController.handleWebViewFileChooserResult(resultCode, data);
            return;
        }
        if (requestCode != FilePickerController.FILE_PICKER_REQUEST) {
            return;
        }
        filePickerController.handleFilePickerResult(resultCode, data);
    }

    /**
     * Execute JavaScript in the WebView from the Go side
     */
    public void executeJavaScript(final String js) {
        runOnUiThread(() -> {
            if (webView != null) {
                webView.evaluateJavascript(js, null);
            }
        });
    }

    @Override
    public void onConfigurationChanged(Configuration newConfig) {
        super.onConfigurationChanged(newConfig);
        // Fires for light/dark switches because the manifest lists uiMode in
        // android:configChanges (otherwise the activity would be recreated).
        systemEvents.emitTheme();
    }

    @Override
    protected void onStart() {
        super.onStart();
        // Battery: only monitor system events while the app is visible.
        systemEvents.register();
        if (bridge != null) {
            bridge.onStart();
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        if (bridge != null) {
            bridge.onResume();
        }
    }

    @Override
    protected void onPause() {
        super.onPause();
        if (bridge != null) {
            bridge.onPause();
        }
    }

    @Override
    protected void onStop() {
        super.onStop();
        systemEvents.unregister();
        if (bridge != null) {
            bridge.onStop();
        }
    }

    @Override
    public void onLowMemory() {
        super.onLowMemory();
        if (bridge != null) {
            bridge.onLowMemory();
        }
    }

    @Override
    protected void onDestroy() {
        super.onDestroy();
        systemEvents.unregister();
        if (bridge != null) {
            bridge.shutdown();
        }
        if (webView != null) {
            webView.destroy();
        }
    }

    // Asks the web app to consume the back gesture first: it closes dialogs and
    // menus, leaves the editor for the list and closes the sidebar. The page
    // installs window.__prismaAndroidBack and answers "handled" when it
    // consumed the gesture. Otherwise the WebView history or the activity's
    // default back (finish) runs.
    private void handleBack() {
        if (webView == null) {
            finish();
            return;
        }
        webView.evaluateJavascript(
                "(function(){try{return window.__prismaAndroidBack?window.__prismaAndroidBack():'unhandled';}catch(e){return 'unhandled';}})()",
                value -> {
                    if (!"\"handled\"".equals(value)) {
                        defaultBack();
                    }
                });
    }

    private void defaultBack() {
        if (webView != null && webView.canGoBack()) {
            webView.goBack();
        } else if (!isFinishing()) {
            finish();
        }
    }
}
