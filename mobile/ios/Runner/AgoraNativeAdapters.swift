import CoreLocation
import Flutter
import Foundation
import Security
import UIKit

/// Native adapter coordinator. It exposes only the exact allowlisted storage,
/// one-shot coarse location, and app-switcher shield operations.
final class AgoraNativeAdapters: NSObject, CLLocationManagerDelegate {
  static let shared = AgoraNativeAdapters()

  private let allowedKeys = Set(["region_preference", "pending_receipt"])
  private lazy var locationManager: CLLocationManager = {
    let manager = CLLocationManager()
    manager.delegate = self
    if #available(iOS 14.0, *) {
      manager.desiredAccuracy = kCLLocationAccuracyReduced
    } else {
      manager.desiredAccuracy = kCLLocationAccuracyKilometer
    }
    manager.distanceFilter = CLLocationDistanceMax
    return manager
  }()
  private var locationCompletion: AgoraOneShotCompletion<Any?>?
  private var locationTimer: Timer?
  private var locationDeadline: Date?

  private override init() {
    super.init()
  }

  func register(with messenger: FlutterBinaryMessenger) {
    AgoraAppSwitchShield.shared.prepare()
    FlutterMethodChannel(
      name: "com.vamsi020.agora/secure_storage",
      binaryMessenger: messenger
    ).setMethodCallHandler(handleStorage)
    FlutterMethodChannel(
      name: "com.vamsi020.agora/location",
      binaryMessenger: messenger
    ).setMethodCallHandler(handleLocation)
    FlutterMethodChannel(
      name: "com.vamsi020.agora/screen_protection",
      binaryMessenger: messenger
    ).setMethodCallHandler(handleScreenProtection)
  }

  private func handleStorage(_ call: FlutterMethodCall, result: @escaping FlutterResult) {
    guard let arguments = call.arguments as? [String: Any],
          let key = arguments["key"] as? String,
          allowedKeys.contains(key) else {
      result(flutterError("secure_storage_invalid", "Secure storage key was rejected."))
      return
    }

    do {
      switch call.method {
      case "read": result(try readKeychain(key))
      case "write":
        guard let value = arguments["value"] as? String, !value.isEmpty else {
          result(flutterError("invalid_request", "Missing value."))
          return
        }
        try writeKeychain(key, value: value)
        result(nil)
      case "delete":
        try deleteKeychain(key)
        result(nil)
      default: result(FlutterMethodNotImplemented)
      }
    } catch {
      result(flutterError("secure_storage_failed", "Secure storage operation failed."))
    }
  }

  private func handleLocation(_ call: FlutterMethodCall, result: @escaping FlutterResult) {
    guard call.method == "requestSingleCoarseFix" else {
      result(FlutterMethodNotImplemented)
      return
    }
    guard locationCompletion == nil else {
      result(flutterError("location_busy", "A coarse location request is already active."))
      return
    }

    locationCompletion = AgoraOneShotCompletion(result)
    startLocationDeadline()
    switch CLLocationManager.authorizationStatus() {
    case .authorizedWhenInUse, .authorizedAlways:
      beginLocationRequest()
    case .notDetermined:
      locationManager.requestWhenInUseAuthorization()
    case .denied, .restricted:
      finishLocationFailure("location_permission_denied", "Approximate location permission is not granted.")
    @unknown default:
      finishLocationFailure("location_permission_denied", "Approximate location permission is not granted.")
    }
  }

  private func handleScreenProtection(_ call: FlutterMethodCall, result: @escaping FlutterResult) {
    switch call.method {
    case "protect":
      AgoraAppSwitchShield.shared.enable()
      result(nil)
    case "clear":
      AgoraAppSwitchShield.shared.disable()
      result(nil)
    default:
      result(FlutterMethodNotImplemented)
    }
  }

  private func startLocationDeadline() {
    locationTimer?.invalidate()
    locationDeadline = Date().addingTimeInterval(10)
    let timer = Timer(timeInterval: 10, repeats: false) { [weak self] _ in
      self?.finishLocationFailure("location_timeout", "Approximate location timed out.")
    }
    RunLoop.main.add(timer, forMode: .common)
    locationTimer = timer
  }

  private func beginLocationRequest() {
    guard locationCompletion != nil, let deadline = locationDeadline else { return }
    guard Date() < deadline else {
      finishLocationFailure("location_timeout", "Approximate location timed out.")
      return
    }
    locationManager.requestLocation()
  }

  func locationManager(_ manager: CLLocationManager, didUpdateLocations locations: [CLLocation]) {
    guard let location = locations.first else { return }
    finishLocationSuccess(
      latitude: location.coordinate.latitude,
      longitude: location.coordinate.longitude
    )
  }

  func locationManager(_ manager: CLLocationManager, didFailWithError error: Error) {
    finishLocationFailure("location_failed", "Approximate location could not be resolved.")
  }

  func locationManager(
    _ manager: CLLocationManager,
    didChangeAuthorization status: CLAuthorizationStatus
  ) {
    guard locationCompletion != nil else { return }
    switch status {
    case .authorizedWhenInUse, .authorizedAlways: beginLocationRequest()
    case .notDetermined: break
    case .denied, .restricted:
      finishLocationFailure("location_permission_denied", "Approximate location permission is not granted.")
    @unknown default:
      finishLocationFailure("location_permission_denied", "Approximate location permission is not granted.")
    }
  }

  private func finishLocationSuccess(latitude: Double, longitude: Double) {
    guard let completion = takeLocationCompletion() else { return }
    completion(["latitude": latitude, "longitude": longitude])
  }

  private func finishLocationFailure(_ code: String, _ message: String) {
    guard let completion = takeLocationCompletion() else { return }
    completion(flutterError(code, message))
  }

  /// Clears the in-flight token before returning callbacks, making timeout,
  /// authorization, and CoreLocation paths exactly-once.
  private func takeLocationCompletion() -> ((Any?) -> Void)? {
    guard let gate = locationCompletion else { return nil }
    let completion = gate.take {
      locationTimer?.invalidate()
      locationTimer = nil
      locationDeadline = nil
      locationManager.stopUpdatingLocation()
    }
    locationCompletion = nil
    return completion
  }

  private func baseQuery(_ key: String) -> [String: Any] {
    [
      kSecClass as String: kSecClassGenericPassword,
      kSecAttrService as String: "com.vamsi020.agora.secureStorage",
      kSecAttrAccount as String: key,
    ]
  }

  private func readKeychain(_ key: String) throws -> String? {
    var query = baseQuery(key)
    query[kSecReturnData as String] = true
    query[kSecMatchLimit as String] = kSecMatchLimitOne
    var item: CFTypeRef?
    let status = SecItemCopyMatching(query as CFDictionary, &item)
    if status == errSecItemNotFound { return nil }
    guard status == errSecSuccess,
          let data = item as? Data,
          let value = String(data: data, encoding: .utf8) else {
      throw AgoraNativeError.keychain(status)
    }
    return value
  }

  private func writeKeychain(_ key: String, value: String) throws {
    let data = Data(value.utf8)
    let attributes: [String: Any] = [
      kSecValueData as String: data,
      kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly,
      kSecAttrSynchronizable as String: false,
    ]
    let existing = baseQuery(key)
    var status = SecItemUpdate(existing as CFDictionary, attributes as CFDictionary)
    if status == errSecItemNotFound {
      var query = existing
      attributes.forEach { query[$0.key] = $0.value }
      status = SecItemAdd(query as CFDictionary, nil)
    }
    guard status == errSecSuccess else { throw AgoraNativeError.keychain(status) }
  }

  private func deleteKeychain(_ key: String) throws {
    let status = SecItemDelete(baseQuery(key) as CFDictionary)
    if status != errSecSuccess && status != errSecItemNotFound {
      throw AgoraNativeError.keychain(status)
    }
  }

  private func flutterError(_ code: String, _ message: String) -> FlutterError {
    FlutterError(code: code, message: message, details: nil)
  }
}

private enum AgoraNativeError: Error {
  case keychain(OSStatus)
}

/// A retained, neutral iOS app-switcher view. Native registration prepares it
/// synchronously; Dart enablement controls whether inactive scenes use it.
final class AgoraAppSwitchShield {
  static let shared = AgoraAppSwitchShield()
  private var shield: UIView?
  private var enabled = false

  /// Called on the main thread during native adapter registration.
  func prepare() {
    precondition(Thread.isMainThread)
    guard shield == nil else { return }
    let view = UIView()
    view.backgroundColor = UIColor.systemBackground
    view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
    shield = view
  }

  func enable() {
    precondition(Thread.isMainThread)
    prepare()
    enabled = true
  }

  func apply(to window: UIWindow?) {
    precondition(Thread.isMainThread)
    guard enabled, let window, let shield else { return }
    shield.frame = window.bounds
    window.addSubview(shield)
    window.bringSubviewToFront(shield)
  }

  func removeFromScreen() {
    shield?.removeFromSuperview()
  }

  func disable() {
    precondition(Thread.isMainThread)
    enabled = false
    removeFromScreen()
  }

  var isPrepared: Bool { shield != nil }
  var isEnabled: Bool { enabled }
}
