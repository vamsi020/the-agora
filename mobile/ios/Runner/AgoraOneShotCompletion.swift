import Foundation

/// Thread-confined exactly-once result gate for native one-shot operations.
/// The owner performs cancellation cleanup before consuming the completion.
final class AgoraOneShotCompletion<Value> {
  private var completion: ((Value) -> Void)?

  init(_ completion: @escaping (Value) -> Void) {
    self.completion = completion
  }

  func take(cleanup: () -> Void) -> ((Value) -> Void)? {
    guard let completion else { return nil }
    self.completion = nil
    cleanup()
    return completion
  }

  var isPending: Bool { completion != nil }
}
