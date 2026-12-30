# Keep WebView @JavascriptInterface bridge methods and runtime annotations
-keepattributes *Annotation*,JavascriptInterface,RuntimeVisibleAnnotations,Signature,InnerClasses,EnclosingMethod
-keep class android.webkit.JavascriptInterface { *; }
-keepclassmembers class * {
    @android.webkit.JavascriptInterface <methods>;
}
-keep class dev.glash.android.AndroidJsBridge {
    @android.webkit.JavascriptInterface <methods>;
}
-keep interface dev.glash.android.AndroidJsBridge$Host { *; }

# Keep Android manifest components
-keep public class dev.glash.android.GlashApp
-keep public class dev.glash.android.MainActivity
-keep public class dev.glash.android.GlashVpnService
-keep public class dev.glash.android.GlashTileService

# Keep Parcelables
-keepclassmembers class * implements android.os.Parcelable {
    public static final android.os.Parcelable$Creator CREATOR;
}

# Keep Kotlin coroutines internal reflective access (defensive alongside bundled consumer rules)
-keepnames class kotlinx.coroutines.internal.MainDispatcherFactory {}
-keepnames class kotlinx.coroutines.CoroutineExceptionHandler {}
-keepclassmembers class kotlinx.coroutines.** {
    volatile <fields>;
}
