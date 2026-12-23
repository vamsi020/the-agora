import 'dart:async';

import 'package:flutter/foundation.dart';

import '../../api/contracts.dart';
import '../../core/ports.dart';
import 'region_catalog.dart';

const manualFallbackMessage =
    'No problem—choose your country manually. Approximate location is optional.';

/// Explicit onboarding state machine.
///
/// Construction is side-effect free except for [initialize]. In particular,
/// initialization never requests location permission or starts a location fix.
enum OnboardingStep {
  loading,
  welcome,
  rationale,
  resolving,
  manual,
  ready,
  unavailable,
}

final class OnboardingController extends ChangeNotifier {
  OnboardingController({
    required SecureStoragePort storage,
    required LocationPort location,
    required AgoraApiPort api,
    RegionCatalogStore? catalogStore,
  }) : _storage = storage,
       _location = location,
       _api = api,
       _catalogStore = catalogStore ?? RegionCatalogStore();

  final SecureStoragePort _storage;
  final LocationPort _location;
  final AgoraApiPort _api;
  final RegionCatalogStore _catalogStore;

  OnboardingStep step = OnboardingStep.loading;
  RegionCatalogDto? catalog;
  StoredRegionPreference? preference;
  String? notice;
  String query = '';
  RegionDto? selectedRegion;
  bool _locationAttempted = false;
  bool _disposed = false;
  int _generation = 0;

  List<RegionDto> get filteredRegions {
    final needle = query.trim().toLowerCase();
    final regions = catalog?.regions ?? const <RegionDto>[];
    if (needle.isEmpty) return List<RegionDto>.unmodifiable(regions);
    return List<RegionDto>.unmodifiable(
      regions.where((region) {
        return region.name.toLowerCase().contains(needle) ||
            region.code.toLowerCase().contains(needle);
      }),
    );
  }

  Future<void> initialize() async {
    final generation = ++_generation;
    try {
      final offlineCatalog = await _catalogStore.load();
      final stored = await _storage.getRegionPreference();
      if (!_active(generation)) return;
      catalog = offlineCatalog;
      preference = stored;
      if (stored != null && _contains(offlineCatalog, stored.regionCode)) {
        selectedRegion = _find(offlineCatalog, stored.regionCode);
        step = OnboardingStep.ready;
      } else {
        step = OnboardingStep.welcome;
      }
      _notify();
      unawaited(_refreshCatalog());
    } catch (_) {
      if (!_active(generation)) return;
      step = OnboardingStep.unavailable;
      notice =
          'Secure local storage is unavailable. Agora cannot safely continue.';
      _notify();
    }
  }

  void chooseApproximateLocation() {
    if (step != OnboardingStep.welcome && step != OnboardingStep.manual) return;
    step = OnboardingStep.rationale;
    notice = null;
    _notify();
  }

  void chooseManualCountry() {
    step = OnboardingStep.manual;
    query = '';
    notice = null;
    _notify();
  }

  void cancelRationale() {
    step = OnboardingStep.welcome;
    _notify();
  }

  Future<void> confirmApproximateLocation() async {
    if (step != OnboardingStep.rationale || _locationAttempted) return;
    _locationAttempted = true;
    final generation = ++_generation;
    step = OnboardingStep.resolving;
    notice = null;
    _notify();
    try {
      // The native port owns the one-shot coarse request and 10-second timeout.
      // This controller never retries or repeats it after a failure.
      final fix = await _location.requestSingleCoarseFix();
      final resolved = await _api.resolveRegion(fix.latitude, fix.longitude);
      final current = catalog;
      if (current == null ||
          resolved.catalogVersion != current.catalogVersion ||
          !_contains(current, resolved.regionCode)) {
        _fallback(generation);
        return;
      }
      await _persist(
        generation,
        StoredRegionPreference(
          regionCode: resolved.regionCode,
          catalogVersion: resolved.catalogVersion,
        ),
      );
    } catch (_) {
      _fallback(generation);
    }
  }

  void search(String value) {
    query = value;
    _notify();
  }

  Future<void> selectRegion(RegionDto region) async {
    if (catalog == null || !_contains(catalog!, region.code)) return;
    final generation = ++_generation;
    await _persist(
      generation,
      StoredRegionPreference(
        regionCode: region.code,
        catalogVersion: catalog!.catalogVersion,
      ),
    );
  }

  Future<void> retryStorage() async {
    step = OnboardingStep.loading;
    notice = null;
    _notify();
    await initialize();
  }

  Future<void> _persist(int generation, StoredRegionPreference value) async {
    try {
      await _storage.setRegionPreference(value);
      if (!_active(generation)) return;
      preference = value;
      selectedRegion = _find(catalog!, value.regionCode);
      step = OnboardingStep.ready;
      notice = null;
      _notify();
    } catch (_) {
      if (!_active(generation)) return;
      preference = null;
      selectedRegion = null;
      step = OnboardingStep.unavailable;
      notice =
          'Agora could not save your country securely. No unencrypted copy was saved.';
      _notify();
    }
  }

  Future<void> _refreshCatalog() async {
    try {
      final online = await _api.getRegions();
      if (_disposed || online.catalogVersion <= catalog!.catalogVersion) return;
      catalog = online;
      final stored = preference;
      if (stored == null) {
        if (step == OnboardingStep.manual || step == OnboardingStep.welcome) {
          _notify();
        }
        return;
      }
      if (!_contains(online, stored.regionCode)) {
        preference = null;
        selectedRegion = null;
        step = OnboardingStep.manual;
        notice = manualFallbackMessage;
        query = '';
        _notify();
        return;
      }
      if (stored.catalogVersion == online.catalogVersion) {
        selectedRegion = _find(online, stored.regionCode);
        _notify();
        return;
      }
      final reconciled = StoredRegionPreference(
        regionCode: stored.regionCode,
        catalogVersion: online.catalogVersion,
      );
      try {
        await _storage.setRegionPreference(reconciled);
        if (_disposed) return;
        preference = reconciled;
        selectedRegion = _find(online, reconciled.regionCode);
        _notify();
      } catch (_) {
        if (_disposed) return;
        preference = null;
        selectedRegion = null;
        step = OnboardingStep.unavailable;
        notice =
            'Agora could not save the current country catalog securely. No unencrypted copy was saved.';
        _notify();
      }
    } catch (_) {
      // The bundled catalog remains authoritative for this offline flow.
    }
  }

  void _fallback(int generation) {
    if (!_active(generation)) return;
    step = OnboardingStep.manual;
    notice = manualFallbackMessage;
    _notify();
  }

  bool _contains(RegionCatalogDto value, String code) =>
      value.regions.any((region) => region.code == code);

  RegionDto _find(RegionCatalogDto value, String code) =>
      value.regions.singleWhere((region) => region.code == code);

  bool _active(int generation) => !_disposed && generation == _generation;

  void _notify() {
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }
}
