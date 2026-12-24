package com.wails.app;

import android.app.Activity;
import android.os.Handler;
import android.os.Looper;
import android.util.Log;
import android.webkit.WebView;

import org.json.JSONObject;

/**
 * WailsBridge manages the connection between the Java/Android side and the Go
 * native library. It handles:
 * - Loading and initializing the native Go library
 * - Serving asset requests from Go
 * - Passing messages between JavaScript and Go
 * - Native facilities the Go side calls via JNI (dialogs, clipboard,
 *   screen/device info, toasts, vibration, main-thread dispatch)
 *
 * 端末機能ごとの実装は同じパッケージのヘルパークラスに置き、ここでは公開
 * メソッドの名前・引数・戻り値を保ったまま委譲する。
 */
public class WailsBridge {
    private static final String TAG = "WailsBridge";
    private static final boolean DEBUG = BuildConfig.DEBUG;

    static {
        // Load the native Go library
        System.loadLibrary("wails");
    }

    private final Activity activity;
    private final Handler mainHandler = new Handler(Looper.getMainLooper());
    private WebView webView;
    private volatile boolean initialized = false;

    // 機能ごとのヘルパー（各ヘルパーが自分の状態を持つ）
    // Phase D state: sensor listeners, speech engine and keyboard watcher are
    // retained so they can be registered and torn down on demand.
    // Battery: remember the user's intent so sensors paused while the app is
    // backgrounded can be restored on foreground; the torch is switched off.
    private final ClipboardHelper clipboardHelper;
    private final ExternalIntentHelper externalIntentHelper;
    private final DeviceInfoHelper deviceInfoHelper;
    private final DisplayHelper displayHelper;
    private final BiometricHelper biometricHelper;
    private final SecureStorageHelper secureStorageHelper;
    private final NotificationHelper notificationHelper;
    private final ForegroundServiceHelper foregroundServiceHelper;
    private final HapticsHelper hapticsHelper;
    private final LocationHelper locationHelper;
    private final SensorHelper sensorHelper;
    private final SpeechHelper speechHelper;
    private final KeyboardHelper keyboardHelper;
    private final DialogHelper dialogHelper;

    // Native methods - implemented in Go
    private static native void nativeInit(WailsBridge bridge);
    private static native void nativeConfigureDev(String url, String ready, String token);
    private static native void nativeShutdown();
    private static native void nativeOnStart();
    private static native void nativeOnResume();
    private static native void nativeOnPause();
    private static native void nativeOnStop();
    private static native void nativeOnLowMemory();
    private static native void nativeOnPageFinished(String url);
    private static native byte[] nativeServeAsset(String path, String method, String headers);
    private static native String nativeHandleMessage(String message);
    private static native String nativeHandleRuntimeCall(String payload);
    private static native String nativeGetAssetMimeType(String path);
    private static native void nativeDialogCallback(int callbackID, int buttonIndex);
    private static native void nativeFilePickerResult(int callbackID, String path);
    private static native void nativeFilePickerDone(int callbackID);
    private static native void nativeMainThreadCallback(int callbackID);
    private static native void nativeEmitSystemEvent(String name, String json);
    private static native void nativeEmitEvent(String name, String json);

    /** The private CLI launch protocol is accepted only by debug apps over adb loopback. */
    public static String devServerURL(Activity activity) {
        if ((activity.getApplicationInfo().flags & android.content.pm.ApplicationInfo.FLAG_DEBUGGABLE) == 0) return null;
        android.content.Intent intent = activity.getIntent();
        String token = intent.getStringExtra("WAILS_INTERNAL_DEV_READY_TOKEN");
        String server = intent.getStringExtra("FRONTEND_DEVSERVER_URL");
        String ready = intent.getStringExtra("WAILS_INTERNAL_DEV_READY_URL");
        return token != null && !token.isEmpty() && isDevLoopbackURL(server) && isDevLoopbackURL(ready) ? server : null;
    }

    private static boolean isDevLoopbackURL(String value) {
        if (value == null) return false;
        android.net.Uri uri = android.net.Uri.parse(value);
        return "127.0.0.1".equals(uri.getHost()) && ("http".equals(uri.getScheme()) || "https".equals(uri.getScheme()));
    }

