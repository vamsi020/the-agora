import Flutter
import UIKit

class SceneDelegate: FlutterSceneDelegate {
  override func sceneWillResignActive(_ scene: UIScene) {
    AgoraAppSwitchShield.shared.hide()
    super.sceneWillResignActive(scene)
  }

  override func sceneDidBecomeActive(_ scene: UIScene) {
    AgoraAppSwitchShield.shared.clearFromScreen()
    super.sceneDidBecomeActive(scene)
  }

  override func sceneWillEnterForeground(_ scene: UIScene) {
    AgoraAppSwitchShield.shared.clearFromScreen()
    super.sceneWillEnterForeground(scene)
  }
}
