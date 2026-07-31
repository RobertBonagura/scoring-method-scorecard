import 'dart:convert';

import 'package:http/http.dart' as http;

import '../models/scorecard.dart';

/// Where the API lives. A --dart-define rather than a constant because the host
/// changes per target: an Android emulator cannot see the host's localhost and
/// needs http://10.0.2.2:8080.
const apiBaseUrl = String.fromEnvironment(
  'API_BASE_URL',
  defaultValue: 'http://localhost:8080',
);

/// The outcome of a call, returned rather than thrown.
///
/// Non-2xx responses are data here, not exceptions: every error the API returns
/// is a documented part of the contract, and two of them (round_in_progress,
/// incomplete_scorecard) are things the UI acts on rather than merely reports.
/// Mirrors ApiResult in the debug client's src/api.ts.
class ApiResult<T> {
  const ApiResult.success(this.data, this.status)
      : error = null,
        transportError = null;

  const ApiResult.failure(this.error, this.status)
      : data = null,
        transportError = null;

  const ApiResult.transport(this.transportError)
      : data = null,
        error = null,
        status = null;

  final T? data;
  final ApiError? error;

  /// Set only when the request never reached the server at all — no connection,
  /// DNS failure, or a CORS preflight the browser refused. Distinct from an
  /// error the server sent back.
  final String? transportError;
  final int? status;

  bool get ok => error == null && transportError == null;

  /// True when the failure is [code], for the two 409s the UI handles specially.
  bool isError(String code) => error?.code == code;
}

/// A field the caller means to write. Wrapping is what separates "not mentioned"
/// (a null Patch) from "set this to null" (a Patch holding null).
///
/// This mirrors optional[T] in internal/api and exists for the same reason: the
/// server treats an omitted field and an explicit null differently, and
/// collapsing them would make a mis-tapped grade impossible to undo.
class Patch<T> {
  const Patch(this.value);

  const Patch.clear() : value = null;

  final T? value;
}

/// A partial update to one hole. Every field defaults to null, meaning "leave
/// this column alone".
class ScoreEdit {
  const ScoreEdit({
    this.enterZoneResult,
    this.downInThreeResult,
    this.shortPuttResult,
    this.totalPutts,
    this.totalStrokes,
  });

  final Patch<ZoneResult>? enterZoneResult;
  final Patch<DownInThree>? downInThreeResult;
  final Patch<ShortPutt>? shortPuttResult;
  final Patch<int>? totalPutts;
  final Patch<int>? totalStrokes;

  /// Inserts a key only for the fields actually being changed. Serializing the
  /// whole model instead would send nulls for untouched fields and wipe grades
  /// the player never touched.
  Map<String, dynamic> toJson() {
    final body = <String, dynamic>{};
    if (enterZoneResult != null) {
      body['enter_zone_result'] = enterZoneResult!.value?.wire;
    }
    if (downInThreeResult != null) {
      body['down_in_three_result'] = downInThreeResult!.value?.wire;
    }
    if (shortPuttResult != null) {
      body['short_putt_result'] = shortPuttResult!.value?.wire;
    }
    if (totalPutts != null) {
      body['total_putts'] = totalPutts!.value;
    }
    if (totalStrokes != null) {
      body['total_strokes'] = totalStrokes!.value;
    }
    return body;
  }

  bool get isEmpty => toJson().isEmpty;
}

class ScorecardApi {
  ScorecardApi({http.Client? httpClient, this.baseUrl = apiBaseUrl})
      : _http = httpClient ?? http.Client();

  final http.Client _http;
  final String baseUrl;

  Future<ApiResult<List<ScorecardSummary>>> listScorecards({
    String? userId,
    ScorecardStatus? status,
    int? limit,
  }) {
    final query = <String, String>{
      'user_id': ?userId,
      if (status != null) 'status': status.wire,
      if (limit != null) 'limit': '$limit',
    };

    return _send(
      () => _http.get(_uri('/scorecards', query)),
      (json) => (json['scorecards'] as List<dynamic>)
          .map((e) => ScorecardSummary.fromJson(e as Map<String, dynamic>))
          .toList(),
    );
  }

  Future<ApiResult<Scorecard>> getScorecard(String id) {
    return _send(
      () => _http.get(_uri('/scorecards/$id')),
      Scorecard.fromJson,
    );
  }

  Future<ApiResult<Scorecard>> startRound({
    required String courseId,
    required String userId,
  }) {
    return _send(
      () => _http.post(
        _uri('/courses/$courseId/start_round'),
        headers: _jsonHeaders,
        body: jsonEncode({'user_id': userId}),
      ),
      Scorecard.fromJson,
    );
  }

  Future<ApiResult<Score>> patchScore({
    required String scorecardId,
    required String scoreId,
    required ScoreEdit edit,
  }) {
    return _send(
      () => _http.patch(
        _uri('/scorecards/$scorecardId/scores/$scoreId'),
        headers: _jsonHeaders,
        body: jsonEncode(edit.toJson()),
      ),
      Score.fromJson,
    );
  }

  Future<ApiResult<Scorecard>> publish(String scorecardId) {
    return _send(
      () => _http.post(_uri('/scorecards/$scorecardId/publish')),
      Scorecard.fromJson,
    );
  }

  Future<ApiResult<void>> deleteScorecard(String scorecardId) {
    return _send(
      () => _http.delete(_uri('/scorecards/$scorecardId')),
      (_) {},
    );
  }

  void close() => _http.close();

  static const _jsonHeaders = {'Content-Type': 'application/json'};

  Uri _uri(String path, [Map<String, String>? query]) {
    final uri = Uri.parse('$baseUrl$path');
    return query == null || query.isEmpty ? uri : uri.replace(queryParameters: query);
  }

  /// One place that turns an HTTP exchange into an ApiResult, so every endpoint
  /// reports transport failures, error envelopes and decode failures the same
  /// way instead of each call site inventing its own handling.
  Future<ApiResult<T>> _send<T>(
    Future<http.Response> Function() request,
    T Function(Map<String, dynamic>) decode,
  ) async {
    final http.Response response;
    try {
      response = await request();
    } catch (e) {
      return ApiResult<T>.transport('$e');
    }

    // 204 from DELETE has no body to decode.
    if (response.statusCode == 204 || response.body.isEmpty) {
      if (response.statusCode >= 200 && response.statusCode < 300) {
        return ApiResult<T>.success(null, response.statusCode);
      }
      return ApiResult<T>.failure(
        ApiError(code: 'unexpected_status', message: 'HTTP ${response.statusCode}'),
        response.statusCode,
      );
    }

    final Map<String, dynamic> json;
    try {
      json = jsonDecode(response.body) as Map<String, dynamic>;
    } catch (e) {
      return ApiResult<T>.transport('could not decode response: $e');
    }

    if (response.statusCode < 200 || response.statusCode >= 300) {
      try {
        return ApiResult<T>.failure(ApiError.fromJson(json), response.statusCode);
      } catch (_) {
        return ApiResult<T>.failure(
          ApiError(code: 'unexpected_status', message: 'HTTP ${response.statusCode}'),
          response.statusCode,
        );
      }
    }

    try {
      return ApiResult<T>.success(decode(json), response.statusCode);
    } on WireFormatException catch (e) {
      // The server sent something this build does not understand, which means
      // the app is older than the API. Surfacing it beats rendering nonsense.
      return ApiResult<T>.transport(e.message);
    }
  }
}