    public WailsBridge(Activity activity) {
        this.activity = activity;
        this.clipboardHelper = new ClipboardHelper(this);
        this.externalIntentHelper = new ExternalIntentHelper(this);
        this.deviceInfoHelper = new DeviceInfoHelper(this);
        this.displayHelper = new DisplayHelper(this);
        this.biometricHelper = new BiometricHelper(this);
        this.secureStorageHelper = new SecureStorageHelper(this);
        this.notificationHelper = new NotificationHelper(this);
        this.foregroundServiceHelper = new ForegroundServiceHelper(this);
        this.hapticsHelper = new HapticsHelper(this);
        this.locationHelper = new LocationHelper(this);
        this.sensorHelper = new SensorHelper(this);
        this.speechHelper = new SpeechHelper(this);
        this.keyboardHelper = new KeyboardHelper(this);
        this.dialogHelper = new DialogHelper(this);
    }

    /** ヘルパーから Activity を参照するためのパッケージ内アクセサ。 */
    Activity getActivity() {
        return activity;
    }

    /** ヘルパーからメインスレッドの Handler を参照するためのパッケージ内アクセサ。 */
    Handler getMainHandler() {
        return mainHandler;
    }

    /**
     * Initialize the native Go library
     */
    public void initialize() {
        if (initialized) {
            return;
        }
        try {
            String server = devServerURL(activity);
            if (server != null) {
                nativeConfigureDev(server,
                    activity.getIntent().getStringExtra("WAILS_INTERNAL_DEV_READY_URL"),
                    activity.getIntent().getStringExtra("WAILS_INTERNAL_DEV_READY_TOKEN"));
            }
            nativeInit(this);
            initialized = true;
            Log.i(TAG, "Wails bridge initialized");
        } catch (Exception e) {
            Log.e(TAG, "Failed to initialize Wails bridge", e);
        }
    }

    /**
     * Shutdown the native Go library
     */
    public void shutdown() {
        if (!initialized) {
            return;
        }
        try {
            nativeShutdown();
            initialized = false;
        } catch (Exception e) {
            Log.e(TAG, "Error during shutdown", e);
        }
    }

    /**
     * The WebView used for JavaScript execution. Must be set before the page
     * loads.
     */
    public void setWebView(WebView webView) {
        this.webView = webView;
    }

    // Lifecycle forwarding

    public void onStart() {
        if (initialized) nativeOnStart();
        resumeFeaturesForForeground();
    }

    public void onResume() {
        if (initialized) nativeOnResume();
    }

    public void onPause() {
        if (initialized) nativeOnPause();
    }

    public void onStop() {
        if (initialized) nativeOnStop();
        pauseFeaturesForBackground();
    }

    public void onLowMemory() {
        if (initialized) nativeOnLowMemory();
    }

    /**
     * Notify Go that the page finished loading.
     */
    public void onPageFinished(String url) {
        if (initialized) nativeOnPageFinished(url);
    }

    /**
     * Emit a "system:*" event (battery, network, lock, theme, lifecycle) to JS.
     * Called from the system-event receivers registered by MainActivity.
     */
    public void emitSystemEvent(String name, String json) {
        if (initialized) nativeEmitSystemEvent(name, json);
    }

    /**
     * Emit an arbitrary custom event with a JSON payload to JS. Used by the
     * mobile-feature bridges to deliver asynchronous results.
     */
    public void emitEvent(String name, String json) {
        if (initialized) nativeEmitEvent(name, json);
    }

    /**
     * Serve an asset from the Go asset server
     */
    public byte[] serveAsset(String path, String method, String headers) {
        if (!initialized) {
            Log.w(TAG, "Bridge not initialized, cannot serve asset: " + path);
            return null;
        }
        if (DEBUG) Log.d(TAG, "Serving asset: " + path);
        try {
            return nativeServeAsset(path, method, headers);
        } catch (Exception e) {
            Log.e(TAG, "Error serving asset: " + path, e);
            return null;
        }
    }

