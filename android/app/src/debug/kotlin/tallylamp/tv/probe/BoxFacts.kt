package tallylamp.tv.probe

import android.app.Activity
import android.app.ActivityManager
import android.media.AudioDeviceInfo
import android.media.AudioManager
import android.os.Build
import android.view.Display
import android.webkit.WebView
import org.json.JSONObject
import tallylamp.player.Abilities
import tallylamp.player.Decoder

/** What the box, the screen and the receiver say about themselves. */
@Suppress("DEPRECATION")
fun boxFacts(activity: Activity, able: Abilities): JSONObject {
    val o = JSONObject()
    o.put("model", "${Build.MANUFACTURER} ${Build.MODEL} (${Build.DEVICE})").put("system", "Android ${Build.VERSION.RELEASE}, API ${Build.VERSION.SDK_INT}")
        .put("build", Build.DISPLAY).put("abis", Build.SUPPORTED_ABIS.toList().json()).put("patch", Build.VERSION.SECURITY_PATCH)

    val screen = activity.windowManager.defaultDisplay
    o.put(
        "screen",
        JSONObject().put("now", screen.mode.modeId)
            .put("modes", screen.supportedModes.map { JSONObject().put("id", it.modeId).put("width", it.physicalWidth).put("height", it.physicalHeight).put("hz", it.refreshRate.toDouble()) }.json())
            .put("window", "${activity.resources.displayMetrics.widthPixels}x${activity.resources.displayMetrics.heightPixels} at ${activity.resources.displayMetrics.densityDpi} dpi")
            .put("hdr", screen.hdrCapabilities?.supportedHdrTypes.orEmpty().map(::hdrName).json())
            .put("nits", screen.hdrCapabilities?.desiredMaxLuminance?.toDouble()?.takeIf { it.isFinite() })
            .put("wideColor", screen.isWideColorGamut),
    )

    val audio = activity.getSystemService(AudioManager::class.java)
    o.put(
        "sound",
        JSONObject().put("passes", able.passes.toList().json()).put("unpacks", able.unpacks.toList().json()).put("channels", able.channels)
            .put(
                "outputs",
                audio.getDevices(AudioManager.GET_DEVICES_OUTPUTS).map {
                    JSONObject().put("kind", outputName(it.type)).put("name", it.productName.toString())
                        .put("encodings", it.encodings.toList().json()).put("channels", it.channelCounts.toList().json()).put("rates", it.sampleRates.toList().json())
                }.json(),
            )
            .put("layer2", if ("mp2" in able.unpacks) "decoded here" else "not decoded here: the server must convert it"),
    )

    o.put(
        "decoders",
        Decoder.all().map {
            JSONObject().put("name", it.name).put("mime", it.mime).put("hardware", it.hardware).put("most", it.most)
                .put("size", it.width?.let { w -> "${w}x${it.height}" }).put("fps1080", it.fpsAt1080).put("fps2160", it.fpsAt2160)
                .put("tenBit", it.tenBit).put("tunneled", it.tunneled).put("channels", it.channels)
        }.json(),
    )

    val manager = activity.getSystemService(ActivityManager::class.java)
    val memory = ActivityManager.MemoryInfo().also(manager::getMemoryInfo)
    o.put(
        "memory",
        JSONObject().put("totalMb", memory.totalMem shr 20).put("freeMb", memory.availMem shr 20).put("lowAtMb", memory.threshold shr 20)
            .put("heapMb", manager.memoryClass).put("largeHeapMb", manager.largeMemoryClass).put("lowRam", manager.isLowRamDevice),
    )
    o.put("corner", able.corner)
    o.put("webview", WebView.getCurrentWebViewPackage()?.let { "${it.packageName} ${it.versionName}" } ?: "none")
    return o
}

private fun IntArray?.orEmpty(): List<Int> = this?.toList() ?: emptyList()

private fun hdrName(type: Int) = when (type) {
    Display.HdrCapabilities.HDR_TYPE_DOLBY_VISION -> "Dolby Vision"
    Display.HdrCapabilities.HDR_TYPE_HDR10 -> "HDR10"
    Display.HdrCapabilities.HDR_TYPE_HLG -> "HLG"
    Display.HdrCapabilities.HDR_TYPE_HDR10_PLUS -> "HDR10+"
    else -> "$type"
}

private fun outputName(type: Int) = when (type) {
    AudioDeviceInfo.TYPE_HDMI -> "HDMI"
    AudioDeviceInfo.TYPE_HDMI_ARC -> "HDMI ARC"
    AudioDeviceInfo.TYPE_BUILTIN_SPEAKER -> "speaker"
    AudioDeviceInfo.TYPE_BLUETOOTH_A2DP -> "Bluetooth"
    AudioDeviceInfo.TYPE_LINE_DIGITAL -> "digital line"
    else -> "type $type"
}
