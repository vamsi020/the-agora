import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

import '../../api/contracts.dart';

const bundledRegionCatalogAsset = 'assets/regions/regions.json';

/// Loads the generated, geometry-free country catalog used for manual selection.
///
/// The asset is deliberately bundled so onboarding works without a network.
/// Online callers may replace it with a validated newer catalog, but this loader
/// never accepts or retains geographic geometry.
final class RegionCatalogStore {
  RegionCatalogStore({AssetBundle? bundle}) : _bundle = bundle ?? rootBundle;

  final AssetBundle _bundle;
  RegionCatalogDto? _cached;

  Future<RegionCatalogDto> load() async {
    final cached = _cached;
    if (cached != null) return cached;
    final source = await _bundle.loadString(bundledRegionCatalogAsset);
    final decoded = jsonDecode(source);
    if (decoded is! Map<String, Object?>) {
      throw const FormatException('region catalog must be an object');
    }
    final catalog = RegionCatalogDto.fromJson(decoded);
    final keys = <String>{};
    for (var index = 0; index < catalog.regions.length; index++) {
      final region = catalog.regions[index];
      if (!keys.add(region.code)) {
        throw const FormatException('region catalog contains a duplicate code');
      }
      if (index > 0) {
        final previous = catalog.regions[index - 1];
        if (previous.name.compareTo(region.name) > 0 ||
            (previous.name == region.name &&
                previous.code.compareTo(region.code) > 0)) {
          throw const FormatException('region catalog is not sorted');
        }
      }
    }
    _cached = catalog;
    return catalog;
  }
}

/// Replaces an in-memory catalog only when the server version is newer.
@immutable
final class RegionCatalogSelection {
  const RegionCatalogSelection({required this.catalog, required this.region});

  final RegionCatalogDto catalog;
  final RegionDto region;
}
