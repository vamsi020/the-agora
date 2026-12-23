import Flutter
import UIKit

class SceneDelegate: FlutterSceneDelegate {
  override func sceneWillResignActive(_ scene: UIScene) {
    let window = (scene as? UIWindowScene)?.windows.first(where: \.isKeyWindow)
    AgoraAppSwitchShield.shared.apply(to: window)
    super.sceneWillResignActive(scene)
  }

  override func sceneDidBecomeActive(_ scene: UIScene) {
    AgoraAppSwitchShield.shared.removeFromScreen()
    super.sceneDidBecomeActive(scene)
  }

  override func sceneWillEnterForeground(_ scene: UIScene) {
    AgoraAppSwitchShield.shared.removeFromScreen()
    super.sceneWillEnterForeground(scene)
  }
}
