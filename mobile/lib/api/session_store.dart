import 'contracts.dart';

/// The bearer session is process-memory state and is never exposed to storage.
final class AgoraSessionStore {
  AgoraSessionStore();

  AnonymousSessionDto? _session;

  AnonymousSessionDto? activeAt(DateTime instant) {
    final session = _session;
    if (session == null || !session.expiresAt.isAfter(instant.toUtc())) {
      return null;
    }
    return session;
  }

  String? tokenAt(DateTime instant) => activeAt(instant)?.token;

  void store(AnonymousSessionDto session) {
    _session = session;
  }

  void clear() {
    _session = null;
  }
}
