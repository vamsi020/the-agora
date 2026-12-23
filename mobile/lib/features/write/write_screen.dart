// Flutter 3.50 retains material.dart while announcing its future replacement.
// ignore_for_file: deprecated_member_use
import 'package:flutter/material.dart';

import '../../core/ports.dart';
import '../../design/agora_design.dart';
import 'write_controller.dart';

/// Sensitive Write surface with memory-only text and no restoration/autofill.
class WriteScreen extends StatefulWidget {
  const WriteScreen({
    required this.controller,
    required this.screenProtection,
    this.onPulse,
    super.key,
  });

  final WriteController controller;
  final ScreenProtectionPort screenProtection;
  final VoidCallback? onPulse;

  @override
  State<WriteScreen> createState() => _WriteScreenState();
}

class _WriteScreenState extends State<WriteScreen> with WidgetsBindingObserver {
  late final TextEditingController _editor;
  bool _protectionReady = false;
  bool _protectionBusy = true;
  int _protectionGeneration = 0;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _editor = TextEditingController(text: widget.controller.draft);
    widget.controller.addListener(_changed);
    _protectSensitiveSurface();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      _protectSensitiveSurface();
    }
  }

  @override
  void didUpdateWidget(WriteScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.controller != widget.controller) {
      oldWidget.controller.removeListener(_changed);
      widget.controller.addListener(_changed);
      _syncEditor();
    }
    if (oldWidget.screenProtection != widget.screenProtection) {
      _clearProtection(oldWidget.screenProtection);
      _protectSensitiveSurface();
    }
  }

  Future<void> _protectSensitiveSurface() async {
    final generation = ++_protectionGeneration;
    if (mounted) {
      setState(() {
        _protectionBusy = true;
        _protectionReady = false;
      });
    }
    try {
      await widget.screenProtection.protectSensitiveSurface();
      if (!mounted || generation != _protectionGeneration) return;
      setState(() {
        _protectionBusy = false;
        _protectionReady = true;
      });
    } on Object {
      if (!mounted || generation != _protectionGeneration) return;
      setState(() {
        _protectionBusy = false;
        _protectionReady = false;
      });
    }
  }

  Future<void> _clearProtection(ScreenProtectionPort protection) async {
    try {
      await protection.clearProtection();
    } on Object {
      // The visible surface is already being replaced; a later sensitive
      // surface must independently re-establish and verify protection.
    }
  }

  void _changed() {
    if (!mounted) return;
    _syncEditor();
    setState(() {});
  }

  void _syncEditor() {
    final draft = widget.controller.draft;
    if (_editor.text != draft) {
      _editor.value = TextEditingValue(
        text: draft,
        selection: TextSelection.collapsed(offset: draft.length),
      );
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    widget.controller.removeListener(_changed);
    _editor.dispose();
    _clearProtection(widget.screenProtection);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final controller = widget.controller;
    return Scaffold(
      body: AgoraPage(
        child: !_protectionReady
            ? AgoraStateMessage(
                tone: _protectionBusy
                    ? AgoraStateTone.loading
                    : AgoraStateTone.error,
                title: _protectionBusy
                    ? 'Securing this screen'
                    : 'This screen is not protected',
                message: _protectionBusy
                    ? 'Agora is enabling screen protection.'
                    : 'Agora cannot show sensitive reflection content until screen protection is available.',
                action: _protectionBusy
                    ? null
                    : AgoraButton(
                        key: const Key('retry-screen-protection'),
                        label: 'Retry protection',
                        onPressed: _protectSensitiveSurface,
                      ),
              )
            : switch (controller.phase) {
                WritePhase.recovering => const AgoraStateMessage(
                  tone: AgoraStateTone.loading,
                  title: 'Checking your previous reflection',
                  message: 'Agora is securely checking the pending receipt.',
                ),
                WritePhase.editing => _EditingView(
                  controller: controller,
                  editor: _editor,
                ),
                WritePhase.confirming => _ConfirmingView(
                  controller: controller,
                ),
                WritePhase.submitting => const AgoraStateMessage(
                  tone: AgoraStateTone.loading,
                  title: 'Sending reflection',
                  message:
                      'Submitting the same frozen reflection exactly once.',
                ),
                WritePhase.statusUnknown => _UnknownView(
                  controller: controller,
                ),
                WritePhase.accepted => _AcceptedView(
                  controller: controller,
                  onPulse: widget.onPulse,
                ),
                WritePhase.safeError => AgoraStateMessage(
                  tone: AgoraStateTone.error,
                  title: 'Agora could not continue safely',
                  message: _safeErrorMessage(controller.safeErrorCode),
                ),
              },
      ),
    );
  }
}

class _EditingView extends StatelessWidget {
  const _EditingView({required this.controller, required this.editor});

