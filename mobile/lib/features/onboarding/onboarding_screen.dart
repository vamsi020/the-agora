// Flutter 3.50 retains material.dart while announcing its future replacement.
// ignore_for_file: deprecated_member_use
import 'package:flutter/material.dart';

import '../../design/agora_design.dart';
import 'onboarding_controller.dart';

/// First-launch privacy and region onboarding.
///
/// Approximate location is reachable only through an in-app rationale and a
/// second explicit action. The screen never prompts while being built.
class OnboardingScreen extends StatefulWidget {
  const OnboardingScreen({required this.controller, super.key});

  final OnboardingController controller;

  @override
  State<OnboardingScreen> createState() => _OnboardingScreenState();
}

class _OnboardingScreenState extends State<OnboardingScreen> {
  final _searchController = TextEditingController();

  @override
  void initState() {
    super.initState();
    widget.controller.addListener(_changed);
  }

  @override
  void didUpdateWidget(OnboardingScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.controller != widget.controller) {
      oldWidget.controller.removeListener(_changed);
      widget.controller.addListener(_changed);
    }
  }

  void _changed() {
    if (mounted) setState(() {});
  }

  @override
  void dispose() {
    widget.controller.removeListener(_changed);
    _searchController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final controller = widget.controller;
    return Scaffold(
      body: AnimatedSwitcher(
        duration: Theme.of(
          context,
        ).extension<AgoraThemeTokens>()!.motionDuration,
        child: AgoraPage(
          key: ValueKey(controller.step),
          child: switch (controller.step) {
            OnboardingStep.loading => const _LoadingView(),
            OnboardingStep.welcome => _WelcomeView(controller: controller),
            OnboardingStep.rationale => _RationaleView(controller: controller),
            OnboardingStep.resolving => const _ResolvingView(),
            OnboardingStep.manual => _ManualView(
              controller: controller,
              searchController: _searchController,
            ),
            OnboardingStep.ready => _ReadyView(controller: controller),
            OnboardingStep.unavailable => _UnavailableView(
              controller: controller,
            ),
          },
        ),
      ),
    );
  }
}

class _LoadingView extends StatelessWidget {
  const _LoadingView();

  @override
  Widget build(BuildContext context) => const AgoraStateMessage(
    tone: AgoraStateTone.loading,
    title: 'Preparing Agora',
    message: 'Checking this device’s secure local state.',
  );
}

class _WelcomeView extends StatelessWidget {
  const _WelcomeView({required this.controller});

  final OnboardingController controller;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          'A quiet place to reflect',
          style: Theme.of(context).textTheme.displaySmall,
        ),
        const SizedBox(height: AgoraSpacing.grid),
        Text(
          'Your weekly reflection helps shape a country-level civic pulse without creating a public personal feed.',
          style: Theme.of(context).textTheme.bodyLarge,
        ),
        const SizedBox(height: AgoraSpacing.section),
        const AgoraPaperCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              _PrivacyFact(
                icon: Icons.visibility_off_outlined,
                text: 'Individual reflections never appear in a public feed.',
              ),
              SizedBox(height: AgoraSpacing.grid),
              _PrivacyFact(
                icon: Icons.memory_outlined,
                text: 'Drafts stay in memory and disappear when Agora closes.',
              ),
              SizedBox(height: AgoraSpacing.grid),
              _PrivacyFact(
                icon: Icons.place_outlined,
                text:
                    'Agora keeps only your country. Scrubbed source text is retained for 30 days.',
              ),
            ],
          ),
        ),
        const SizedBox(height: AgoraSpacing.section),
        Text(
          'Choose how to find your country',
          style: Theme.of(context).textTheme.headlineSmall,
        ),
        const SizedBox(height: AgoraSpacing.grid),
        AgoraButton(
          label: 'Use approximate location',
          icon: Icons.near_me_outlined,
          onPressed: controller.chooseApproximateLocation,
          semanticHint:
              'Shows a privacy rationale before any system permission request.',
        ),
        const SizedBox(height: AgoraSpacing.compact),
        AgoraButton(
          label: 'Choose country manually',
          icon: Icons.search_outlined,
          secondary: true,
          onPressed: controller.chooseManualCountry,
        ),
      ],
    );
  }
}

class _PrivacyFact extends StatelessWidget {
  const _PrivacyFact({required this.icon, required this.text});

  final IconData icon;
  final String text;

