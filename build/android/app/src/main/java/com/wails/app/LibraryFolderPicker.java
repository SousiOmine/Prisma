package com.wails.app;

import android.app.Activity;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.os.Build;
import android.os.Environment;
import android.os.storage.StorageManager;
import android.os.storage.StorageVolume;
import android.provider.DocumentsContract;
import android.provider.Settings;
import android.util.Log;

import androidx.annotation.Nullable;

import org.json.JSONObject;

import java.io.File;

/**
 * 既存ライブラリのフォルダ選択（Storage Access Framework）。
 * ツリー URI をファイルシステムのパスに変換して "prisma:library-folder"
 * イベントで JS へ返す。フォルダ選択の進行状態はこのクラスが持つ。
 */
final class LibraryFolderPicker {
    private static final String TAG = "WailsActivity";
    static final int LIBRARY_FOLDER_REQUEST = 7005;
    static final int ALL_FILES_ACCESS_REQUEST = 7006;
    static final int STORAGE_PERMISSION_REQUEST = 7007;

    private final Activity activity;
    private final WailsBridge bridge;
    // True while the folder picker for an existing library (or the permission
    // screen that precedes it) is open.
    private boolean libraryFolderPickInFlight = false;

    LibraryFolderPicker(Activity activity, WailsBridge bridge) {
        this.activity = activity;
        this.bridge = bridge;
    }

    // ---- Existing library folder picker ---------------------------------
    // The Wails dialog API cannot pick a directory on Android: the Storage
    // Access Framework returns document-tree URIs, not filesystem paths.
    // Prisma keeps a library as a plain folder, so the user picks the folder
    // in the system picker, the tree URI is converted back to its filesystem
    // path, and Go opens that path. Reading and writing the picked path needs
    // all-files access on Android 11+ (storage permission on older versions).

    /**
     * Starts the picker flow for an existing library folder. Called from JS
     * through WailsJSBridge on a background thread, so the work is posted to
     * the UI thread. The result goes to JS as the "prisma:library-folder"
     * event: {"path": "..."}, {"cancelled": true} or {"error": "..."}.
     */
    void pickLibraryFolder() {
        activity.runOnUiThread(() -> {
            if (libraryFolderPickInFlight) {
                return;
            }
            libraryFolderPickInFlight = true;
            if (hasLibraryFolderAccess()) {
                launchLibraryFolderPicker();
            } else {
                requestLibraryFolderAccess();
            }
        });
    }