  final WriteController controller;
  final TextEditingController editor;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Text('Write', style: Theme.of(context).textTheme.displaySmall),
      const SizedBox(height: AgoraSpacing.compact),
      Text(
        '${controller.region.name} · Week of ${_weekLabel(controller.weekStart)} UTC',
        style: Theme.of(context).textTheme.bodyMedium,
      ),
      const SizedBox(height: AgoraSpacing.section),
      Semantics(
        textField: true,
        excludeSemantics: true,
        label: 'Weekly reflection',
        hint: 'Your reflection is kept in memory only.',
        child: TextField(
          key: const Key('reflection-field'),
          controller: editor,
          onChanged: controller.draftChanged,
          keyboardType: TextInputType.multiline,
          minLines: 8,
          maxLines: 14,
          maxLength: null,
          enableSuggestions: false,
          autocorrect: false,
          autofillHints: const <String>[],
          restorationId: null,
          decoration: const InputDecoration(
            labelText: 'Your reflection',
            alignLabelWithHint: true,
          ),
        ),
      ),
      if (controller.showCounter) ...[
        const SizedBox(height: AgoraSpacing.compact),
        Semantics(
          liveRegion: true,
          child: Text(
            '${controller.codePointCount} / 2,000',
            key: const Key('character-counter'),
            textAlign: TextAlign.end,
            style: Theme.of(context).textTheme.bodyMedium,
          ),
        ),
      ],
      if (controller.validationMessage != null) ...[
        const SizedBox(height: AgoraSpacing.grid),
        AgoraStateMessage(
          tone: AgoraStateTone.error,
          title: 'Check your reflection',
          message: controller.validationMessage!,
        ),
      ],
      const SizedBox(height: AgoraSpacing.grid),
      const Text('Drafts stay in memory and disappear when Agora closes.'),
      const SizedBox(height: AgoraSpacing.section),
      AgoraButton(
        key: const Key('review-reflection'),
        label: 'Review reflection',
        busy: controller.isBusy,
        onPressed: controller.isBusy ? null : controller.review,
      ),
    ],
  );
}

class _ConfirmingView extends StatelessWidget {
  const _ConfirmingView({required this.controller});

  final WriteController controller;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Text(
        'Review your reflection',
        style: Theme.of(context).textTheme.headlineMedium,
      ),
      const SizedBox(height: AgoraSpacing.grid),
      AgoraPaperCard(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              '${controller.region.name} · Week of ${_weekLabel(controller.weekStart)} UTC',
            ),
            const SizedBox(height: AgoraSpacing.grid),
            const Text('This cannot be edited or deleted.'),
          ],
        ),
      ),
      const SizedBox(height: AgoraSpacing.section),
      AgoraButton(
        key: const Key('submit-reflection'),
        label: 'Submit reflection',
        onPressed: controller.confirm,
      ),
      const SizedBox(height: AgoraSpacing.compact),
      AgoraButton(
        label: 'Back to editing',
        secondary: true,
        onPressed: controller.cancelConfirmation,
      ),
    ],
  );
}

class _UnknownView extends StatelessWidget {
  const _UnknownView({required this.controller});

  final WriteController controller;

  @override
  Widget build(BuildContext context) => AgoraStateMessage(
    tone: AgoraStateTone.error,
    title: 'Submission status is unknown',
    message:
        'We couldn’t confirm whether Agora received your reflection. Retry or '
        'check status before writing a new one.',
    action: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (controller.retrySnapshot != null) ...[
          AgoraButton(
            key: const Key('retry-submission'),
            label: 'Retry',
            busy: controller.isBusy,
            onPressed: controller.isBusy ? null : controller.retry,
          ),
          const SizedBox(height: AgoraSpacing.compact),
        ],
        AgoraButton(
          key: const Key('check-status'),
          label: 'Check status',
          secondary: true,
          busy: controller.isBusy,
          onPressed: controller.isBusy ? null : controller.checkStatus,
        ),
      ],
    ),
  );
}

class _AcceptedView extends StatelessWidget {
  const _AcceptedView({required this.controller, this.onPulse});

  final WriteController controller;
  final VoidCallback? onPulse;

  @override
  Widget build(BuildContext context) {
    final week = controller.receipt!.weekStart;
    return AgoraPaperCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          const Icon(Icons.check_circle_outline, size: 48),
          const SizedBox(height: AgoraSpacing.grid),
          Text(
            'Reflection received for the week of ${_weekLabel(week)}',
            style: Theme.of(context).textTheme.headlineMedium,
          ),
          const SizedBox(height: AgoraSpacing.grid),
          const Text(
            'Your reflection appears only in aggregate snapshots when privacy thresholds are met.',
          ),
          if (onPulse != null) ...[
            const SizedBox(height: AgoraSpacing.section),
            AgoraButton(label: 'View Pulse', onPressed: onPulse),
            const SizedBox(height: AgoraSpacing.compact),
          ],
          if (onPulse == null) const SizedBox(height: AgoraSpacing.section),
          AgoraButton(
            key: const Key('write-another'),
            label: 'Write another',
            secondary: onPulse != null,
            busy: controller.isBusy,
            onPressed: controller.isBusy ? null : controller.writeAnother,
          ),
        ],
      ),
    );
  }
}

String _weekLabel(DateTime date) => date.toIso8601String().substring(0, 10);

String _safeErrorMessage(String? code) => switch (code) {
  'SECURE_STORAGE_UNAVAILABLE' =>
    'Secure local storage is unavailable. No unencrypted copy was saved.',
  'SESSION_INVALID' =>
    'Agora could not establish a valid anonymous session. Try again later.',
  'REGION_UNAVAILABLE' =>
    'Your selected country is unavailable in the current catalog.',
  'REGION_CATALOG_STALE' =>
    'The region catalog changed again. Check the submission status before trying later.',
  'REGION_CATALOG_RECOVERY_FAILED' =>
    'Agora could not safely switch to the refreshed region catalog.',
  _ => 'Agora could not submit the reflection safely. Please try again later.',
};
