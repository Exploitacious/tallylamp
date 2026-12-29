# The probe's device test looks into these from outside, where R8 cannot see it.
-keep class tallylamp.** { *; }
-keep class kotlin.** { *; }
-keep class kotlinx.coroutines.** { *; }
-keep class okhttp3.** { *; }
-keep class androidx.compose.runtime.** { *; }
-keep class androidx.tracing.** { *; }
-keep class androidx.activity.** { *; }
-keep class androidx.lifecycle.** { *; }
-dontwarn com.google.errorprone.annotations.**
