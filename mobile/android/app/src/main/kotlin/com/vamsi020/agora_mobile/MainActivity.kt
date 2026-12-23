package com.vamsi020.agora_mobile

import android.view.WindowManager
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

class MainActivity : FlutterActivity() {
    private lateinit var location: AgoraLocation

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        val messenger = flutterEngine.dartExecutor.binaryMessenger
        val storage = AgoraSecureStorage(applicationContext)
        location = AgoraLocation(this)

        MethodChannel(messenger, SECURE_STORAGE_CHANNEL).setMethodCallHandler { call, result ->
            try {
                val key = call.argument<String>("key")
                    ?: return@setMethodCallHandler result.error("invalid_request", "Missing key.", null)
                when (call.method) {
                    "read" -> result.success(storage.read(key))
                    "write" -> {
                        val value = call.argument<String>("value")
                            ?: return@setMethodCallHandler result.error("invalid_request", "Missing value.", null)
                        storage.write(key, value)
                        result.success(null)
                    }
                    "delete" -> {
                        storage.delete(key)
                        result.success(null)
                    }
                    else -> result.notImplemented()
                }
            } catch (_: IllegalArgumentException) {
                result.error("secure_storage_invalid", "Secure storage request was rejected.", null)
            } catch (_: Exception) {
                result.error("secure_storage_failed", "Secure storage operation failed.", null)
            }
        }

        MethodChannel(messenger, LOCATION_CHANNEL).setMethodCallHandler { call, result ->
            if (call.method == "requestSingleCoarseFix") location.request(result)
            else result.notImplemented()
        }

        MethodChannel(messenger, SCREEN_PROTECTION_CHANNEL).setMethodCallHandler { call, result ->
            when (call.method) {
                "protect" -> {
                    window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
                    result.success(null)
                }
                "clear" -> {
                    window.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
                    result.success(null)
                }
                else -> result.notImplemented()
            }
        }
    }

    override fun onRequestPermissionsResult(
        requestCode: Int,
        permissions: Array<out String>,
        grantResults: IntArray,
    ) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (::location.isInitialized) {
            location.onRequestPermissionsResult(requestCode, permissions, grantResults)
        }
    }

    override fun onDestroy() {
        if (::location.isInitialized) {
            location.onActivityDestroyed()
        }
        super.onDestroy()
    }

    companion object {
        private const val SECURE_STORAGE_CHANNEL = "com.vamsi020.agora/secure_storage"
        private const val LOCATION_CHANNEL = "com.vamsi020.agora/location"
        private const val SCREEN_PROTECTION_CHANNEL = "com.vamsi020.agora/screen_protection"
    }
}
