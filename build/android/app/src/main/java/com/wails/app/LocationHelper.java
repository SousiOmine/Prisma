package com.wails.app;

import android.app.Activity;
import android.content.Context;
import android.content.pm.PackageManager;
import android.location.Location;
import android.location.LocationListener;
import android.location.LocationManager;
import android.os.Handler;
import android.os.Looper;
import android.util.Log;

import org.json.JSONObject;

/**
 * 一度だけの位置情報取得と権限リクエスト。
 * 権限リクエストの結果を待つ状態（pendingLocationRequest）はこのクラスが持つ。
 */
final class LocationHelper {
    private static final String TAG = "WailsBridge";
    static final int LOCATION_PERMISSION_REQUEST = 1002;
    private final WailsBridge bridge;
    private final Activity activity;
    private final Handler mainHandler;
    private boolean pendingLocationRequest = false;

    LocationHelper(WailsBridge bridge) {
        this.bridge = bridge;
        this.activity = bridge.getActivity();
        this.mainHandler = bridge.getMainHandler();
    }

    private void emitLocationError(String msg) {
        try {
            bridge.emitEvent("common:location", new JSONObject().put("error", msg).toString());
        } catch (Exception ignored) {
        }
    }

    private boolean hasLocationPermission() {
        return hasFineLocationPermission()
                || activity.checkSelfPermission("android.permission.ACCESS_COARSE_LOCATION")
                == PackageManager.PERMISSION_GRANTED;
    }

    private boolean hasFineLocationPermission() {
        return activity.checkSelfPermission("android.permission.ACCESS_FINE_LOCATION")
                == PackageManager.PERMISSION_GRANTED;
    }

    void onRequestPermissionsResult(int requestCode, int[] grantResults) {
        if (requestCode == LOCATION_PERMISSION_REQUEST) {
            boolean shouldResume = pendingLocationRequest;
            pendingLocationRequest = false;
            if (!shouldResume) {
                return;
            }
            if (hasLocationPermission()) {
                getLocation();
            } else {
                emitLocationError("location permission denied");
            }
        }
    }

    /**
     * Request a one-shot location fix. Emits "common:location"
     * {lat,lng,accuracy} or {error}. Requests ACCESS_FINE_LOCATION on first use.
     */
    void getLocation() {
        mainHandler.post(() -> {
            try {
                if (!hasLocationPermission()) {
                    pendingLocationRequest = true;
                    activity.requestPermissions(new String[]{
                            "android.permission.ACCESS_FINE_LOCATION",
                            "android.permission.ACCESS_COARSE_LOCATION"}, LOCATION_PERMISSION_REQUEST);
                    return;
                }
                LocationManager lm = (LocationManager) activity.getSystemService(Context.LOCATION_SERVICE);
                if (lm == null) { emitLocationError("location unavailable"); return; }
                Location best = null;
                boolean fineLocation = hasFineLocationPermission();
                String[] providers = fineLocation
                        ? new String[]{LocationManager.GPS_PROVIDER, LocationManager.NETWORK_PROVIDER,
                        LocationManager.PASSIVE_PROVIDER}
                        : new String[]{LocationManager.NETWORK_PROVIDER, LocationManager.PASSIVE_PROVIDER};
                for (String provider : providers) {
                    try {
                        Location l = lm.getLastKnownLocation(provider);
                        if (l != null && (best == null || l.getTime() > best.getTime())) best = l;
                    } catch (SecurityException | IllegalArgumentException ignored) {
                    }
                }
                if (best != null) {
                    emitLocation(best);
                    return;
                }
                // No cached fix: request a single update from whichever provider is enabled.
                String provider = fineLocation && lm.isProviderEnabled(LocationManager.GPS_PROVIDER)
                        ? LocationManager.GPS_PROVIDER
                        : lm.isProviderEnabled(LocationManager.NETWORK_PROVIDER)
                        ? LocationManager.NETWORK_PROVIDER : null;
                if (provider == null) { emitLocationError("no location provider enabled"); return; }
                lm.requestSingleUpdate(provider, new LocationListener() {
                    @Override public void onLocationChanged(Location location) { emitLocation(location); }
                    @Override public void onProviderEnabled(String p) {}
                    @Override public void onProviderDisabled(String p) {}
                    @Override public void onStatusChanged(String p, int s, android.os.Bundle e) {}
                }, Looper.getMainLooper());
            } catch (Exception e) {
                Log.e(TAG, "getLocation failed", e);
                emitLocationError("exception");
            }
        });
    }

    private void emitLocation(Location l) {
        try {
            bridge.emitEvent("common:location", new JSONObject()
                    .put("lat", l.getLatitude())
                    .put("lng", l.getLongitude())
                    .put("accuracy", l.getAccuracy()).toString());
        } catch (Exception ignored) {
        }
    }
}
