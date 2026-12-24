package com.wails.app;

import android.app.Activity;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.PackageInfo;
import android.content.res.Configuration;
import android.graphics.Rect;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.os.BatteryManager;
import android.os.Build;
import android.os.PowerManager;
import android.os.StatFs;
import android.util.DisplayMetrics;
import android.util.Log;
import android.view.WindowInsets;

import org.json.JSONObject;

/**
 * 端末情報・画面情報・電池・ネットワークの状態を JSON で返す。
 * WailsBridge の公開メソッドから委譲される。
 */
final class DeviceInfoHelper {
    private static final String TAG = "WailsBridge";
    private final Activity activity;

    DeviceInfoHelper(WailsBridge bridge) {
        this.activity = bridge.getActivity();
    }

    /**
     * Screen metrics as JSON: hardware pixels, density and system bar insets.
     */
    String getScreenInfoJson() {
        try {
            JSONObject result = new JSONObject();

            int insetTop = 0, insetBottom = 0, insetLeft = 0, insetRight = 0;
            int widthPx, heightPx;
            float density;

            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                android.view.WindowMetrics wm = activity.getWindowManager().getCurrentWindowMetrics();
                Rect bounds = wm.getBounds();
                widthPx = bounds.width();
                heightPx = bounds.height();
                density = activity.getResources().getDisplayMetrics().density;
                android.graphics.Insets insets = wm.getWindowInsets()
                        .getInsetsIgnoringVisibility(WindowInsets.Type.systemBars());
                insetTop = insets.top;
                insetBottom = insets.bottom;
                insetLeft = insets.left;
                insetRight = insets.right;
            } else {
                DisplayMetrics metrics = new DisplayMetrics();
                activity.getWindowManager().getDefaultDisplay().getRealMetrics(metrics);
                widthPx = metrics.widthPixels;
                heightPx = metrics.heightPixels;
                density = metrics.density;
            }

            result.put("widthPx", widthPx);
            result.put("heightPx", heightPx);
            result.put("density", density);
            result.put("insetTop", insetTop);
            result.put("insetBottom", insetBottom);
            result.put("insetLeft", insetLeft);
            result.put("insetRight", insetRight);
            return result.toString();
        } catch (Exception e) {
            Log.e(TAG, "getScreenInfoJson failed", e);
            return "";
        }
    }

    /**
     * Device information as JSON.
     */
    String getDeviceInfoJson() {
        try {
            JSONObject result = new JSONObject();
            result.put("manufacturer", Build.MANUFACTURER);
            result.put("brand", Build.BRAND);
            result.put("model", Build.MODEL);
            result.put("device", Build.DEVICE);
            result.put("version", Build.VERSION.RELEASE);
            result.put("sdkInt", Build.VERSION.SDK_INT);
            return result.toString();
        } catch (Exception e) {
            return "";
        }
    }

    boolean isDarkMode() {
        int mode = activity.getResources().getConfiguration().uiMode
                & Configuration.UI_MODE_NIGHT_MASK;
        return mode == Configuration.UI_MODE_NIGHT_YES;
    }

    /**
     * System-bar insets as JSON {"top","bottom","left","right"} in px.
     */
    String getSafeAreaJson() {
        try {
            int top = 0, bottom = 0, left = 0, right = 0;
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                android.graphics.Insets insets = activity.getWindowManager()
                        .getCurrentWindowMetrics().getWindowInsets()
                        .getInsetsIgnoringVisibility(WindowInsets.Type.systemBars());
                top = insets.top; bottom = insets.bottom; left = insets.left; right = insets.right;
            }
            return new JSONObject()
                    .put("top", top).put("bottom", bottom)
                    .put("left", left).put("right", right).toString();
        } catch (Exception e) {
            return "{\"top\":0,\"bottom\":0,\"left\":0,\"right\":0}";
        }
    }

    /**
     * App info as JSON {"name","version","build","bundleId"}.
     */
    String getAppInfoJson() {
        try {
            PackageInfo pi = activity.getPackageManager()
                    .getPackageInfo(activity.getPackageName(), 0);
            long code = Build.VERSION.SDK_INT >= Build.VERSION_CODES.P
                    ? pi.getLongVersionCode()
                    : pi.versionCode;
            CharSequence label = activity.getApplicationInfo()
                    .loadLabel(activity.getPackageManager());
            return new JSONObject()
                    .put("name", label != null ? label.toString() : "")
                    .put("version", pi.versionName != null ? pi.versionName : "")
                    .put("build", String.valueOf(code))
                    .put("bundleId", activity.getPackageName())
                    .toString();
        } catch (Exception e) {
            return "{}";
        }
    }

    /** Disk space as {"free":bytes,"total":bytes}. */
    String getStorageJson() {
        try {
            StatFs stat = new StatFs(activity.getFilesDir().getAbsolutePath());
            long free = stat.getAvailableBytes();
            long total = stat.getTotalBytes();
            return new JSONObject().put("free", free).put("total", total).toString();
        } catch (Exception e) {
            return "{\"free\":0,\"total\":0}";
        }
    }

    /** Absolute path to the app's private internal files directory
     *  (getFilesDir()), suitable for databases and other persistent files. */
    String getStoragePath() {
        java.io.File dir = activity.getFilesDir();
        return dir != null ? dir.getAbsolutePath() : "";
    }

    /** Battery/power state as {"level":0-1,"charging":bool,"lowPower":bool}. */
    String getPowerJson() {
        try {
            IntentFilter filter = new IntentFilter(Intent.ACTION_BATTERY_CHANGED);
            android.content.Intent batt = activity.registerReceiver(null, filter);
            float level = -1;
            boolean charging = false;
            if (batt != null) {
                int raw = batt.getIntExtra(BatteryManager.EXTRA_LEVEL, -1);
                int scale = batt.getIntExtra(BatteryManager.EXTRA_SCALE, -1);
                if (raw >= 0 && scale > 0) level = raw / (float) scale;
                int status = batt.getIntExtra(BatteryManager.EXTRA_STATUS, -1);
                charging = status == BatteryManager.BATTERY_STATUS_CHARGING
                        || status == BatteryManager.BATTERY_STATUS_FULL;
            }
            boolean lowPower = false;
            PowerManager pm = (PowerManager) activity.getSystemService(Context.POWER_SERVICE);
            if (pm != null && Build.VERSION.SDK_INT >= Build.VERSION_CODES.LOLLIPOP) {
                lowPower = pm.isPowerSaveMode();
            }
            return new JSONObject().put("level", level)
                    .put("charging", charging).put("lowPower", lowPower).toString();
        } catch (Exception e) {
            return "{\"level\":-1,\"charging\":false,\"lowPower\":false}";
        }
    }

    /** Network status as {"connected":bool,"type":"wifi|cellular|ethernet|none"}. */
    String getNetworkJson() {
        try {
            ConnectivityManager cm =
                    (ConnectivityManager) activity.getSystemService(Context.CONNECTIVITY_SERVICE);
            boolean connected = false;
            String type = "none";
            if (cm != null && Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                Network net = cm.getActiveNetwork();
                NetworkCapabilities caps = net != null ? cm.getNetworkCapabilities(net) : null;
                if (caps != null) {
                    connected = caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET);
                    if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) type = "wifi";
                    else if (caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) type = "cellular";
                    else if (caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) type = "ethernet";
                }
            }
            return new JSONObject().put("connected", connected).put("type", type).toString();
        } catch (Exception e) {
            return "{\"connected\":false,\"type\":\"none\"}";
        }
    }
}
