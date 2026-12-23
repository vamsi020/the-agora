// Flutter 3.50 retains material.dart while announcing its future replacement.
// ignore_for_file: deprecated_member_use
import 'dart:async';

import 'package:flutter/material.dart';

import 'api/agora_api_client.dart';
import 'config/agora_config.dart';
import 'core/ports.dart';
import 'core/platform_adapters.dart';
import 'design/agora_design.dart';
import 'features/onboarding/onboarding_controller.dart';
import 'features/onboarding/onboarding_screen.dart';
import 'features/settings/settings_screen.dart';
import 'features/write/write_controller.dart';
import 'features/write/write_screen.dart';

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
  const storage = AgoraMethodChannelSecureStorage();
  const protection = AgoraMethodChannelScreenProtection();
  final api = AgoraApiClient(baseUrl: config.baseUrl);
  final controller = OnboardingController(
    storage: storage,
    location: const AgoraMethodChannelLocation(),
    api: api,
  );
  runApp(
    AgoraScaffold(
      config: config,
      controller: controller,
      storage: storage,
      api: api,
      screenProtection: protection,
      initialize: true,
    ),
  );
}

@immutable
class AgoraScaffold extends StatefulWidget {
  const AgoraScaffold({
    required this.config,
    required this.controller,
    required this.storage,
    required this.api,
    required this.screenProtection,
    this.initialize = false,
    super.key,
  });

  final AgoraConfig config;
  final OnboardingController controller;
  final SecureStoragePort storage;
  final FrozenSubmissionApiPort api;
  final ScreenProtectionPort screenProtection;
  final bool initialize;

  @override
  State<AgoraScaffold> createState() => _AgoraScaffoldState();
}

class _AgoraScaffoldState extends State<AgoraScaffold> {
  WriteController? _writeController;
  int _tabIndex = 0;

  @override
  void initState() {
    super.initState();
    if (widget.initialize) widget.controller.initialize();
  }

  @override
  void didUpdateWidget(AgoraScaffold oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.initialize && !oldWidget.initialize) {
      widget.controller.initialize();
    }
  }

  @override
  void dispose() {
    _writeController?.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => MaterialApp(
    title: 'Agora',
    debugShowCheckedModeBanner: false,
    theme: agoraTheme(
      brightness: Brightness.light,
      reducedMotion: MediaQuery.disableAnimationsOf(context),
    ),
    darkTheme: agoraTheme(
      brightness: Brightness.dark,
      reducedMotion: MediaQuery.disableAnimationsOf(context),
    ),
    themeMode: ThemeMode.system,
    home: ListenableBuilder(
      listenable: widget.controller,
      builder: (context, _) {
        final region = widget.controller.selectedRegion;
        final preference = widget.controller.preference;
        if (region == null || preference == null) {
          return OnboardingScreen(controller: widget.controller);
        }
        final write = _writeController;
        if (write == null) {
          _writeController = WriteController(
            storage: widget.storage,
            api: widget.api,
            region: region,
            catalogVersion: preference.catalogVersion,
          );
          unawaited(_writeController!.recoverPendingReceipt());
        } else {
          _writeController!.region = region;
          _writeController!.catalogVersion = preference.catalogVersion;
        }
        return ListenableBuilder(
          listenable: _writeController!,
          builder: (context, _) {
            if (_writeController!.isCheckingLaunchReceipt) {
              return const Scaffold(
                body: AgoraPage(
                  child: AgoraStateMessage(
                    tone: AgoraStateTone.loading,
                    title: 'Checking previous receipt',
                    message:
                        'Agora is checking the pending receipt before Write opens.',
                  ),
                ),
              );
            }
            return Scaffold(
              body: _tabIndex == 0
                  ? WriteScreen(
                      controller: _writeController!,
                      screenProtection: widget.screenProtection,
                    )
                  : SettingsScreen(
                      onboarding: widget.controller,
                      location: const AgoraMethodChannelLocation(),
                      api: widget.api,
                    ),
              bottomNavigationBar: NavigationBar(
                selectedIndex: _tabIndex,
                onDestinationSelected: (index) =>
                    setState(() => _tabIndex = index),
                destinations: const [
                  NavigationDestination(
                    icon: Icon(Icons.edit_note),
                    label: 'Write',
                  ),
                  NavigationDestination(
                    icon: Icon(Icons.settings_outlined),
                    label: 'Settings',
                  ),
                ],
              ),
            );
          },
        );
      },
    ),
  );
}
