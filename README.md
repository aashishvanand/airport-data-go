# Airport Data Go

A comprehensive Go library for retrieving airport information by IATA codes, ICAO codes, and various other criteria. This library provides easy access to a large dataset of airports worldwide with detailed information including coordinates, timezone, type, and external links.

## Installation

```bash
go get github.com/aashishvanand/airport-data-go
```

Requires Go 1.21 or later.

## Features

- Comprehensive airport database with worldwide coverage
- Ranked, typo-tolerant search across codes, cities and names (`Search`)
- City and metro-area lookups (`GetAirportsByCity`, `GetAirportsByCityCode`)
- DST-aware local time helpers (`GetUtcOffset`, `GetLocalTime`, `FormatAirportTime`)
- Case- and whitespace-insensitive codes (`"lhr"`, `" LHR "` and `"LHR"` are equivalent)
- Search by IATA codes, ICAO codes, country, continent, and more
- Geographic proximity search with customizable radius
- External links to Wikipedia, airport websites, and flight tracking services
- Distance calculation between airports
- Filter by airport type (large_airport, medium_airport, small_airport, heliport, seaplane_base, closed)
- Timezone-based airport lookup
- Autocomplete suggestions for search interfaces
- Advanced multi-criteria filtering
- Statistical analysis by country and continent
- Bulk operations for multiple airports
- Code validation utilities
- Airport ranking by runway length and elevation
- Tool definitions and a dispatcher for LLM function calling (`AirportTools`, `ExecuteTool`)
- Zero external dependencies
- Data embedded at compile time via `//go:embed`, compressed to under 1 MB

## Airport Data Structure

Each airport is represented by the `Airport` struct:

```go
type Airport struct {
    IATA             string  `json:"iata"`              // 3-letter IATA code
    ICAO             string  `json:"icao"`              // 4-letter ICAO code ("" when unknown)
    FAACode          string  `json:"faa_code"`          // FAA identifier for US airports without a 4-letter ICAO code (e.g. "80F")
    Timezone         string  `json:"time"`              // Timezone identifier
    UTC              float64 `json:"utc"`               // Deprecated: July snapshot, ignores DST. Use GetUtcOffset
    CountryCode      string  `json:"country_code"`      // 2-letter country code
    Continent        string  `json:"continent"`         // 2-letter continent code (AS, EU, NA, SA, AF, OC, AN)
    Name             string  `json:"airport"`           // Airport name
    City             string  `json:"city"`              // City or municipality served ("" when unknown)
    CityCode         string  `json:"city_code"`         // IATA city/metro code, e.g. "NYC", "LON" ("" when unknown)
    Latitude         float64 `json:"latitude"`          // Latitude coordinate
    Longitude        float64 `json:"longitude"`         // Longitude coordinate
    ElevationFt      *int    `json:"elevation_ft"`      // Elevation in feet (nil when unknown)
    Type             string  `json:"type"`              // Airport type
    ScheduledService string  `json:"scheduled_service"` // Has scheduled commercial service
    Wikipedia        string  `json:"wikipedia"`         // Wikipedia URL
    Website          string  `json:"website"`           // Official website URL
    RunwayLength     *int    `json:"runway_length"`     // Longest runway in feet (nil when unknown)
    Flightradar24URL string  `json:"flightradar24_url"` // Flightradar24 URL
    RadarboxURL      string  `json:"radarbox_url"`      // Radarbox URL
    FlightawareURL   string  `json:"flightaware_url"`   // FlightAware URL
}
```

`ElevationFt` and `RunwayLength` are pointers because 0 ft is a real elevation. Check for nil
before use, and treat the values as read-only: copies of an airport share them.

```go
if a.ElevationFt != nil {
    fmt.Println(*a.ElevationFt, "ft")
}
```

## Basic Usage

```go
package main

import (
    "fmt"
    "log"

    airportdata "github.com/aashishvanand/airport-data-go"
)

func main() {
    // Get airport by IATA code
    airports, err := airportdata.GetAirportByIata("SIN")
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(airports[0].Name) // "Singapore Changi Airport"

    // Get airport by ICAO code
    airports, err = airportdata.GetAirportByIcao("WSSS")
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(airports[0].CountryCode) // "SG"

    // Search airports by name
    airports, err = airportdata.SearchByName("Singapore")
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Found %d airports matching 'Singapore'\n", len(airports))

    // Find nearby airports (within 50km of coordinates)
    nearby, err := airportdata.FindNearbyAirports(1.35019, 103.994003, 50)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Found %d airports near Singapore Changi\n", len(nearby))
}
```

## API Reference

### Core Search Functions

#### `GetAirportByIata(iataCode string) ([]Airport, error)`

Finds airports by their 3-letter IATA code.

```go
airports, err := airportdata.GetAirportByIata("LHR")
```

