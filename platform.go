package main

import "runtime"

// プラットフォーム判定をここに集める。OS ごとの分岐は呼び出し側で
// このヘルパーを使い、runtime.GOOS を直接比べない。

func isAndroid() bool { return runtime.GOOS == "android" }

func isDarwin() bool { return runtime.GOOS == "darwin" }

func isIOS() bool { return runtime.GOOS == "ios" }

func isWindows() bool { return runtime.GOOS == "windows" }
