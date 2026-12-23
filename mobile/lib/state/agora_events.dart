import 'package:flutter/foundation.dart';

import '../api/contracts.dart';
import '../core/submission_snapshot.dart';

sealed class AgoraEvent {
  const AgoraEvent();
}

sealed class OnboardingEvent extends AgoraEvent {
  const OnboardingEvent();
}

final class ApproximateLocationRequested extends OnboardingEvent {
  const ApproximateLocationRequested();
}

final class RegionSelected extends OnboardingEvent {
  const RegionSelected(this.region);
  final RegionDto region;
}

final class LocationResolutionFailed extends OnboardingEvent {
  const LocationResolutionFailed();
}

sealed class WriteEvent extends AgoraEvent {
  const WriteEvent();
}

@immutable
final class DraftChanged extends WriteEvent {
  const DraftChanged(this.text);
  final String text;
}

final class ReviewRequested extends WriteEvent {
  const ReviewRequested();
}

@immutable
final class SubmissionConfirmed extends WriteEvent {
  const SubmissionConfirmed(this.snapshot);
  final NormalizedSubmissionSnapshot snapshot;
}

final class SubmissionRetryRequested extends WriteEvent {
  const SubmissionRetryRequested();
}

final class ReceiptCheckRequested extends WriteEvent {
  const ReceiptCheckRequested();
}

final class SubmissionCancelled extends WriteEvent {
  const SubmissionCancelled();
}

sealed class AgoraState {
  const AgoraState();
}

sealed class OnboardingState extends AgoraState {
  const OnboardingState();
}

final class OnboardingRequired extends OnboardingState {
  const OnboardingRequired();
}

final class ResolvingLocation extends OnboardingState {
  const ResolvingLocation();
}

@immutable
final class RegionReady extends OnboardingState {
  const RegionReady(this.region);
  final RegionDto region;
}

sealed class WriteState extends AgoraState {
  const WriteState();
}

@immutable
final class Editing extends WriteState {
  const Editing({this.validationMessage});
  final String? validationMessage;
}

@immutable
final class Confirming extends WriteState {
  const Confirming(this.snapshot);
  final NormalizedSubmissionSnapshot snapshot;
}

@immutable
final class Submitting extends WriteState {
  const Submitting(this.snapshot);
  final NormalizedSubmissionSnapshot snapshot;
}

@immutable
final class StatusUnknown extends WriteState {
  const StatusUnknown(this.snapshot);
  final NormalizedSubmissionSnapshot snapshot;
}

@immutable
final class Accepted extends WriteState {
  const Accepted(this.receipt);
  final ReceiptDto receipt;
}

@immutable
final class SafeWriteError extends WriteState {
  const SafeWriteError({required this.code});
  final String code;
}