    /**
     * Get the MIME type for an asset
     */
    public String getAssetMimeType(String path) {
        if (!initialized) {
            return "application/octet-stream";
        }
        try {
            String mimeType = nativeGetAssetMimeType(path);
            return mimeType != null ? mimeType : "application/octet-stream";
        } catch (Exception e) {
            return "application/octet-stream";
        }
    }

    /**
     * Handle a message from JavaScript
     */
    public String handleMessage(String message) {
        if (!initialized) {
            Log.w(TAG, "Bridge not initialized, cannot handle message");
            return "{\"error\":\"Bridge not initialized\"}";
        }
        if (DEBUG) Log.d(TAG, "Message from JS: " + message);
        try {
            return nativeHandleMessage(message);
        } catch (Exception e) {
            Log.e(TAG, "Error handling message", e);
            return "{\"error\":\"" + e.getMessage() + "\"}";
        }
    }

    /**
     * Handle a runtime call from JavaScript (the Android transport).
     * The payload and response are JSON strings.
     */
    public String handleRuntimeCall(String payload) {
        if (!initialized) {
            return "{\"ok\":false,\"error\":\"Bridge not initialized\"}";
        }
        if (DEBUG) Log.d(TAG, "Runtime call: " + payload);
        try {
            return nativeHandleRuntimeCall(payload);
        } catch (Exception e) {
            Log.e(TAG, "Error in runtime call", e);
            return "{\"ok\":false,\"error\":\"" + e.getMessage() + "\"}";
        }
    }

    /**
     * Execute JavaScript in the WebView. Called from Go via JNI (any thread).
     */
    public void executeJavaScript(final String js) {
        final WebView view = webView;
        if (view == null) {
            Log.w(TAG, "executeJavaScript: no WebView attached");
            return;
        }
        mainHandler.post(() -> view.evaluateJavascript(js, null));
    }

    // Facilities called from Go via JNI

    /**
     * Screen metrics as JSON: hardware pixels, density and system bar insets.
     */
    public String getScreenInfoJson() {
        return deviceInfoHelper.getScreenInfoJson();
    }

    /**
     * Device information as JSON.
     */
    public String getDeviceInfoJson() {
        return deviceInfoHelper.getDeviceInfoJson();
    }

    public boolean isDarkMode() {
        return deviceInfoHelper.isDarkMode();
    }

    public boolean isMainThread() {
        return Looper.myLooper() == Looper.getMainLooper();
    }

    /**
     * Post a Go callback onto the Android main thread.
     */
    public void runOnMainThread(final int callbackID) {
        // Guard against the callback firing after shutdown() tore down the Go side
        mainHandler.post(() -> {
            if (initialized) nativeMainThreadCallback(callbackID);
        });
    }

    // Clipboard (note: reads on Android 10+ require input focus)

    public void setClipboardText(String text) {
        clipboardHelper.setClipboardText(text);
    }

    public String getClipboardText() {
        return clipboardHelper.getClipboardText();
    }

    public void showToast(final String message) {
        notificationHelper.showToast(message);
    }

    public void vibrate(int durationMs) {
        hapticsHelper.vibrate(durationMs);
    }

    // MARK: - Mobile features (Phase A)

    /**
     * Present the Android share chooser. json: {"text": "...", "url": "..."}.
     */
    public void share(final String json) {
        externalIntentHelper.share(json);
    }

    /**
     * Open a URL in the system browser.
     */
    public void openURL(final String url) {
        externalIntentHelper.openURL(url);
    }

    /**
     * Keep the screen on (1) or release the hold (0) via FLAG_KEEP_SCREEN_ON.
     */
    public void setKeepAwake(final int enabled) {
        displayHelper.setKeepAwake(enabled);
    }

    /**
     * Toggle the camera flash (torch). Emits "common:torch" with the resulting
     * state and availability.
     */
    public void setTorch(final int enabled) {
        hapticsHelper.setTorch(enabled);
    }

    // MARK: - Mobile features (Phase B)

    /**
     * System-bar insets as JSON {"top","bottom","left","right"} in px.
     */
    public String getSafeAreaJson() {
        return deviceInfoHelper.getSafeAreaJson();
    }

    /**
     * Set window brightness, 0-100. A negative value restores the system default.
     */
    public void setBrightness(final int pct) {
        displayHelper.setBrightness(pct);
    }

