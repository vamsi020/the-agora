import Flutter
import Testing
import UIKit
@testable import Runner

struct RunnerTests {
  @Test func oneShotCompletionRunsCleanupAndCompletesOnce() {
    var cleanupCount = 0
    var values: [String] = []
    let completion = AgoraOneShotCompletion<String> { values.append($0) }

    let first = completion.take { cleanupCount += 1 }
    let second = completion.take { cleanupCount += 1 }
    first?("value")
    second?("late")

    #expect(cleanupCount == 1)
    #expect(values == ["value"])
    #expect(!completion.isPending)
  }

  @MainActor @Test func appSwitchShieldIsPreparedBeforeDartEnablement() {
    let shield = AgoraAppSwitchShield.shared
    shield.prepare()
    #expect(shield.isPrepared)
    #expect(!shield.isEnabled)

    shield.enable()
    #expect(shield.isEnabled)
    shield.disable()
    #expect(!shield.isEnabled)
  }
}
