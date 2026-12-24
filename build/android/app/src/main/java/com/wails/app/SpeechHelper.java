package com.wails.app;

import android.app.Activity;
import android.os.Handler;
import android.speech.tts.TextToSpeech;

import java.util.Locale;

/**
 * TextToSpeech による読み上げ。エンジンのインスタンスはこのクラスが持つ。
 */
final class SpeechHelper {
    private final Activity activity;
    private final Handler mainHandler;
    private TextToSpeech tts;

    SpeechHelper(WailsBridge bridge) {
        this.activity = bridge.getActivity();
        this.mainHandler = bridge.getMainHandler();
    }

    /** Speak text via TextToSpeech (lazily initialised). */
    void speak(final String text) {
        mainHandler.post(() -> {
            if (text == null || text.isEmpty()) return;
            if (tts == null) {
                tts = new TextToSpeech(activity, status -> {
                    if (status == TextToSpeech.SUCCESS && tts != null) {
                        tts.setLanguage(Locale.US);
                        tts.speak(text, TextToSpeech.QUEUE_FLUSH, null, "wails");
                    }
                });
            } else {
                tts.speak(text, TextToSpeech.QUEUE_FLUSH, null, "wails");
            }
        });
    }

    /** Stop any in-progress speech. */
    void stopSpeak() {
        mainHandler.post(() -> {
            if (tts != null) tts.stop();
        });
    }
}
