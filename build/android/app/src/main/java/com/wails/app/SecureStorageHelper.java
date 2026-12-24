package com.wails.app;

import android.app.Activity;
import android.content.SharedPreferences;
import android.os.Build;
import android.util.Log;

import androidx.security.crypto.EncryptedSharedPreferences;
import androidx.security.crypto.MasterKey;

import org.json.JSONObject;

/**
 * EncryptedSharedPreferences によるセキュアストレージ。
 * 初期化結果をキャッシュする状態はこのクラスが持つ。
 */
final class SecureStorageHelper {
    private static final String TAG = "WailsBridge";
    private final Activity activity;
    private SharedPreferences cachedSecurePrefs;
    private boolean securePrefsResolved = false;

    SecureStorageHelper(WailsBridge bridge) {
        this.activity = bridge.getActivity();
    }

    /**
     * Backing store for secure storage. Uses EncryptedSharedPreferences (AES via
     * the Android Keystore). Requires API 23+. Returns null if secure storage
     * cannot be initialized — callers MUST check for null and report the error.
     * The result is cached after the first call.
     */
    private SharedPreferences securePrefs() {
        if (securePrefsResolved) {
            return cachedSecurePrefs;
        }
        securePrefsResolved = true;
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.M) {
            return null;
        }
        try {
            MasterKey key = new MasterKey.Builder(activity)
                    .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
                    .build();
            cachedSecurePrefs = EncryptedSharedPreferences.create(activity, "wails_secure", key,
                    EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
                    EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM);
        } catch (Exception e) {
            Log.e(TAG, "securePrefs initialization failed", e);
        }
        return cachedSecurePrefs;
    }

    /** Build a JSON error envelope, safely handling null messages. */
    private String secureError(String msg) {
        try {
            JSONObject o = new JSONObject();
            o.put("ok", false);
            o.put("error", msg != null ? msg : "unknown error");
            return o.toString();
        } catch (Exception ignored) {
            return "{\"ok\":false,\"error\":\"unknown error\"}";
        }
    }

    /** Store a value in secure storage. json: {"key":"...","value":"..."}. Returns JSON envelope. */
    String secureSet(final String json) {
        try {
            SharedPreferences prefs = securePrefs();
            if (prefs == null) {
                return "{\"ok\":false,\"error\":\"secure storage unavailable\"}";
            }
            JSONObject o = new JSONObject(json);
            String k = o.optString("key", "");
            if (k.isEmpty()) {
                return "{\"ok\":false,\"error\":\"empty key\"}";
            }
            boolean ok = prefs.edit().putString(k, o.optString("value", "")).commit();
            if (!ok) {
                return "{\"ok\":false,\"error\":\"commit failed\"}";
            }
            return "{\"ok\":true}";
        } catch (Exception e) {
            return secureError(e.getMessage());
        }
    }

    /** Read a value from secure storage. Returns JSON envelope with found/value. */
    String secureGet(final String key) {
        try {
            SharedPreferences prefs = securePrefs();
            if (prefs == null) {
                return "{\"ok\":false,\"error\":\"secure storage unavailable\"}";
            }
            if (key == null || key.isEmpty()) {
                return "{\"ok\":false,\"error\":\"empty key\"}";
            }
            if (!prefs.contains(key)) {
                return "{\"ok\":true,\"found\":false}";
            }
            String value = prefs.getString(key, "");
            // JSON-encode value to prevent injection.
            JSONObject result = new JSONObject();
            result.put("ok", true);
            result.put("found", true);
            result.put("value", value);
            return result.toString();
        } catch (Exception e) {
            return secureError(e.getMessage());
        }
    }

    /** Remove a value from secure storage. Returns JSON envelope. */
    String secureDelete(final String key) {
        try {
            SharedPreferences prefs = securePrefs();
            if (prefs == null) {
                return "{\"ok\":false,\"error\":\"secure storage unavailable\"}";
            }
            if (key == null || key.isEmpty()) {
                return "{\"ok\":false,\"error\":\"empty key\"}";
            }
            boolean ok = prefs.edit().remove(key).commit();
            if (!ok) {
                return "{\"ok\":false,\"error\":\"commit failed\"}";
            }
            return "{\"ok\":true}";
        } catch (Exception e) {
            return secureError(e.getMessage());
        }
    }
}
