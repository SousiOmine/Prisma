package com.wails.app;

import android.net.Uri;
import android.util.Log;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;

import androidx.annotation.Nullable;
import androidx.webkit.WebViewAssetLoader;

/**
 * WebView からのリクエストのうち、wails.localhost（および開発サーバー）宛てを
 * 処理する。Go の /wails/ API 呼び出し、キャッシュ内の撮影ファイル配信、
 * WebViewAssetLoader によるアセット配信を担当する。
 * 対象外のリクエストは null を返し、呼び出し側の WebViewClient に任せる。
 */
final class AssetRequestRouter {
    private static final String TAG = "WailsActivity";
    private static final boolean DEBUG = BuildConfig.DEBUG;
    private static final String WAILS_HOST = "wails.localhost";

    private final WailsBridge bridge;
    private final Uri devServer;
    private final CaptureController captureController;
    private final WebViewAssetLoader assetLoader;

    AssetRequestRouter(WailsBridge bridge, @Nullable Uri devServer, CaptureController captureController) {
        this.bridge = bridge;
        this.devServer = devServer;
        this.captureController = captureController;
        // Set up asset loader for serving local assets
        this.assetLoader = new WebViewAssetLoader.Builder()
                .setDomain(WAILS_HOST)
                .addPathHandler("/", new WailsPathHandler(bridge))
                .build();
    }

    @Nullable
    WebResourceResponse intercept(WebResourceRequest request) {
        Uri url = request.getUrl();
        // Handle wails.localhost requests
        if (url.getHost() != null &&
                (url.getHost().equals(WAILS_HOST) ||
                 (devServer != null && url.getScheme().equals(devServer.getScheme()) &&
                  url.getAuthority().equals(devServer.getAuthority())))) {

            // For wails API calls (runtime, capabilities, etc.) pass the
            // full URL including the query string, because
            // WebViewAssetLoader.PathHandler strips query params
            String path = url.getPath();
            if (path != null && path.startsWith("/wails/")) {
                String fullPath = path;
                String query = url.getQuery();
                if (query != null && !query.isEmpty()) {
                    fullPath = path + "?" + query;
                }
                if (DEBUG) Log.d(TAG, "Wails API call: " + fullPath);

                byte[] data = bridge.serveAsset(fullPath, request.getMethod(), "{}");
                if (data != null && data.length > 0) {
                    java.io.InputStream inputStream = new java.io.ByteArrayInputStream(data);
                    java.util.Map<String, String> headers = new java.util.HashMap<>();
                    headers.put("Access-Control-Allow-Origin", "*");
                    headers.put("Cache-Control", "no-cache");
                    headers.put("Content-Type", "application/json");

                    // Detect error envelopes: if the body starts with
                    // {"ok":false, return HTTP 500 so the fallback
                    // transport's fetch() rejects the promise.
                    int status = 200;
                    String reason = "OK";
                    if (data.length > 12) {
                        String prefix = new String(data, 0, Math.min(data.length, 20),
                                java.nio.charset.StandardCharsets.UTF_8);
                        if (prefix.contains("\"ok\":false")) {
                            status = 500;
                            reason = "Internal Error";
                        }
                    }

                    return new WebResourceResponse(
                        "application/json",
                        "UTF-8",
                        status,
                        reason,
                        headers,
                        inputStream
                    );
                }
                // Return error response if data is null
                return new WebResourceResponse(
                    "application/json",
                    "UTF-8",
                    500,
                    "Internal Error",
                    new java.util.HashMap<>(),
                    new java.io.ByteArrayInputStream("{}".getBytes())
                );
            }

            // Stream captured photos/videos from the cache with HTTP Range
            // support so <video> can seek/stream a clip of any length.
            if (path != null && path.startsWith("/__capture__/")) {
                return captureController.serveCaptureFile(path.substring("/__capture__/".length()), request);
            }

            // Vite serves its own HTTP headers and WebSocket endpoint.
            if (devServer != null && !url.getHost().equals(WAILS_HOST)) {
                return null;
            }

            // For regular assets, use the asset loader
            return assetLoader.shouldInterceptRequest(url);
        }

        return null;
    }
}
