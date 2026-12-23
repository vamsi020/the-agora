import 'package:flutter/widgets.dart';

import 'config/agora_config.dart';

void main() {
  const platformName = String.fromEnvironment(
    'AGORA_PLATFORM',
    defaultValue: 'android',
  );
  final platform = switch (platformName) {
    'android' => AgoraPlatform.android,
    'ios' => AgoraPlatform.ios,
    _ => throw const FormatException('AGORA_PLATFORM must be android or ios'),
  };
  final config = AgoraConfig.fromEnvironment(platform: platform);
  runApp(AgoraScaffold(config: config));
}

@immutable
class AgoraScaffold extends StatelessWidget {
  const AgoraScaffold({required this.config, super.key});

  final AgoraConfig config;

  @override
  Widget build(BuildContext context) {
    return const Directionality(
      textDirection: TextDirection.ltr,
      child: Center(child: Text('Agora scaffold')),
    );
  }
}
