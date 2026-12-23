# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
Changes follow [airport-data-js](https://github.com/aashishvanand/airport-data-js/blob/main/CHANGELOG.md), which this library ports.

## [1.2.0] - 2026-12-24

This release changes the types of two `Airport` fields, so code that reads them needs an update: see Breaking Changes.

### ⚠️ Breaking Changes

- **`Airport.ElevationFt` and `Airport.RunwayLength` are `*int`**, nil when unknown ([#20](https://github.com/aashishvanand/airport-data-go/issues/20)). Before, an unknown value was 0, the same as a real elevation of 0 ft. In JSON an unknown value is now `null`.
- **Invalid input is an error** instead of an empty result ([#21](https://github.com/aashishvanand/airport-data-go/issues/21)): coordinates out of range, a radius that is not positive, an empty airport type or time zone, malformed codes, an unknown `sortBy`, a limit outside 1-1000 in `GetLargestAirportsByContinent` (0 still means 10), and names over 100 characters.
- **Size caps**: 500 codes in `GetMultipleAirports` and 100 in `CalculateDistanceMatrix`.

### 🆕 New Features

- **LLM tools**: `AirportTools` returns the JSON Schema tool definitions of airport-data-js, and `ExecuteTool` validates arguments and calls the function ([#22](https://github.com/aashishvanand/airport-data-go/issues/22)).
- **`ErrNotFound` and `ErrInvalidInput`** for `errors.Is` ([#24](https://github.com/aashishvanand/airport-data-go/issues/24)). Messages of not-found errors are unchanged.
- **More filters** in `FindAirportsFilter`: `IATA`, `ICAO`, `Timezone` (retired names work), `Name`, `ScheduledService`, `ElevationFt`, `RunwayLength` and the URL fields.
- **Lite build**: `-tags airportdata_lite` embeds only airports with an IATA code, without URLs.
- **Go 1.21 is enough**; 1.26.1 was required before.

### 🐛 Fixes

- **Average elevation in the country and continent stats** counts airports at 0 ft and matches airport-data-js (US 1,284 ft, was 1,301).
- `GetLargestAirportsByContinent` returns ties in a stable order.
- Distances between antipodal points can no longer be `NaN`.

### 🗃️ Data

Synced with airport-data-js 4.2.0 (18,766 airports):

- **Runway lengths corrected**: 3,340 corrected, 3,906 filled in and 6 impossible values cleared. Some were in metres (Istanbul IST had 4,100 ft; it is 13,451) or cut short (Buffalo BUF had 15 ft; it is 8,829). This changes results that use runway length: `MinRunwayFt` filters, `GetLargestAirportsByContinent`, average runway lengths and the order of some search results. For example, `Search("Paris", nil)` now starts with CDG instead of ORY.
- **Added Zaozhuang Yiyun Airport** (ZZH/ZSZF); updated 11 city names and 10 elevations.
- **Cleared foreign ICAO codes**, the tracker URLs built from them and wrong elevations on 13 Dutch rail and bus stations (such as QAR and QYM).
- **Bishkek (BSZ) has a city code again.**

### ⚡ Performance

- The dataset is embedded compressed: 0.9 MB instead of 12.2 MB in every binary ([#23](https://github.com/aashishvanand/airport-data-go/issues/23)).
- `FindNearbyAirports` and `FindNearestAirport` use a latitude index instead of scanning every airport.

### 🔧 Tooling

- CI tests Go 1.21 and the two latest releases, validates the dataset, and runs gofmt, staticcheck, govulncheck, CodeQL and OpenSSF Scorecard. A weekly job reports when the dataset differs from airport-data-js.
- GitHub Releases quote the changelog section of the version.
- `Airport.UTC` is marked as deprecated in favour of `GetUtcOffset`.

## [1.1.1] - 2026-12-04

### 🐛 Fixes

- **Camooweal (CML) elevation is 780 ft** (was 241: OurAirports stores it in metres), matching airport-data-js 4.1.2.

### 🔧 Tooling

- The update skill follows branch → pull request into `main` → pull request into `release`, and stages changed test files and `CHANGELOG.md`.

## [1.1.0] - 2026-12-04

Brings the library in line with airport-data-js 4.1.0, 4.1.1 and the fixes after them, on the same dataset (18,765 airports).

### 🆕 New Features

- **`Search`**: ranked, accent-insensitive, typo-tolerant search across codes, cities and names, with metro-area expansion and former city names.
- **City lookups**: `GetAirportsByCity` by city name and `GetAirportsByCityCode` by IATA metro code (e.g. `NYC`).
- **Time helpers**: `GetUtcOffset`, `GetLocalTime` and `FormatAirportTime` give an airport's DST-aware UTC offset and local time.
- **New fields**: `City`, `CityCode` and `FaaCode` on every airport, and matching `FindAirports` filters.
- Optional limits for nearby and by-type lookups; nearby results come back nearest first with their distance.

### 🔄 Changes

- **Codes are trimmed and case-insensitive**: IATA, ICAO, country, continent and city codes, validation included (`'lhr'`, `' LHR '` and `'LHR'` are the same).
- `GetAutocompleteSuggestions` uses the search ranking; `SearchByName` is accent-insensitive.
- Search queries need at least 2 letters or digits after normalization.

### 🐛 Fixes

- **Dataset synced with airport-data-js**: duplicate airports merged, HBE is now ALY (Alexandria), continent, coordinate and city corrections, HTTPS links.
- **Elevations corrected for about 9,600 airports**, from OurAirports where a record with the airport's code lies within 10 km (Key West EYW had 19,371 ft; it is 3). Six airports where OurAirports is wrong too are overridden: DYG 712 ft, MIG 1,703 ft, HXD 9,380 ft, CQW 5,730 ft, HTT 9,662 ft and PZI 6,483 ft. No airport is above 14,600 ft.
- **Fuzzy search matches typos in multi-word names**: `John F Kenedy` and `Charles de Gaule` now find JFK and CDG. Every query word must match a different word of the name, as a prefix or within its own typo budget (1 edit from 4 letters, 2 from 8), so `john john kenedy` does not match JFK.
- **A closer name match decides the fuzzy score**: `sa josee` ranks San Jose SJC first.
- **Time zones**: `America/Godthab` (56 airports) is now `America/Nuuk` and `Europe/Kiev` (3) `Europe/Kyiv`. Zones IANA merged into others, such as `America/Yellowknife`, keep their own name. `GetAirportsByTimezone` also accepts the retired spellings, ignores surrounding whitespace and rejects a blank name. Zones load even where the system lacks the old names.
- **`IsDST` is false after a permanent offset change** (Moscow after October 2014, Turkey after September 2016, Morocco after October 2026). Real summer time is unchanged, including Morocco's Ramadan shift.
- **City names**: Cam Ranh CXR is in Nha Trang and Enugu ENU in Enugu; `Izmir` finds both ADB and IGL.
- The `types` search filter ignores surrounding whitespace.
- `FindNearbyAirportsWithLimit` sorts on the exact distance and rounds afterwards, so two airports that round to the same distance keep their true order.

### 🔧 Tooling

- CodeRabbit reviews and CI run on pull requests into `release` as well as `main`.

## [1.0.2]

Earlier releases are listed on the [releases page](https://github.com/aashishvanand/airport-data-go/releases).
