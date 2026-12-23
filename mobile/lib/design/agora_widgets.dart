// ignore_for_file: deprecated_member_use
// Flutter 3.50 retains material.dart while announcing its future replacement.
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'agora_spacing.dart';
import 'agora_theme.dart';

/// Bounds a page to 600dp and adds page margins plus system safe areas.
///
/// The internal [Scrollable] prevents clipping at 200% text scale and on short
/// displays while preserving a logical top-to-bottom reading/focus order.
class AgoraPage extends StatelessWidget {
  const AgoraPage({required this.child, this.scrollable = true, super.key});

  final Widget child;
  final bool scrollable;

  @override
  Widget build(BuildContext context) {
    final content = Align(
      alignment: Alignment.topCenter,
      child: ConstrainedBox(
        constraints: const BoxConstraints(
          maxWidth: AgoraSpacing.maximumContentWidth,
        ),
        child: Padding(
          padding: const EdgeInsets.all(AgoraSpacing.page),
          child: child,
        ),
      ),
    );
    return SafeArea(
      child: scrollable ? SingleChildScrollView(child: content) : content,
    );
  }
}

/// Flat, bordered paper surface; elevation is deliberately always zero.
class AgoraPaperCard extends StatelessWidget {
  const AgoraPaperCard({required this.child, this.padding, super.key});

  final Widget child;
  final EdgeInsetsGeometry? padding;

  @override
  Widget build(BuildContext context) {
    final tokens = _tokens(context);
    return Container(
      decoration: BoxDecoration(
        color: tokens.colors.surface,
        border: Border.all(
          color: tokens.colors.border,
          width: AgoraSpacing.cardBorder,
        ),
        borderRadius: BorderRadius.circular(AgoraSpacing.cardRadius),
      ),
      padding: padding ?? const EdgeInsets.all(AgoraSpacing.grid),
      child: child,
    );
  }
}

/// A high-contrast Field Notes action with a guaranteed 48dp target.
class AgoraButton extends StatelessWidget {
  const AgoraButton({
    required this.label,
    required this.onPressed,
    this.icon,
    this.secondary = false,
    this.busy = false,
    this.semanticHint,
    super.key,
  });

  final String label;
  final VoidCallback? onPressed;
  final IconData? icon;
  final bool secondary;
  final bool busy;
  final String? semanticHint;

  @override
  Widget build(BuildContext context) {
    final tokens = _tokens(context);
    final enabled = onPressed != null && !busy;
    final foreground = secondary
        ? tokens.colors.primaryText
        : tokens.colors.onCivicTeal;
    final background = secondary
        ? tokens.colors.surface
        : tokens.colors.civicTeal;
    final child = Row(
      mainAxisSize: MainAxisSize.min,
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        if (busy)
          SizedBox.square(
            dimension: 20,
            child: CircularProgressIndicator(
              strokeWidth: 2,
              color: foreground,
              semanticsLabel: 'Loading',
            ),
          )
        else if (icon != null)
          Icon(icon, size: 20, color: foreground),
        if (busy || icon != null) const SizedBox(width: AgoraSpacing.compact),
        Flexible(child: Text(label, textAlign: TextAlign.center)),
      ],
    );
    return Semantics(
      button: true,
      enabled: enabled,
      hint: semanticHint,
      child: ExcludeSemantics(
        child: FocusableActionDetector(
          enabled: enabled,
          mouseCursor: enabled
              ? SystemMouseCursors.click
              : SystemMouseCursors.forbidden,
          shortcuts: <ShortcutActivator, Intent>{
            SingleActivator(LogicalKeyboardKey.enter): const ActivateIntent(),
            SingleActivator(LogicalKeyboardKey.space): const ActivateIntent(),
          },
          actions: <Type, Action<Intent>>{
            ActivateIntent: CallbackAction<ActivateIntent>(
              onInvoke: (_) {
                if (enabled) onPressed?.call();
                return null;
              },
            ),
          },
          child: Builder(
            builder: (context) {
              final focused = Focus.of(context).hasFocus;
              return Material(
                color: Colors.transparent,
                child: InkWell(
                  onTap: enabled ? onPressed : null,
                  borderRadius: BorderRadius.circular(
                    AgoraSpacing.buttonRadius,
                  ),
                  focusColor: Colors.transparent,
                  child: AnimatedContainer(
                    duration: tokens.motionDuration,
                    constraints: const BoxConstraints(
                      minHeight: AgoraSpacing.minimumTarget,
                      minWidth: AgoraSpacing.minimumTarget,
                    ),
                    padding: const EdgeInsets.all(4),
                    decoration: BoxDecoration(
                      color: focused
                          ? tokens.colors.primaryText
                          : Colors.transparent,
                      borderRadius: BorderRadius.circular(
                        AgoraSpacing.buttonRadius + 4,
                      ),
                    ),
                    child: DecoratedBox(
                      decoration: BoxDecoration(
                        color: enabled ? background : tokens.colors.border,
                        border: Border.all(
                          color: enabled
                              ? (secondary
                                    ? tokens.colors.border
                                    : tokens.colors.civicTeal)
                              : tokens.colors.border,
                        ),
                        borderRadius: BorderRadius.circular(
                          AgoraSpacing.buttonRadius,
                        ),
                      ),
                      child: Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: AgoraSpacing.grid - 4,
                          vertical: 8,
                        ),
                        child: DefaultTextStyle.merge(
                          style: Theme.of(context).textTheme.labelLarge!
                              .copyWith(
                                color: enabled
                                    ? foreground
                                    : tokens.colors.mutedText,
                              ),
                          child: child,
                        ),
                      ),
                    ),
                  ),
                ),
              );
            },
          ),
        ),
      ),
    );
  }
}

enum AgoraStateTone { loading, error, suppressed, neutral }

/// Text-first loading, error, and privacy-suppression primitive.
class AgoraStateMessage extends StatelessWidget {
  const AgoraStateMessage({
    required this.title,
    required this.message,
    this.tone = AgoraStateTone.neutral,
    this.action,
    super.key,
  });

  final String title;
  final String message;
  final AgoraStateTone tone;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    final tokens = _tokens(context);
    final (icon, label, accent) = switch (tone) {
      AgoraStateTone.loading => (
        Icons.hourglass_bottom,
        'Loading',
        tokens.colors.civicTeal,
      ),
      AgoraStateTone.error => (
        Icons.error_outline,
        'Error',
        tokens.colors.error,
      ),
      AgoraStateTone.suppressed => (
        Icons.visibility_off_outlined,
        'Privacy protected',
        tokens.colors.mutedText,
      ),
      AgoraStateTone.neutral => (
        Icons.info_outline,
        'Notice',
        tokens.colors.civicTeal,
      ),
    };
    return AgoraPaperCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Semantics(
            liveRegion:
                tone == AgoraStateTone.error || tone == AgoraStateTone.loading,
            container: true,
            label: '$label. $title. $message',
            child: ExcludeSemantics(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Icon(icon, color: accent, size: 24),
                      const SizedBox(width: AgoraSpacing.grid),
                      Expanded(
                        child: Text(
                          title,
                          style: Theme.of(context).textTheme.headlineSmall,
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: AgoraSpacing.compact),
                  Text(message, style: Theme.of(context).textTheme.bodyLarge),
                ],
              ),
            ),
          ),
          if (action != null) ...[
            const SizedBox(height: AgoraSpacing.grid),
            action!,
          ],
        ],
      ),
    );
  }
}

AgoraThemeTokens _tokens(BuildContext context) =>
    Theme.of(context).extension<AgoraThemeTokens>()!;