    private boolean hasLibraryFolderAccess() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            return Environment.isExternalStorageManager();
        }
        return activity.checkSelfPermission(android.Manifest.permission.WRITE_EXTERNAL_STORAGE)
                == PackageManager.PERMISSION_GRANTED;
    }

    private void requestLibraryFolderAccess() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            try {
                activity.startActivityForResult(
                        new Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION,
                                Uri.parse("package:" + activity.getPackageName())),
                        ALL_FILES_ACCESS_REQUEST);
            } catch (Exception e) {
                try {
                    activity.startActivityForResult(
                            new Intent(Settings.ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION),
                            ALL_FILES_ACCESS_REQUEST);
                } catch (Exception e2) {
                    Log.e(TAG, "Cannot open the all-files access screen", e2);
                    libraryFolderPickInFlight = false;
                    emitLibraryFolderError("「すべてのファイルへのアクセス」の設定画面を開けませんでした");
                }
            }
            return;
        }
        activity.requestPermissions(new String[]{
                android.Manifest.permission.READ_EXTERNAL_STORAGE,
                android.Manifest.permission.WRITE_EXTERNAL_STORAGE
        }, STORAGE_PERMISSION_REQUEST);
    }

    /** STORAGE_PERMISSION_REQUEST の結果を受け、続きを進める。 */
    void onStoragePermissionResult() {
        if (libraryFolderPickInFlight) {
            if (hasLibraryFolderAccess()) {
                launchLibraryFolderPicker();
            } else {
                libraryFolderPickInFlight = false;
                emitLibraryFolderError("フォルダを開くにはストレージへのアクセスを許可してください");
            }
        }
    }

    void handleAllFilesAccessResult() {
        if (!libraryFolderPickInFlight) {
            return;
        }
        if (hasLibraryFolderAccess()) {
            launchLibraryFolderPicker();
        } else {
            libraryFolderPickInFlight = false;
            emitLibraryFolderError("フォルダを開くには「すべてのファイルへのアクセス」を許可してください");
        }
    }

    private void launchLibraryFolderPicker() {
        Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE);
        try {
            activity.startActivityForResult(intent, LIBRARY_FOLDER_REQUEST);
        } catch (Exception e) {
            Log.e(TAG, "Cannot open the folder picker", e);
            libraryFolderPickInFlight = false;
            emitLibraryFolderError("フォルダ選択画面を開けませんでした");
        }
    }

    void handleLibraryFolderResult(int resultCode, @Nullable Intent data) {
        if (!libraryFolderPickInFlight) {
            return;
        }
        libraryFolderPickInFlight = false;
        if (resultCode != Activity.RESULT_OK || data == null || data.getData() == null) {
            emitLibraryFolderEvent("{\"cancelled\":true}");
            return;
        }
        String path = libraryFolderPath(data.getData());
        if (path == null) {
            emitLibraryFolderError("このフォルダの場所を特定できませんでした。端末のストレージ内のフォルダを選んでください");
            return;
        }
        try {
            JSONObject o = new JSONObject();
            o.put("path", path);
            emitLibraryFolderEvent(o.toString());
        } catch (Exception e) {
            Log.e(TAG, "library folder event", e);
        }
    }

    private void emitLibraryFolderEvent(String json) {
        if (bridge != null) bridge.emitEvent("prisma:library-folder", json);
    }

    private void emitLibraryFolderError(String message) {
        try {
            JSONObject o = new JSONObject();
            o.put("error", message);
            emitLibraryFolderEvent(o.toString());
        } catch (Exception e) {
            Log.e(TAG, "emitLibraryFolderError", e);
        }
    }

    /**
     * Maps a folder picked in the system picker to its filesystem path. Only
     * the external-storage provider has one; cloud, Downloads and other
     * document providers return null.
     */
    @Nullable
    private String libraryFolderPath(Uri tree) {
        if (!"com.android.externalstorage.documents".equals(tree.getAuthority())) {
            return null;
        }
        final String docId;
        try {
            docId = DocumentsContract.getTreeDocumentId(tree);
        } catch (Exception e) {
            return null;
        }
        if (docId == null || docId.isEmpty()) {
            return null;
        }
        if (docId.startsWith("raw:")) {
            File raw = new File(docId.substring(4));
            return raw.isDirectory() ? raw.getAbsolutePath() : null;
        }
        int colon = docId.indexOf(':');
        if (colon <= 0 || colon == docId.length() - 1) {
            // The root of a storage volume is not a library folder.
            return null;
        }
        String volume = docId.substring(0, colon);
        String rel = docId.substring(colon + 1);
        File base = null;
        if ("primary".equalsIgnoreCase(volume)) {
            base = Environment.getExternalStorageDirectory();
        } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            try {
                StorageManager sm = (StorageManager) activity.getSystemService(Context.STORAGE_SERVICE);
                if (sm != null) {
                    for (StorageVolume v : sm.getStorageVolumes()) {
                        if (volume.equalsIgnoreCase(v.getUuid()) && v.getDirectory() != null) {
                            base = v.getDirectory();
                            break;
                        }
                    }
                }
            } catch (Exception ignored) {
            }
        }
        if (base == null) {
            File candidate = new File("/storage", volume);
            if (candidate.isDirectory()) {
                base = candidate;
            }
        }
        if (base == null) {
            return null;
        }
        File folder = new File(base, rel);
        return folder.isDirectory() ? folder.getAbsolutePath() : null;
    }
}