#### `GetAirportByIcao(icaoCode string) ([]Airport, error)`

Finds airports by their 4-character ICAO code.

```go
airports, err := airportdata.GetAirportByIcao("EGLL")
```

#### `SearchByName(query string) ([]Airport, error)`

Searches for airports by name (case- and accent-insensitive, at least 2 Latin letters or digits
and at most 100 characters).

```go
airports, err := airportdata.SearchByName("Heathrow")
airports, err = airportdata.SearchByName("Zurich") // matches "Zürich"
```

#### `Search(query string, opts *SearchOptions) ([]SearchResult, error)`

Unified, ranked search: exact IATA > ICAO > IATA city/metro code > exact city > city prefix >
name prefix > substring > typo-tolerant match, with major scheduled-service airports first.
Case- and accent-insensitive. An exact city match pulls in the rest of the metro area, and
common former names are recognized (Bombay, Peking, Saigon, Kiev, Roma, München, ...).
Each result embeds the `Airport` plus `Score` and `MatchType`.

```go
results, err := airportdata.Search("New York", nil) // JFK, EWR, LGA, ...
results, err = airportdata.Search("LON", nil)       // LHR, LGW, STN, LTN, LCY, SEN
results, err = airportdata.Search("frankfrut", nil) // typo-tolerant: FRA first
results, err = airportdata.Search("paris", &airportdata.SearchOptions{
    Limit:         3,                         // 1-100, default 10
    ScheduledOnly: true,
    Types:         []string{"large_airport"},
    CountryCode:   "FR",
    DisableFuzzy:  false,
})
```

#### `GetAirportsByCity(city string) ([]Airport, error)`

Airports serving a city (case- and accent-insensitive exact match, major airports first).
Returns an empty slice when nothing matches.

```go
airports, err := airportdata.GetAirportsByCity("sao paulo") // GRU, CGH, ...
airports, err = airportdata.GetAirportsByCity("Bombay")     // BOM
```

#### `GetAirportsByCityCode(cityCode string) ([]Airport, error)`

All airports sharing an IATA city/metro code.

```go
airports, err := airportdata.GetAirportsByCityCode("NYC") // JFK, EWR, LGA, ...
```

### Geographic Functions

#### `FindNearbyAirports(lat, lon, radiusKm float64) ([]NearbyAirport, error)`

Finds airports within a specified radius of given coordinates, nearest first, each with its
`Distance` in km. `FindNearbyAirportsWithLimit` caps the number of results. Coordinates out of
range and a radius that is not positive are errors.

```go
nearby, err := airportdata.FindNearbyAirports(51.5074, -0.1278, 100)
// Returns airports within 100km of London coordinates
closest3, err := airportdata.FindNearbyAirportsWithLimit(51.5074, -0.1278, 100, 3)
```

#### `CalculateDistance(code1, code2 string) (float64, error)`

Calculates the great-circle distance between two airports using IATA or ICAO codes.

```go
distance, err := airportdata.CalculateDistance("LHR", "JFK")
// Returns distance in kilometers (approximately 5540)
```

#### `FindNearestAirport(lat, lon float64, filter *FindAirportsFilter) (*NearbyAirport, error)`

Finds the single nearest airport to given coordinates, optionally with filters.

```go
// Find nearest airport to coordinates
nearest, err := airportdata.FindNearestAirport(1.35019, 103.994003, nil)

// Find nearest large airport with scheduled service
scheduled := true
nearest, err = airportdata.FindNearestAirport(1.35019, 103.994003, &airportdata.FindAirportsFilter{
    Type:                "large_airport",
    HasScheduledService: &scheduled,
})
```

### Filtering Functions

#### `GetAirportByCountryCode(countryCode string) ([]Airport, error)`

Finds all airports in a specific country.

```go
usAirports, err := airportdata.GetAirportByCountryCode("US")
```

#### `GetAirportByContinent(continentCode string) ([]Airport, error)`

Finds all airports on a specific continent.

```go
asianAirports, err := airportdata.GetAirportByContinent("AS")
// Continent codes: AS, EU, NA, SA, AF, OC, AN
```

#### `GetAirportsByType(airportType string) ([]Airport, error)`

Finds airports by their type.

```go
largeAirports, err := airportdata.GetAirportsByType("large_airport")
// Available types: large_airport, medium_airport, small_airport, heliport, seaplane_base, closed

// Convenience search for all airports
allAirports, err := airportdata.GetAirportsByType("airport")
// Returns large_airport, medium_airport, and small_airport

// At most 5 results
firstFive, err := airportdata.GetAirportsByTypeWithLimit("large_airport", 5)
```

#### `GetAirportsByTimezone(timezone string) ([]Airport, error)`

Finds all airports within a specific timezone.