    /**
     * Current brightness as {"value": 0.0-1.0}. Falls back to the system
     * brightness setting when the window has not overridden it.
     */
    public String getBrightnessJson() {
        return displayHelper.getBrightnessJson();
    }

    /**
     * App info as JSON {"name","version","build","bundleId"}.
     */
    public String getAppInfoJson() {
        return deviceInfoHelper.getAppInfoJson();
    }

    /**
     * Lock orientation to "portrait", "landscape" or "auto".
     */
    public void setOrientation(final String mode) {
        displayHelper.setOrientation(mode);
    }

    /**
     * Current orientation as {"orientation":"portrait"|"landscape"}.
     */
    public String getOrientationJson() {
        return displayHelper.getOrientationJson();
    }

    /**
     * Set status-bar appearance. json: {"style":"light|dark|default","hidden":bool}.
     * "light" = light (white) icons; "dark" = dark icons.
     */
    public void setStatusBar(final String json) {
        displayHelper.setStatusBar(json);
    }

    // MARK: - Mobile features (Phase C)

    /**
     * Show the BiometricPrompt (biometric or device credential). The outcome is
     * emitted as "common:biometric" {ok, error}.
     */
    public void authenticate(final String reason) {
        biometricHelper.authenticate(reason);
    }

    /**
     * Post a local notification. json: {"title","body"}. Requests the
     * POST_NOTIFICATIONS runtime permission on Android 13+.
     */
    public void postNotification(final String json) {
        notificationHelper.postNotification(json);
    }

    /** Store a value in secure storage. json: {"key":"...","value":"..."}. Returns JSON envelope. */
    public String secureSet(final String json) {
        return secureStorageHelper.secureSet(json);
    }

    /** Read a value from secure storage. Returns JSON envelope with found/value. */
    public String secureGet(final String key) {
        return secureStorageHelper.secureGet(key);
    }

    /** Remove a value from secure storage. Returns JSON envelope. */
    public String secureDelete(final String key) {
        return secureStorageHelper.secureDelete(key);
    }

    // MARK: - Mobile features (Phase D: sensors & hardware)

    /**
     * Play a haptic pattern via the Vibrator. type: impact-light|impact-medium|
     * impact-heavy|success|warning|error|selection.
     */
    public void haptic(final String type) {
        hapticsHelper.haptic(type);
    }

    public void onRequestPermissionsResult(int requestCode, int[] grantResults) {
        locationHelper.onRequestPermissionsResult(requestCode, grantResults);
    }

    /**
     * Request a one-shot location fix. Emits "common:location"
     * {lat,lng,accuracy} or {error}. Requests ACCESS_FINE_LOCATION on first use.
     */
    public void getLocation() {
        locationHelper.getLocation();
    }

    /** Start (1) / stop (0) accelerometer updates, streamed as "common:motion". */
    public void setMotion(final int enabled) {
        sensorHelper.setMotion(enabled);
    }

    /** Enable (1) / disable (0) the proximity sensor, reported as "common:proximity". */
    public void setProximity(final int enabled) {
        sensorHelper.setProximity(enabled);
    }

    /**
     * Called when the activity leaves the foreground (onStop): stop the
     * accelerometer and proximity sensor and switch the torch off so none of
     * them drain the battery while the app isn't visible. The "wanted" flags are
     * kept so foregrounding can restore the sensors.
     */
    private void pauseFeaturesForBackground() {
        mainHandler.post(() -> {
            sensorHelper.pauseForBackground();
            hapticsHelper.pauseForBackground();
        });
    }

    /** Re-enable on foreground (onStart) any sensors the user had switched on. */
    private void resumeFeaturesForForeground() {
        sensorHelper.resumeForForeground();
    }

    /** Speak text via TextToSpeech (lazily initialised). */
    public void speak(final String text) {
        speechHelper.speak(text);
    }

    /** Stop any in-progress speech. */
    public void stopSpeak() {
        speechHelper.stopSpeak();
    }

    /** Disk space as {"free":bytes,"total":bytes}. */
    public String getStorageJson() {
        return deviceInfoHelper.getStorageJson();
    }

