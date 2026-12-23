// Package airportdata provides a comprehensive airport database with worldwide coverage.
// It supports search by IATA/ICAO codes, geographic proximity, filtering by country/continent/type,
// statistical analysis, bulk operations, and validation utilities.
//
// The airport data is embedded in the binary at compile time, so no external files are needed at runtime.
package airportdata

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

// Airport represents a single airport entry with all available metadata.
type Airport struct {
	IATA string `json:"iata"`
	ICAO string `json:"icao"`
	// FAACode is the FAA location identifier for US airports whose FAA code is not a
	// 4-character ICAO code (e.g. "80F"). Empty otherwise.
	FAACode  string `json:"faa_code,omitempty"`
	Timezone string `json:"time"`
	// UTC is the UTC offset in hours, captured in July. It ignores daylight saving time,
	// so it is wrong for about half the year in many zones.
	//
	// Deprecated: Use GetUtcOffset or GetLocalTime.
	UTC         float64 `json:"utc"`
	CountryCode string  `json:"country_code"`
	Continent   string  `json:"continent"`
	Name        string  `json:"airport"`
	// City is the city or municipality served (e.g. "New York"). Empty when unknown.
	City string `json:"city"`
	// CityCode is the IATA city/metro area code (e.g. "NYC" for JFK, LGA and EWR).
	// Equals the airport's own IATA code for single-airport cities. Empty when unknown.
	CityCode  string  `json:"city_code"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	// ElevationFt is the elevation in feet, nil when unknown (0 is a real elevation).
	// The value is shared by all copies of the airport: do not write through the pointer.
	ElevationFt *int `json:"elevation_ft"`
	// Type is large_airport, medium_airport, small_airport, heliport, seaplane_base or closed.
	Type             string `json:"type"`
	ScheduledService string `json:"scheduled_service"`
	Wikipedia        string `json:"wikipedia"`
	Website          string `json:"website"`
	// RunwayLength is the length of the longest runway in feet, nil when unknown.
	// The value is shared by all copies of the airport: do not write through the pointer.
	RunwayLength     *int   `json:"runway_length"`
	Flightradar24URL string `json:"flightradar24_url"`
	RadarboxURL      string `json:"radarbox_url"`
	FlightawareURL   string `json:"flightaware_url"`
}

// valueOr0 is for ranking and minimums, where unknown counts as 0.
func valueOr0(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

// NearbyAirport is an Airport with an additional Distance field (in km).
type NearbyAirport struct {
	Airport
	Distance float64 `json:"distance"`
}

// AirportLinks contains external links for an airport.
type AirportLinks struct {
	Website       string `json:"website,omitempty"`
	Wikipedia     string `json:"wikipedia,omitempty"`
	Flightradar24 string `json:"flightradar24,omitempty"`
	Radarbox      string `json:"radarbox,omitempty"`
	Flightaware   string `json:"flightaware,omitempty"`
}

// AirportStats contains statistics about airports in a country.
// The averages leave out airports whose runway length or elevation is unknown.
type AirportStats struct {
	Total                int            `json:"total"`
	ByType               map[string]int `json:"byType"`
	WithScheduledService int            `json:"withScheduledService"`
	AverageRunwayLength  float64        `json:"averageRunwayLength"`
	AverageElevation     float64        `json:"averageElevation"`
	Timezones            []string       `json:"timezones"`
}

// ContinentStats contains statistics about airports on a continent.
// The averages leave out airports whose runway length or elevation is unknown.
type ContinentStats struct {
	Total                int            `json:"total"`
	ByType               map[string]int `json:"byType"`
	ByCountry            map[string]int `json:"byCountry"`
	WithScheduledService int            `json:"withScheduledService"`
	AverageRunwayLength  float64        `json:"averageRunwayLength"`
	AverageElevation     float64        `json:"averageElevation"`
	Timezones            []string       `json:"timezones"`
}

// DistanceMatrixAirport holds basic info for a distance matrix entry.
type DistanceMatrixAirport struct {
	Code string `json:"code"`
	Name string `json:"name"`
	IATA string `json:"iata"`
	ICAO string `json:"icao"`
}

// DistanceMatrix contains the result of a distance matrix calculation.
type DistanceMatrix struct {
	Airports  []DistanceMatrixAirport       `json:"airports"`
	Distances map[string]map[string]float64 `json:"distances"`
}

var (
	airports     []Airport
	iataIndex    map[string][]int
	icaoIndex    map[string][]int
	countryIndex map[string][]int
	continentIdx map[string][]int
	timezoneIdx  map[string][]int
	typeIndex    map[string][]int
	loadOnce     sync.Once
	loadErr      error
)

func ensureLoaded() error {
	loadOnce.Do(func() {
		var err error
		airports, err = decodeDataset(airportsPayload)
		if err != nil {
			loadErr = fmt.Errorf("failed to read embedded airports data: %w", err)
			return
		}

		// Build indexes
		iataIndex = make(map[string][]int)
		icaoIndex = make(map[string][]int)
		countryIndex = make(map[string][]int)
		continentIdx = make(map[string][]int)
		timezoneIdx = make(map[string][]int)
		typeIndex = make(map[string][]int)

		for i, a := range airports {
			if a.IATA != "" {
				key := strings.ToUpper(a.IATA)
				iataIndex[key] = append(iataIndex[key], i)
			}
			if a.ICAO != "" {
				key := strings.ToUpper(a.ICAO)
				icaoIndex[key] = append(icaoIndex[key], i)
			}
			if a.CountryCode != "" {
				key := strings.ToUpper(a.CountryCode)
				countryIndex[key] = append(countryIndex[key], i)
			}
			if a.Continent != "" {
				key := strings.ToUpper(a.Continent)
				continentIdx[key] = append(continentIdx[key], i)
			}
			if a.Timezone != "" {
				// Keyed by current name, so Europe/Kiev and Europe/Kyiv find the same airports.
				key := tzKey(a.Timezone)
				timezoneIdx[key] = append(timezoneIdx[key], i)
			}
			if a.Type != "" {
				key := strings.ToLower(a.Type)
				typeIndex[key] = append(typeIndex[key], i)
			}
		}
	})
	return loadErr
}

// airportsAt copies the airports at the given indices.
func airportsAt(indices []int) []Airport {
	result := make([]Airport, len(indices))
	for i, idx := range indices {
		result[i] = airports[idx]
	}
	return result
}

// ---------------------------------------------------------------------------
// Core Search Functions
// ---------------------------------------------------------------------------

// GetAirportByIata finds airports by their 3-letter IATA code.
// Returns ErrInvalidInput for a malformed code and ErrNotFound for an unknown one.
func GetAirportByIata(iataCode string) ([]Airport, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	code := normalizeCode(iataCode)
	if !iataRegexp.MatchString(code) {
		return nil, invalidf("invalid IATA code format: provide a 3-letter code, e.g. \"LHR\"")
	}
	indices, ok := iataIndex[code]
	if !ok || len(indices) == 0 {
		return nil, notFoundf("no data found for IATA code: %s", iataCode)
	}
	return airportsAt(indices), nil
}

// GetAirportByIcao finds airports by their 4-character ICAO code.
// Returns ErrInvalidInput for a malformed code and ErrNotFound for an unknown one.
func GetAirportByIcao(icaoCode string) ([]Airport, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	code := normalizeCode(icaoCode)
	if !icaoRegexp.MatchString(code) {
		return nil, invalidf("invalid ICAO code format: provide a 4-character code, e.g. \"EGLL\"")
	}
	indices, ok := icaoIndex[code]
	if !ok || len(indices) == 0 {
		return nil, notFoundf("no data found for ICAO code: %s", icaoCode)
	}
	return airportsAt(indices), nil
}

// SearchByName searches for airports by name. Matching is partial and case- and
// accent-insensitive ("Zurich" matches "Zürich"); the query needs at least 2 letters or
// digits and at most 100 characters. For city-aware, ranked results use Search.
func SearchByName(query string) ([]Airport, error) {
	if err := ensureSearchIndex(); err != nil {
		return nil, err
	}
	if err := checkQuery(query); err != nil {
		return nil, err
	}
	q := normalizeText(query)
	result := []Airport{}
	for i, a := range airports {
		if strings.Contains(searchKeys[i].name, q) {
			result = append(result, a)
		}
	}
	return result, nil
}

// ---------------------------------------------------------------------------
// Geographic Functions
// ---------------------------------------------------------------------------

// FindNearbyAirports finds airports within a specified radius (km) of given coordinates,
// nearest first. Each result carries its Distance in km. Returns ErrInvalidInput for
// coordinates out of range or a radius that is not a positive number.
func FindNearbyAirports(lat, lon, radiusKm float64) ([]NearbyAirport, error) {
	return FindNearbyAirportsWithLimit(lat, lon, radiusKm, 0)
}

// FindNearbyAirportsWithLimit is FindNearbyAirports returning at most limit airports
// (the nearest ones). A limit of 0 means no limit.
func FindNearbyAirportsWithLimit(lat, lon, radiusKm float64, limit int) ([]NearbyAirport, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	if err := checkCoordinates(lat, lon); err != nil {
		return nil, err
	}
	if !(radiusKm > 0) || math.IsInf(radiusKm, 1) {
		return nil, invalidf("invalid radius: must be a positive number of kilometers")
	}
	if limit < 0 {
		return nil, invalidf("invalid limit: must be a positive integer")
	}
	// Sorted and cut on the exact distance; only the returned value is rounded, so two
	// airports that round to the same value still come back nearest first.
	matches := airportsWithin(lat, lon, radiusKm)
	if limit > 0 && len(matches) > limit {
		matches = matches[:limit]
	}
	result := make([]NearbyAirport, len(matches))
	for i, m := range matches {
		result[i] = NearbyAirport{Airport: airports[m.index], Distance: roundKm(m.distance)}
	}
	return result, nil
}

// CalculateDistance calculates the great-circle distance in km between two airports.
// Accepts IATA or ICAO codes.
func CalculateDistance(code1, code2 string) (float64, error) {
	if err := ensureLoaded(); err != nil {
		return 0, err
	}
	a1, err := resolveAirport(code1)
	if err != nil {
		return 0, err
	}
	a2, err := resolveAirport(code2)
	if err != nil {
		return 0, err
	}
	return haversineDistance(a1.Latitude, a1.Longitude, a2.Latitude, a2.Longitude), nil
}

// FindNearestAirport finds the single nearest airport to given coordinates,
// optionally applying filters. Returns NearbyAirport with distance in km, ErrInvalidInput
// for coordinates out of range and ErrNotFound when no airport matches the filter.
func FindNearestAirport(lat, lon float64, filter *FindAirportsFilter) (*NearbyAirport, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	if err := checkCoordinates(lat, lon); err != nil {
		return nil, err
	}
	if filter == nil {
		filter = &FindAirportsFilter{}
	}
	matches, err := filter.compile()
	if err != nil {
		return nil, err
	}
	nearest, ok := nearestAirport(lat, lon, matches)
	if !ok {
		return nil, notFoundf("no airport found matching the given criteria")
	}
	return &NearbyAirport{Airport: airports[nearest.index], Distance: roundKm(nearest.distance)}, nil
}

// ---------------------------------------------------------------------------
// Filtering Functions
// ---------------------------------------------------------------------------

// GetAirportByCountryCode finds all airports in a specific country.
func GetAirportByCountryCode(countryCode string) ([]Airport, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	code, err := twoLetterCode("country", countryCode)
	if err != nil {
		return nil, err
	}
	indices, ok := countryIndex[code]
	if !ok || len(indices) == 0 {
		return nil, notFoundf("no airports found for country code: %s", countryCode)
	}
	return airportsAt(indices), nil
}

// GetAirportByContinent finds all airports on a specific continent.
// Continent codes: AS, EU, NA, SA, AF, OC, AN.
func GetAirportByContinent(continentCode string) ([]Airport, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	code, err := twoLetterCode("continent", continentCode)
	if err != nil {
		return nil, err
	}
	indices, ok := continentIdx[code]
	if !ok || len(indices) == 0 {
		return nil, notFoundf("no airports found for continent code: %s", continentCode)
	}
	return airportsAt(indices), nil
}

// GetAirportsByType finds airports by their type.
// Valid types: large_airport, medium_airport, small_airport, heliport, seaplane_base, closed.
// The special type "airport" matches large_airport, medium_airport, and small_airport.
// Returns an empty slice for an unknown type and ErrInvalidInput for an empty one.
func GetAirportsByType(airportType string) ([]Airport, error) {
	return GetAirportsByTypeWithLimit(airportType, 0)
}

// GetAirportsByTypeWithLimit is GetAirportsByType returning at most limit airports.
// A limit of 0 means no limit.
func GetAirportsByTypeWithLimit(airportType string, limit int) ([]Airport, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	if limit < 0 {
		return nil, invalidf("invalid limit: must be a positive integer")
	}
	t := strings.ToLower(strings.TrimSpace(airportType))
	if t == "" {
		return nil, invalidf("airport type must be a non-empty string")
	}

	result := []Airport{}
	keys := []string{t}
	if t == "airport" {
		keys = []string{"large_airport", "medium_airport", "small_airport"}
	}
	for _, key := range keys {
		for _, idx := range typeIndex[key] {
			if limit > 0 && len(result) >= limit {
				return result, nil
			}
			result = append(result, airports[idx])
		}
	}
	return result, nil
}

// GetAirportsByTimezone finds all airports within a specific timezone.
func GetAirportsByTimezone(timezone string) ([]Airport, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	tz := strings.TrimSpace(timezone)
	if tz == "" {
		return nil, invalidf("timezone must be a non-empty string")
	}
	indices, ok := timezoneIdx[tzKey(tz)]
	if !ok || len(indices) == 0 {
		return nil, notFoundf("no airports found for timezone: %s", timezone)
	}
	return airportsAt(indices), nil
}

// FindAirports finds airports matching multiple criteria. Returns an empty slice when
// nothing matches.
func FindAirports(filter FindAirportsFilter) ([]Airport, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	matches, err := filter.compile()
	if err != nil {
		return nil, err
	}
	result := []Airport{}
	for i := range airports {
		if matches(&airports[i]) {
			result = append(result, airports[i])
		}
	}
	return result, nil
}

func isScheduledService(a *Airport) bool {
	return strings.EqualFold(a.ScheduledService, "TRUE") || strings.EqualFold(a.ScheduledService, "yes")
}

// ---------------------------------------------------------------------------
// Advanced Functions
// ---------------------------------------------------------------------------

// GetAutocompleteSuggestions provides up to 10 suggestions for search interfaces.
// It matches IATA/ICAO codes (including partial ICAO codes), city names, city codes and
// airport names, ranked like Search without typo tolerance (major airports first).
// Queries shorter than 2 or longer than 100 characters return an empty slice.
func GetAutocompleteSuggestions(query string) ([]Airport, error) {
	if err := ensureSearchIndex(); err != nil {
		return nil, err
	}
	result := []Airport{}
	if n := utf8.RuneCountInString(query); n < 2 || n > 100 {
		return result, nil
	}
	for _, r := range rankedSearch(query, SearchOptions{Limit: 10, DisableFuzzy: true}) {
		result = append(result, airports[r.index])
	}
	return result, nil
}

// GetAirportLinks gets external links for an airport using IATA or ICAO code.
func GetAirportLinks(code string) (*AirportLinks, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	a, err := resolveAirport(code)
	if err != nil {
		return nil, err
	}
	links := &AirportLinks{
		Wikipedia:     a.Wikipedia,
		Flightradar24: a.Flightradar24URL,
		Radarbox:      a.RadarboxURL,
		Flightaware:   a.FlightawareURL,
	}
	if a.Website != "" {
		links.Website = a.Website
	}
	return links, nil
}

// ---------------------------------------------------------------------------
// Statistical & Analytical Functions
// ---------------------------------------------------------------------------

// GetAirportStatsByCountry gets comprehensive statistics about airports in a specific country.
func GetAirportStatsByCountry(countryCode string) (*AirportStats, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	cc, err := twoLetterCode("country", countryCode)
	if err != nil {
		return nil, err
	}
	indices, ok := countryIndex[cc]
	if !ok || len(indices) == 0 {
		return nil, notFoundf("no airports found for country code: %s", countryCode)
	}

	stats := &AirportStats{
		ByType: make(map[string]int),
	}
	tzSet := make(map[string]bool)
	var totalRunway, totalElev float64
	var runwayCount, elevCount int

	for _, idx := range indices {
		a := &airports[idx]
		stats.Total++
		stats.ByType[a.Type]++
		if isScheduledService(a) {
			stats.WithScheduledService++
		}
		if a.RunwayLength != nil {
			totalRunway += float64(*a.RunwayLength)
			runwayCount++
		}
		if a.ElevationFt != nil {
			totalElev += float64(*a.ElevationFt)
			elevCount++
		}
		if a.Timezone != "" {
			tzSet[a.Timezone] = true
		}
	}

	if runwayCount > 0 {
		stats.AverageRunwayLength = math.Round(totalRunway / float64(runwayCount))
	}
	if elevCount > 0 {
		stats.AverageElevation = math.Round(totalElev / float64(elevCount))
	}

	for tz := range tzSet {
		stats.Timezones = append(stats.Timezones, tz)
	}
	sort.Strings(stats.Timezones)

	return stats, nil
}

// GetAirportStatsByContinent gets comprehensive statistics about airports on a specific continent.
func GetAirportStatsByContinent(continentCode string) (*ContinentStats, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	cc, err := twoLetterCode("continent", continentCode)
	if err != nil {
		return nil, err
	}
	indices, ok := continentIdx[cc]
	if !ok || len(indices) == 0 {
		return nil, notFoundf("no airports found for continent code: %s", continentCode)
	}

	stats := &ContinentStats{
		ByType:    make(map[string]int),
		ByCountry: make(map[string]int),
	}
	tzSet := make(map[string]bool)
	var totalRunway, totalElev float64
	var runwayCount, elevCount int

	for _, idx := range indices {
		a := &airports[idx]
		stats.Total++
		stats.ByType[a.Type]++
		stats.ByCountry[a.CountryCode]++
		if isScheduledService(a) {
			stats.WithScheduledService++
		}
		if a.RunwayLength != nil {
			totalRunway += float64(*a.RunwayLength)
			runwayCount++
		}
		if a.ElevationFt != nil {
			totalElev += float64(*a.ElevationFt)
			elevCount++
		}
		if a.Timezone != "" {
			tzSet[a.Timezone] = true
		}
	}

	if runwayCount > 0 {
		stats.AverageRunwayLength = math.Round(totalRunway / float64(runwayCount))
	}
	if elevCount > 0 {
		stats.AverageElevation = math.Round(totalElev / float64(elevCount))
	}

	for tz := range tzSet {
		stats.Timezones = append(stats.Timezones, tz)
	}
	sort.Strings(stats.Timezones)

	return stats, nil
}

// GetLargestAirportsByContinent gets the largest airports on a continent sorted by
// runway length or elevation. The sortBy parameter can be "runway" (also the default for
// an empty string) or "elevation"; airports where it is unknown rank as 0.
// The limit must be between 1 and 1000; 0 means 10. Other values are ErrInvalidInput.
func GetLargestAirportsByContinent(continentCode string, limit int, sortBy string) ([]Airport, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	if limit == 0 {
		limit = 10
	}
	if limit < 1 || limit > 1000 {
		return nil, invalidf("invalid limit: must be between 1 and 1000")
	}
	var rank func(*Airport) int
	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "", "runway":
		rank = func(a *Airport) int { return valueOr0(a.RunwayLength) }
	case "elevation":
		rank = func(a *Airport) int { return valueOr0(a.ElevationFt) }
	default:
		return nil, invalidf("invalid sortBy: must be \"runway\" or \"elevation\"")
	}

	cc, err := twoLetterCode("continent", continentCode)
	if err != nil {
		return nil, err
	}
	indices, ok := continentIdx[cc]
	if !ok || len(indices) == 0 {
		return nil, notFoundf("no airports found for continent code: %s", continentCode)
	}

	result := airportsAt(indices)

	sort.SliceStable(result, func(i, j int) bool {
		return rank(&result[i]) > rank(&result[j])
	})

	if limit > len(result) {
		limit = len(result)
	}
	return result[:limit], nil
}

// ---------------------------------------------------------------------------
// Bulk Operations
// ---------------------------------------------------------------------------

// GetMultipleAirports fetches multiple airports by their IATA or ICAO codes.
// Returns nil in the result slice for codes that are not found. Accepts at most 500 codes.
func GetMultipleAirports(codes []string) ([]*Airport, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	if len(codes) > 500 {
		return nil, invalidf("too many codes: at most 500 are allowed")
	}
	result := make([]*Airport, len(codes))
	for i, code := range codes {
		a, err := resolveAirport(code)
		if err != nil {
			result[i] = nil
		} else {
			cp := *a
			result[i] = &cp
		}
	}
	return result, nil
}

// CalculateDistanceMatrix calculates distances between all pairs of airports in a list.
// Takes 2 to 100 codes. Returns ErrInvalidInput for any other number of codes or a
// malformed code, and ErrNotFound if a code matches no airport.
func CalculateDistanceMatrix(codes []string) (*DistanceMatrix, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	if len(codes) < 2 {
		return nil, invalidf("at least 2 airport codes are required for a distance matrix")
	}
	if len(codes) > 100 {
		return nil, invalidf("too many codes for a distance matrix: at most 100 are allowed")
	}

	resolvedAirports := make([]Airport, len(codes))
	matrixAirports := make([]DistanceMatrixAirport, len(codes))
	resolvedCodes := make([]string, len(codes))

	for i, code := range codes {
		a, err := resolveAirport(code)
		if err != nil {
			return nil, err
		}
		resolvedAirports[i] = *a
		resolvedCodes[i] = normalizeCode(code)
		matrixAirports[i] = DistanceMatrixAirport{
			Code: resolvedCodes[i],
			Name: a.Name,
			IATA: a.IATA,
			ICAO: a.ICAO,
		}
	}

	distances := make(map[string]map[string]float64)
	for i, c1 := range resolvedCodes {
		distances[c1] = make(map[string]float64)
		for j, c2 := range resolvedCodes {
			if i == j {
				distances[c1][c2] = 0
			} else {
				d := haversineDistance(
					resolvedAirports[i].Latitude, resolvedAirports[i].Longitude,
					resolvedAirports[j].Latitude, resolvedAirports[j].Longitude,
				)
				distances[c1][c2] = math.Round(d)
			}
		}
	}

	return &DistanceMatrix{
		Airports:  matrixAirports,
		Distances: distances,
	}, nil
}

// ---------------------------------------------------------------------------
// Validation & Utilities
// ---------------------------------------------------------------------------

var (
	iataRegexp = regexp.MustCompile(`^[A-Z]{3}$`)
	icaoRegexp = regexp.MustCompile(`^[A-Z0-9]{4}$`)
	twoLetters = regexp.MustCompile(`^[A-Z]{2}$`)
)

// normalizeCode trims and uppercases a code, since the dataset stores codes in uppercase.
func normalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// twoLetterCode normalizes and checks a country or continent code.
func twoLetterCode(kind, value string) (string, error) {
	code := normalizeCode(value)
	if !twoLetters.MatchString(code) {
		return "", invalidf("invalid %s code format: provide a 2-letter code", kind)
	}
	return code, nil
}

// checkQuery checks the text of a name search.
func checkQuery(query string) error {
	if utf8.RuneCountInString(query) > 100 {
		return invalidf("search query must not exceed 100 characters")
	}
	if len(normalizeText(query)) < 2 {
		return invalidf("search query must contain at least 2 Latin letters or digits")
	}
	return nil
}

// ValidateIataCode validates if an IATA code exists in the database.
// The code is case-insensitive; returns false for anything that is not 3 letters.
func ValidateIataCode(code string) (bool, error) {
	if err := ensureLoaded(); err != nil {
		return false, err
	}
	c := normalizeCode(code)
	if !iataRegexp.MatchString(c) {
		return false, nil
	}
	_, ok := iataIndex[c]
	return ok, nil
}

// ValidateIcaoCode validates if an ICAO code exists in the database.
// The code is case-insensitive; returns false for anything that is not 4 letters/digits.
func ValidateIcaoCode(code string) (bool, error) {
	if err := ensureLoaded(); err != nil {
		return false, err
	}
	c := normalizeCode(code)
	if !icaoRegexp.MatchString(c) {
		return false, nil
	}
	_, ok := icaoIndex[c]
	return ok, nil
}

// GetAirportCount gets the count of airports matching the given filters.
// Pass nil or zero-value filter to get the total count.
func GetAirportCount(filter *FindAirportsFilter) (int, error) {
	if err := ensureLoaded(); err != nil {
		return 0, err
	}
	if filter == nil {
		return len(airports), nil
	}
	matches, err := filter.compile()
	if err != nil {
		return 0, err
	}
	count := 0
	for i := range airports {
		if matches(&airports[i]) {
			count++
		}
	}
	return count, nil
}

// IsAirportOperational checks if an airport has scheduled commercial service.
// Accepts IATA or ICAO codes.
func IsAirportOperational(code string) (bool, error) {
	if err := ensureLoaded(); err != nil {
		return false, err
	}
	a, err := resolveAirport(code)
	if err != nil {
		return false, err
	}
	return isScheduledService(a), nil
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// resolveAirport looks up an airport by IATA or ICAO code. It returns ErrInvalidInput for
// a code that has neither format and ErrNotFound for an unknown one.
func resolveAirport(code string) (*Airport, error) {
	c := normalizeCode(code)
	if !iataRegexp.MatchString(c) && !icaoRegexp.MatchString(c) {
		return nil, invalidf("invalid airport code: %.64q: provide a 3-letter IATA or 4-character ICAO code", code)
	}

	// Try IATA first
	if indices, ok := iataIndex[c]; ok && len(indices) > 0 {
		return &airports[indices[0]], nil
	}
	// Try ICAO
	if indices, ok := icaoIndex[c]; ok && len(indices) > 0 {
		return &airports[indices[0]], nil
	}
	return nil, notFoundf("no airport found for code: %s", code)
}
