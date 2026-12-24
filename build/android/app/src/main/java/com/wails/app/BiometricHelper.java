package com.wails.app;

import android.app.Activity;
import android.os.Handler;
import android.util.Log;

import androidx.biometric.BiometricManager;
import androidx.biometric.BiometricPrompt;
import androidx.core.content.ContextCompat;
import androidx.fragment.app.FragmentActivity;

import org.json.JSONObject;

import java.util.concurrent.Executor;

/**
 * 生体認証・端末の認証情報による認証プロンプトを表示する。
 * WailsBridge の authenticate から委譲される。
 */
final class BiometricHelper {
    private static final String TAG = "WailsBridge";
    private final WailsBridge bridge;
    private final Activity activity;
    private final Handler mainHandler;

    BiometricHelper(WailsBridge bridge) {
        this.bridge = bridge;
        this.activity = bridge.getActivity();
        this.mainHandler = bridge.getMainHandler();
    }

    private void emitBiometric(boolean ok, String error) {
        try {
            JSONObject o = new JSONObject().put("ok", ok);
            if (error != null) o.put("error", error);
            bridge.emitEvent("common:biometric", o.toString());
        } catch (Exception ignored) {
        }
    }

    /**
     * Show the BiometricPrompt (biometric or device credential). The outcome is
     * emitted as "common:biometric" {ok, error}.
     */
    void authenticate(final String reason) {
        mainHandler.post(() -> {
            try {
                int allowed = BiometricManager.Authenticators.BIOMETRIC_WEAK
                        | BiometricManager.Authenticators.DEVICE_CREDENTIAL;
                BiometricManager bm = BiometricManager.from(activity);
                if (bm.canAuthenticate(allowed) != BiometricManager.BIOMETRIC_SUCCESS) {
                    emitBiometric(false, "no biometrics or device credential enrolled");
                    return;
                }
                Executor exec = ContextCompat.getMainExecutor(activity);
                BiometricPrompt prompt = new BiometricPrompt((FragmentActivity) activity, exec,
                        new BiometricPrompt.AuthenticationCallback() {
                            @Override
                            public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult result) {
                                emitBiometric(true, null);
                            }
                            @Override
                            public void onAuthenticationError(int code, CharSequence err) {
                                emitBiometric(false, err != null ? err.toString() : "error " + code);
                            }
                            // onAuthenticationFailed = a single non-match; prompt stays up, no terminal event.
                        });
                BiometricPrompt.PromptInfo info = new BiometricPrompt.PromptInfo.Builder()
                        .setTitle("Authenticate")
                        .setSubtitle(reason != null && !reason.isEmpty() ? reason : "Confirm it's you")
                        .setAllowedAuthenticators(allowed)
                        .build();
                prompt.authenticate(info);
            } catch (Exception e) {
                Log.e(TAG, "authenticate failed", e);
                emitBiometric(false, "exception");
            }
        });
    }
}
