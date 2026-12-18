# gomobile: the Go side calls these classes through JNI by name.
-keep class go.** { *; }
-keep class app.syncpods.core.** { *; }
-keep class * implements app.syncpods.core.mobile.Host { *; }
-keep class * implements app.syncpods.core.mobile.Socket { *; }

# WebView bridge.
-keepclassmembers class app.syncpods.MainActivity$Bridge {
    @android.webkit.JavascriptInterface <methods>;
}

-keep class org.lsposed.hiddenapibypass.** { *; }