```go
londonAirports, err := airportdata.GetAirportsByTimezone("Europe/London")
```

#### `FindAirports(filter FindAirportsFilter) ([]Airport, error)`

Finds airports matching multiple criteria. `FindNearestAirport` and `GetAirportCount` take the
same filter. Its fields are `IATA`, `ICAO`, `FAACode`, `CountryCode`, `Continent`, `City`,
`CityCode`, `Name`, `Type`, `Timezone`, `HasScheduledService`, `ScheduledService`, `MinRunwayFt`,
`RunwayLength`, `ElevationFt` and the URL fields.

```go
// Find large airports in Great Britain with scheduled service
scheduled := true
airports, err := airportdata.FindAirports(airportdata.FindAirportsFilter{
    CountryCode:         "GB",
    Type:                "large_airport",
    HasScheduledService: &scheduled,
})

// Find airports with minimum runway length
longRunwayAirports, err := airportdata.FindAirports(airportdata.FindAirportsFilter{
    MinRunwayFt: 10000,
})

// City, metro code and FAA identifier filters
nycAirports, err := airportdata.FindAirports(airportdata.FindAirportsFilter{CityCode: "NYC"})

// Time zone filter; retired names such as "Europe/Kiev" work too
kyivAirports, err := airportdata.FindAirports(airportdata.FindAirportsFilter{Timezone: "Europe/Kyiv"})
```

### Time Zone & Local Time

These use the airport's IANA time zone and the system zoneinfo database, so they follow
daylight saving time. A zero `time.Time` means now. Programs deployed where zoneinfo is
missing (scratch containers, some Windows setups) can add `import _ "time/tzdata"`.

Results are only as current as that database. For example, Morocco's change in 2026 needs tzdb
2026f; on an older system the offset is the old one. Go uses the system's database when there is
one, even with `time/tzdata` imported. To use another, set the `ZONEINFO` environment variable to
the path of a `zoneinfo.zip`.

`FormatAirportTime` takes a Go time layout and always writes English month and day names. There
is no localisation as in airport-data-js; use `local.Local` with a localisation library for that.

```go
t := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)

offset, err := airportdata.GetUtcOffset("JFK", t) // -4 (EDT); -5 in December

local, err := airportdata.GetLocalTime("LHR", t)
// local.ISO == "2026-07-01T13:00:00+01:00", local.IsDST == true, local.Local is a time.Time

s, err := airportdata.FormatAirportTime("NRT", t, "")          // "Jul 1, 2026, 9:00 PM"
s, err = airportdata.FormatAirportTime("NRT", t, "15:04 MST")  // "21:00 JST"
```

### Advanced Functions

#### `GetAutocompleteSuggestions(query string) ([]Airport, error)`

Provides up to 10 autocomplete suggestions, ranked like `Search` (codes, partial ICAO codes,
cities, metro codes and names; major airports first). Queries shorter than 2 characters return
an empty slice.

```go
suggestions, err := airportdata.GetAutocompleteSuggestions("Lon")
```

#### `GetAirportLinks(code string) (*AirportLinks, error)`

Gets external links for an airport using IATA or ICAO code.

```go
links, err := airportdata.GetAirportLinks("SIN")
// Returns:
// AirportLinks{
//     Website:      "https://www.changiairport.com",
//     Wikipedia:    "https://en.wikipedia.org/wiki/Singapore_Changi_Airport",
//     Flightradar24: "https://www.flightradar24.com/airport/SIN",
//     Radarbox:     "https://www.radarbox.com/airport/WSSS",
//     Flightaware:  "https://www.flightaware.com/live/airport/WSSS",
// }
```

### Statistical & Analytical Functions

#### `GetAirportStatsByCountry(countryCode string) (*AirportStats, error)`

Gets comprehensive statistics about airports in a specific country.

```go
stats, err := airportdata.GetAirportStatsByCountry("US")
// stats.Total, stats.ByType, stats.WithScheduledService, etc.
```

#### `GetAirportStatsByContinent(continentCode string) (*ContinentStats, error)`

Gets comprehensive statistics about airports on a specific continent.

```go
stats, err := airportdata.GetAirportStatsByContinent("AS")
```

#### `GetLargestAirportsByContinent(continentCode string, limit int, sortBy string) ([]Airport, error)`

Gets the largest airports on a continent by `"runway"` length or `"elevation"`. The limit is
1 to 1000; 0 means 10.

```go
// Get top 5 airports in Asia by runway length
airports, err := airportdata.GetLargestAirportsByContinent("AS", 5, "runway")

// Get top 10 airports in South America by elevation
highAltitude, err := airportdata.GetLargestAirportsByContinent("SA", 10, "elevation")
```

### Bulk Operations

#### `GetMultipleAirports(codes []string) ([]*Airport, error)`

Fetches multiple airports by their IATA or ICAO codes in one call, at most 500.

