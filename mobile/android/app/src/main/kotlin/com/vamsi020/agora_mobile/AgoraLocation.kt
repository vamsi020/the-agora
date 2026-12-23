package com.vamsi020.agora_mobile

import android.Manifest
import android.annotation.SuppressLint
import android.app.Activity
import android.content.Context
import android.content.pm.PackageManager
import android.location.Criteria
import android.location.Location
import android.location.LocationListener
import android.location.LocationManager
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import io.flutter.plugin.common.MethodChannel

/**
 * Requests one foreground coarse fix following an explicit Dart-side rationale.
 * Permission UI and location resolution share one 10-second deadline, and every
 * path is completed at most once while releasing all native references.
 */
internal class AgoraLocation(private val activity: Activity) {
    private val handler = Handler(Looper.getMainLooper())
    private val manager: LocationManager by lazy {
        activity.getSystemService(Context.LOCATION_SERVICE) as LocationManager
    }

    private var pendingResult: MethodChannel.Result? = null
    private var pendingListener: LocationListener? = null
    private var timeoutPosted = false
    private var deadlineElapsedRealtime = 0L

    private val timeout = Runnable {
        completeOnce { result ->
            result.error("location_timeout", "Approximate location timed out.", null)
        }
    }

    fun request(result: MethodChannel.Result) {
        if (pendingResult != null) {
            result.error("location_busy", "A coarse location request is already active.", null)
            return
        }

        pendingResult = result
        deadlineElapsedRealtime = SystemClock.elapsedRealtime() + TIMEOUT_MS
        timeoutPosted = true
        handler.postDelayed(timeout, TIMEOUT_MS)

        if (isCoarsePermissionGranted()) {
            beginLocationRequest()
        } else {
            try {
                activity.requestPermissions(
                    arrayOf(Manifest.permission.ACCESS_COARSE_LOCATION),
                    LOCATION_PERMISSION_REQUEST,
                )
            } catch (_: Exception) {
                completeOnce { result ->
                    result.error(
                        "location_permission_failed",
                        "Approximate location permission could not be requested.",
                        null,
                    )
                }
            }
        }
    }

    fun onRequestPermissionsResult(
        requestCode: Int,
        permissions: Array<out String>,
        grantResults: IntArray,
    ) {
        if (requestCode != LOCATION_PERMISSION_REQUEST || pendingResult == null) return
        val coarseIndex = permissions.indexOf(Manifest.permission.ACCESS_COARSE_LOCATION)
        if (coarseIndex >= 0 &&
            coarseIndex < grantResults.size &&
            grantResults[coarseIndex] == PackageManager.PERMISSION_GRANTED
        ) {
            beginLocationRequest()
        } else {
            completeOnce { result ->
                result.error(
                    "location_permission_denied",
                    "Approximate location permission is not granted.",
                    null,
                )
            }
        }
    }

    fun onActivityDestroyed() {
        if (pendingResult == null) return
        completeOnce { result ->
            result.error("location_cancelled", "Approximate location was interrupted.", null)
        }
    }

    private fun beginLocationRequest() {
        if (pendingResult == null || pendingListener != null) return
        if (SystemClock.elapsedRealtime() >= deadlineElapsedRealtime) {
            completeOnce { result ->
                result.error("location_timeout", "Approximate location timed out.", null)
            }
            return
        }

        @Suppress("DEPRECATION")
        val provider = manager.getBestProvider(
            Criteria().apply {
                accuracy = Criteria.ACCURACY_COARSE
                isAltitudeRequired = false
                isBearingRequired = false
                isCostAllowed = false
                isSpeedRequired = false
                powerRequirement = Criteria.POWER_MEDIUM
            },
            true,
        )
        if (provider == null) {
            completeOnce { result ->
                result.error("location_unavailable", "No coarse location provider is available.", null)
            }
            return
        }

        val listener = object : LocationListener {
            override fun onLocationChanged(location: Location) {
                completeOnce { result ->
                    result.success(
                        mapOf("latitude" to location.latitude, "longitude" to location.longitude),
                    )
                }
            }

            override fun onStatusChanged(provider: String?, status: Int, extras: Bundle?) = Unit
            override fun onProviderEnabled(provider: String) = Unit
            override fun onProviderDisabled(provider: String) = Unit
        }
        pendingListener = listener

        @SuppressLint("MissingPermission")
        try {
            manager.requestLocationUpdates(
                provider,
                MIN_TIME_MS,
                MIN_DISTANCE_METERS,
                listener,
                Looper.getMainLooper(),
            )
        } catch (_: Exception) {
            completeOnce { result ->
                result.error("location_failed", "Approximate location could not be started.", null)
            }
        }
    }

    private fun isCoarsePermissionGranted(): Boolean =
        activity.checkSelfPermission(Manifest.permission.ACCESS_COARSE_LOCATION) ==
            PackageManager.PERMISSION_GRANTED

    private inline fun completeOnce(deliver: (MethodChannel.Result) -> Unit) {
        val result = pendingResult ?: return
        pendingResult = null
        cleanup()
        deliver(result)
    }

    private fun cleanup() {
        if (timeoutPosted) {
            handler.removeCallbacks(timeout)
            timeoutPosted = false
        }
        pendingListener?.let { listener ->
            try {
                manager.removeUpdates(listener)
            } catch (_: SecurityException) {
                // Permission can be revoked while the one-shot request is ending.
            }
        }
        pendingListener = null
        deadlineElapsedRealtime = 0L
    }

    companion object {
        const val LOCATION_PERMISSION_REQUEST = 0xA60A
        const val PERMISSION_REQUEST: Int = LOCATION_PERMISSION_REQUEST
        private const val TIMEOUT_MS = 10_000L
        private const val MIN_TIME_MS = 0L
        private const val MIN_DISTANCE_METERS = 0f
    }
}