  @override
  Widget build(BuildContext context) => Semantics(
    container: true,
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Icon(icon, size: 24),
        const SizedBox(width: AgoraSpacing.grid),
        Expanded(
          child: Text(text, style: Theme.of(context).textTheme.bodyLarge),
        ),
      ],
    ),
  );
}

class _RationaleView extends StatelessWidget {
  const _RationaleView({required this.controller});

  final OnboardingController controller;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Text(
        'Use your country, not your exact place',
        style: Theme.of(context).textTheme.headlineMedium,
      ),
      const SizedBox(height: AgoraSpacing.grid),
      AgoraPaperCard(
        child: Text(
          'If you continue, your device will request approximate location once. Agora sends that one location over HTTPS to choose a country, then discards it. Precise and background location are never requested. You can choose manually instead.',
          style: Theme.of(context).textTheme.bodyLarge,
        ),
      ),
      const SizedBox(height: AgoraSpacing.section),
      AgoraButton(
        label: 'Continue with approximate location',
        icon: Icons.near_me_outlined,
        onPressed: controller.confirmApproximateLocation,
      ),
      const SizedBox(height: AgoraSpacing.compact),
      AgoraButton(
        label: 'Choose country manually',
        secondary: true,
        onPressed: controller.chooseManualCountry,
      ),
      TextButton(
        onPressed: controller.cancelRationale,
        child: const Text('Back'),
      ),
    ],
  );
}

class _ResolvingView extends StatelessWidget {
  const _ResolvingView();

  @override
  Widget build(BuildContext context) => const AgoraStateMessage(
    tone: AgoraStateTone.loading,
    title: 'Finding your country',
    message: 'Agora is making one approximate location request.',
  );
}

class _ManualView extends StatelessWidget {
  const _ManualView({required this.controller, required this.searchController});

  final OnboardingController controller;
  final TextEditingController searchController;

  @override
  Widget build(BuildContext context) {
    final regions = controller.filteredRegions;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          'Choose your country',
          style: Theme.of(context).textTheme.headlineMedium,
        ),
        const SizedBox(height: AgoraSpacing.compact),
        Text(
          'Your country is stored securely and can be changed later.',
          style: Theme.of(context).textTheme.bodyLarge,
        ),
        if (controller.notice != null) ...[
          const SizedBox(height: AgoraSpacing.grid),
          AgoraStateMessage(
            title: 'Manual selection is available',
            message: controller.notice!,
          ),
        ],
        const SizedBox(height: AgoraSpacing.grid),
        Semantics(
          textField: true,
          label: 'Search countries by name or ISO code',
          child: TextField(
            key: const Key('country-search'),
            controller: searchController,
            onChanged: controller.search,
            decoration: const InputDecoration(
              labelText: 'Search countries',
              prefixIcon: Icon(Icons.search_outlined),
            ),
          ),
        ),
        const SizedBox(height: AgoraSpacing.grid),
        if (regions.isEmpty)
          const AgoraStateMessage(
            title: 'No countries match',
            message: 'Try a country name or two-letter code.',
          )
        else
          for (final region in regions) ...[
            AgoraButton(
              key: ValueKey('country-${region.code}'),
              label: '${region.name} · ${region.code}',
              secondary: true,
              onPressed: () => controller.selectRegion(region),
            ),
            const SizedBox(height: AgoraSpacing.compact),
          ],
      ],
    );
  }
}

class _ReadyView extends StatelessWidget {
  const _ReadyView({required this.controller});

  final OnboardingController controller;

  @override
  Widget build(BuildContext context) => AgoraPaperCard(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          'Country saved securely',
          style: Theme.of(context).textTheme.headlineMedium,
        ),
        const SizedBox(height: AgoraSpacing.grid),
        Text(
          controller.selectedRegion?.name ?? 'Country selected',
          style: Theme.of(context).textTheme.bodyLarge,
        ),
        const SizedBox(height: AgoraSpacing.grid),
        Text(
          'Region onboarding is complete. Writing a reflection is implemented in a later subtask.',
          style: Theme.of(context).textTheme.bodyLarge,
        ),
      ],
    ),
  );
}

class _UnavailableView extends StatelessWidget {
  const _UnavailableView({required this.controller});

  final OnboardingController controller;

  @override
  Widget build(BuildContext context) => AgoraStateMessage(
    tone: AgoraStateTone.error,
    title: 'Agora cannot continue safely',
    message: controller.notice ?? 'Secure local storage is unavailable.',
    action: AgoraButton(label: 'Retry', onPressed: controller.retryStorage),
  );
}
