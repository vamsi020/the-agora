// Flutter 3.50 retains material.dart while announcing its future replacement.
// ignore_for_file: deprecated_member_use
import 'package:flutter/material.dart';

import '../../api/contracts.dart';
import '../../core/ports.dart';
import '../../design/agora_design.dart';
import '../onboarding/onboarding_controller.dart';

const futureRegionConfirmation =
    'Changing country affects future reflections only. Your weekly one-submission limit stays the same.';

/// Settings actions that change coarse region metadata only; reflection state is untouched.
class SettingsScreen extends StatefulWidget {
  const SettingsScreen({
    required this.onboarding,
    required this.location,
    required this.api,
    super.key,
  });

  final OnboardingController onboarding;
  final LocationPort location;
  final AgoraApiPort api;

  @override
  State<SettingsScreen> createState() => _SettingsScreenState();
}

class _SettingsScreenState extends State<SettingsScreen> {
  bool _resolving = false;
  String? _message;

  Future<void> _confirmRegion(RegionDto region) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Change country?'),
        content: const Text(futureRegionConfirmation),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('Keep country'),
          ),
          FilledButton(
            key: const Key('confirm-region-change'),
            onPressed: () => Navigator.pop(context, true),
            child: const Text('Change country'),
          ),
        ],
      ),
    );
    if (confirmed == true && mounted) {
      await widget.onboarding.selectRegion(region);
      if (mounted) {
        setState(() => _message = widget.onboarding.notice);
      }
    }
  }

  Future<void> _reResolve() async {
    final proceed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Use approximate location again?'),
        content: const Text(
          'Agora will request one approximate location to choose a country. '
          'The location is discarded after resolution.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('Continue'),
          ),
        ],
      ),
    );
    if (proceed != true || !mounted) return;
    setState(() {
      _resolving = true;
      _message = null;
    });
    try {
      final fix = await widget.location.requestSingleCoarseFix();
      final resolved = await widget.api.resolveRegion(
        fix.latitude,
        fix.longitude,
      );
      final matches = widget.onboarding.catalog?.regions.where(
        (item) => item.code == resolved.regionCode,
      );
      if (matches == null || matches.isEmpty) {
        throw const FormatException('Unknown country');
      }
      final region = matches.single;
      if (!mounted) return;
      final confirmed = await showDialog<bool>(
        context: context,
        builder: (context) => AlertDialog(
          title: Text('Use ${region.name}?'),
          content: const Text(futureRegionConfirmation),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context, false),
              child: const Text('Keep country'),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(context, true),
              child: const Text('Change country'),
            ),
          ],
        ),
      );
      if (confirmed == true) await widget.onboarding.selectRegion(region);
    } on Object {
      if (mounted) {
        setState(() => _message = manualFallbackMessage);
      }
    } finally {
      if (mounted) setState(() => _resolving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final onboarding = widget.onboarding;
    return Scaffold(
      body: AgoraPage(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text('Settings', style: Theme.of(context).textTheme.displaySmall),
            const SizedBox(height: AgoraSpacing.grid),
            AgoraPaperCard(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    'Country',
                    style: Theme.of(context).textTheme.headlineSmall,
                  ),
                  const SizedBox(height: AgoraSpacing.compact),
                  Text(
                    onboarding.selectedRegion?.name ?? 'No country selected',
                  ),
                  const SizedBox(height: AgoraSpacing.grid),
                  const Text(futureRegionConfirmation),
                ],
              ),
            ),
            const SizedBox(height: AgoraSpacing.section),
            for (final region
                in onboarding.catalog?.regions ?? const <RegionDto>[])
              if (region.code != onboarding.selectedRegion?.code) ...[
                AgoraButton(
                  key: ValueKey('change-region-${region.code}'),
                  label: 'Change to ${region.name}',
                  secondary: true,
                  onPressed: () => _confirmRegion(region),
                ),
                const SizedBox(height: AgoraSpacing.compact),
              ],
            AgoraButton(
              key: const Key('reresolve-region'),
              label: _resolving
                  ? 'Resolving country…'
                  : 'Use approximate location again',
              icon: Icons.near_me_outlined,
              secondary: true,
              busy: _resolving,
              onPressed: _resolving ? null : _reResolve,
            ),
            if (_message != null) ...[
              const SizedBox(height: AgoraSpacing.grid),
              AgoraStateMessage(title: 'Country update', message: _message!),
            ],
            const SizedBox(height: AgoraSpacing.section),
            const SelectableText(
              'Privacy: https://github.com/vamsi020/the-agora/blob/main/docs/privacy.md',
            ),
            const SizedBox(height: AgoraSpacing.compact),
            const SelectableText(
              'Security: https://github.com/vamsi020/the-agora/security/policy',
            ),
          ],
        ),
      ),
    );
  }
}