    /** Absolute path to the app's private internal files directory
     *  (getFilesDir()), suitable for databases and other persistent files. */
    public String getStoragePath() {
        return deviceInfoHelper.getStoragePath();
    }

    /** Battery/power state as {"level":0-1,"charging":bool,"lowPower":bool}. */
    public String getPowerJson() {
        return deviceInfoHelper.getPowerJson();
    }

    /** Network status as {"connected":bool,"type":"wifi|cellular|ethernet|none"}. */
    public String getNetworkJson() {
        return deviceInfoHelper.getNetworkJson();
    }

    /**
     * Watch (1) / unwatch (0) the soft keyboard, emitting "common:keyboard"
     * {visible,height} (height in px) via an inset listener on the content view.
     */
    public void setKeyboardWatch(final int enabled) {
        keyboardHelper.setKeyboardWatch(enabled);
    }

    /**
     * Toggle FLAG_SECURE (blocks screenshots & screen recording). Reports the new
     * state as "common:screenCapture" {protected}.
     */
    public void setScreenProtect(final int enabled) {
        displayHelper.setScreenProtect(enabled);
    }

    // MARK: - Mobile features (Phase E: camera & background)

    /** Capture a photo with the system camera. Result → "common:capture" event. */
    public void capturePhoto(final String json) {
        mainHandler.post(() -> {
            if (activity instanceof MainActivity) {
                ((MainActivity) activity).launchCameraCapture(false);
            } else {
                emitEvent("common:capture", "{\"error\":\"camera unavailable\"}");
            }
        });
    }

    /** Capture a video with the system camera. Result → "common:capture" event. */
    public void captureVideo(final String json) {
        mainHandler.post(() -> {
            if (activity instanceof MainActivity) {
                ((MainActivity) activity).launchCameraCapture(true);
            } else {
                emitEvent("common:capture", "{\"error\":\"camera unavailable\"}");
            }
        });
    }

    /**
     * Start a foreground service that keeps the process alive for long-running
     * background work (with an ongoing notification). json: {"title","text"}.
     */
    public void startForegroundService(final String json) {
        foregroundServiceHelper.startForegroundService(json);
    }

    /** Stop the foreground service. */
    public void stopForegroundService() {
        foregroundServiceHelper.stopForegroundService();
    }

    /**
     * Show a message dialog. optionsJson:
     * {"title": "...", "message": "...",
     *  "buttons": [{"label": "...", "isCancel": bool, "isDefault": bool}]}
     * Calls nativeDialogCallback with the index of the pressed button in the
     * original buttons array, or -1 when dismissed without a matching button.
     */
    public void showMessageDialog(final int callbackID, final String optionsJson) {
        dialogHelper.showMessageDialog(callbackID, optionsJson);
    }

    /**
     * Show the system document picker. optionsJson: {"multiple": bool}.
     * Results flow back through filePickerResult/filePickerDone.
     */
    public void showFilePicker(final int callbackID, final String optionsJson) {
        boolean multiple = false;
        try {
            multiple = new JSONObject(optionsJson).optBoolean("multiple", false);
        } catch (Exception ignored) {
        }
        final boolean allowMultiple = multiple;
        mainHandler.post(() -> {
            if (activity instanceof MainActivity) {
                ((MainActivity) activity).launchFilePicker(callbackID, allowMultiple);
            } else {
                Log.e(TAG, "showFilePicker: activity is not a MainActivity");
                nativeFilePickerDone(callbackID);
            }
        });
    }

    /** Forward a picked file path to Go (package-private, used by MainActivity). */
    void filePickerResult(int callbackID, String path) {
        // The picker completes on a background thread that may outlive shutdown()
        if (initialized) nativeFilePickerResult(callbackID, path);
    }

    /** Signal the end of a file picking session (package-private). */
    void filePickerDone(int callbackID) {
        if (initialized) nativeFilePickerDone(callbackID);
    }

    /** Dialog button callback that no-ops once the Go side is gone. */
    void dialogCallback(int callbackID, int buttonIndex) {
        if (initialized) nativeDialogCallback(callbackID, buttonIndex);
    }
}