```go
airports, err := airportdata.GetMultipleAirports([]string{"SIN", "LHR", "JFK", "WSSS"})
// Returns slice of *Airport (nil for codes not found)
```

#### `CalculateDistanceMatrix(codes []string) (*DistanceMatrix, error)`

Calculates distances between all pairs of airports in a list of 2 to 100 codes.

```go
matrix, err := airportdata.CalculateDistanceMatrix([]string{"SIN", "LHR", "JFK"})
// matrix.Distances["SIN"]["LHR"] => distance in km
// matrix.Distances["LHR"]["JFK"] => distance in km
```

### Validation & Utilities

#### `ValidateIataCode(code string) (bool, error)`

Validates if an IATA code exists in the database.

```go
valid, err := airportdata.ValidateIataCode("SIN") // true, nil
valid, err = airportdata.ValidateIataCode("XYZ")  // false, nil
```

#### `ValidateIcaoCode(code string) (bool, error)`

Validates if an ICAO code exists in the database.

```go
valid, err := airportdata.ValidateIcaoCode("WSSS") // true, nil
```

#### `GetAirportCount(filter *FindAirportsFilter) (int, error)`

Gets the count of airports matching the given filters.

```go
// Get total airport count
total, err := airportdata.GetAirportCount(nil)

// Get count of large airports in the US
count, err := airportdata.GetAirportCount(&airportdata.FindAirportsFilter{
    CountryCode: "US",
    Type:        "large_airport",
})
```

#### `IsAirportOperational(code string) (bool, error)`

Checks if an airport has scheduled commercial service.

```go
operational, err := airportdata.IsAirportOperational("SIN") // true, nil
```

### LLM Tools

#### `AirportTools() []ToolDefinition` and `ExecuteTool(name string, args map[string]any) (any, error)`

`AirportTools` returns a JSON Schema definition for every query function, with the names and schemas
of [airport-data-js/tools](https://github.com/aashishvanand/airport-data-js). `ExecuteTool` checks a
model's arguments against the schema and calls the function.

```go
for _, tool := range airportdata.AirportTools() {
    schema, _ := json.Marshal(tool.Parameters)
    // Register tool.Name, tool.Description and schema with your LLM SDK.
}

// When the model calls a tool:
result, err := airportdata.ExecuteTool("search", map[string]any{"query": "New York", "limit": 3})
if err != nil {
    // Send err.Error() back to the model, e.g.
    // "invalid arguments for search: limit must be an integer"
}
output, _ := json.Marshal(result)
```

Unknown tool names and arguments that are undeclared, missing or out of range return
`ErrInvalidInput`.

## Error Handling

All functions return an error as the last return value. Use `errors.Is` to tell the kinds apart:

- `ErrInvalidInput`: an argument has the wrong format or is out of range.
- `ErrNotFound`: the arguments are fine, but no airport matches.

```go
airports, err := airportdata.GetAirportByIata("XYZ")
switch {
case errors.Is(err, airportdata.ErrNotFound):
    fmt.Println(err) // "no data found for IATA code: XYZ"
case errors.Is(err, airportdata.ErrInvalidInput):
    fmt.Println(err) // e.g. for "EGLL", which is an ICAO code
}
```

List lookups such as `FindAirports`, `Search` and `GetAirportsByCity` return an empty slice when
nothing matches.

## Smaller Binaries

The full dataset adds about 0.9 MB to a binary. For less, build with the `airportdata_lite` tag:

```bash
go build -tags airportdata_lite ./...
```

This embeds about 0.35 MB: only airports with an IATA code, coordinates rounded to 4 decimals, and
no URL fields (`GetAirportLinks` returns empty links).

## Data Source

The dataset is maintained in [airport-data-js](https://github.com/aashishvanand/airport-data-js) and
copied here. It is based on [OurAirports](https://ourairports.com/data/), with IATA city codes and
manual corrections added.

## Related Libraries

- [airport-data-js](https://github.com/aashishvanand/airport-data-js) - JavaScript/Node.js
- [airport-data-swift](https://github.com/aashishvanand/airport-data-swift) - Swift
- [airport-data-dart](https://github.com/aashishvanand/airport-data-dart) - Dart/Flutter
- [airport-data-kotlin](https://github.com/aashishvanand/airport-data-kotlin) - Kotlin
- [airport-data-rust](https://github.com/aashishvanand/airport-data-rust) - Rust
- [airports-py](https://github.com/aashishvanand/airports-py) - Python

## License

This project is licensed under the Creative Commons Attribution 4.0 International (CC BY 4.0) - see the [LICENSE](LICENSE) file for details.

## Contributing

Contributions, issues, and feature requests are welcome! Feel free to check the [issues page](https://github.com/aashishvanand/airport-data-go/issues).
