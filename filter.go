package airportdata

import (
	"strings"
)

// FindAirportsFilter defines criteria for advanced airport filtering, combined with AND.
// Empty (zero-value) fields are ignored. Code fields are case-insensitive.
type FindAirportsFilter struct {
	CountryCode         string
	Continent           string
	Type                string
	HasScheduledService *bool
	// MinRunwayFt leaves out airports with a shorter or unknown longest runway.
	MinRunwayFt int
	// City matches the city name exactly (use GetAirportsByCity for a fuzzy match).
	City string
	// CityCode matches the IATA city/metro code (e.g. "NYC").
	CityCode string
	// FAACode matches the FAA location identifier (e.g. "80F").
	FAACode string
	// IATA matches the 3-letter IATA code.
	IATA string
	// ICAO matches the 4-character ICAO code.
	ICAO string
	// Timezone matches the IANA time zone. Retired spellings such as "Europe/Kiev" work.
	Timezone string
	// Name matches the airport name exactly (use SearchByName or Search otherwise).
	Name string
	// ScheduledService is HasScheduledService as text: "TRUE" or "FALSE" ("yes" and "no"
	// also work, in any case). Anything else is an error.
	ScheduledService string
	// ElevationFt matches this exact elevation. It never matches an unknown elevation.
	ElevationFt *int
	// RunwayLength matches this exact runway length. It never matches an unknown length.
	RunwayLength *int
	// The URL fields match the whole URL exactly.
	Wikipedia        string
	Website          string
	Flightradar24URL string
	RadarboxURL      string
	FlightawareURL   string
}

func isAirportType(t string) bool {
	return t == "large_airport" || t == "medium_airport" || t == "small_airport"
}

// compile checks the filter and returns a function that reports whether an airport matches.
func (f *FindAirportsFilter) compile() (func(*Airport) bool, error) {
	var checks []func(*Airport) bool

	// The dataset stores codes in uppercase, types in lowercase and current zone names.
	upper := func(want string, field func(*Airport) string) {
		if want != "" {
			want = strings.ToUpper(strings.TrimSpace(want))
			checks = append(checks, func(a *Airport) bool { return field(a) == want })
		}
	}
	exact := func(want string, field func(*Airport) string) {
		if want != "" {
			checks = append(checks, func(a *Airport) bool { return field(a) == want })
		}
	}
	number := func(want *int, field func(*Airport) *int) {
		if want != nil {
			n := *want
			checks = append(checks, func(a *Airport) bool { v := field(a); return v != nil && *v == n })
		}
	}
	scheduled := func(want bool) {
		checks = append(checks, func(a *Airport) bool { return isScheduledService(a) == want })
	}

	upper(f.IATA, func(a *Airport) string { return a.IATA })
	upper(f.ICAO, func(a *Airport) string { return a.ICAO })
	upper(f.FAACode, func(a *Airport) string { return a.FAACode })
	upper(f.CountryCode, func(a *Airport) string { return a.CountryCode })
	upper(f.Continent, func(a *Airport) string { return a.Continent })
	upper(f.CityCode, func(a *Airport) string { return a.CityCode })
	exact(f.City, func(a *Airport) string { return a.City })
	exact(f.Name, func(a *Airport) string { return a.Name })
	exact(f.Wikipedia, func(a *Airport) string { return a.Wikipedia })
	exact(f.Website, func(a *Airport) string { return a.Website })
	exact(f.Flightradar24URL, func(a *Airport) string { return a.Flightradar24URL })
	exact(f.RadarboxURL, func(a *Airport) string { return a.RadarboxURL })
	exact(f.FlightawareURL, func(a *Airport) string { return a.FlightawareURL })
	number(f.ElevationFt, func(a *Airport) *int { return a.ElevationFt })
	number(f.RunwayLength, func(a *Airport) *int { return a.RunwayLength })

	if f.Type != "" {
		t := strings.ToLower(strings.TrimSpace(f.Type))
		if t == "airport" {
			checks = append(checks, func(a *Airport) bool { return isAirportType(a.Type) })
		} else {
			checks = append(checks, func(a *Airport) bool { return a.Type == t })
		}
	}
	if f.Timezone != "" {
		zone := tzKey(strings.TrimSpace(f.Timezone))
		checks = append(checks, func(a *Airport) bool { return tzKey(a.Timezone) == zone })
	}
	if f.HasScheduledService != nil {
		scheduled(*f.HasScheduledService)
	}
	if f.ScheduledService != "" {
		switch strings.ToLower(strings.TrimSpace(f.ScheduledService)) {
		case "true", "yes":
			scheduled(true)
		case "false", "no":
			scheduled(false)
		default:
			return nil, invalidf("invalid scheduled service filter: expected \"TRUE\" or \"FALSE\"")
		}
	}
	if f.MinRunwayFt > 0 {
		shortest := f.MinRunwayFt
		checks = append(checks, func(a *Airport) bool { return valueOr0(a.RunwayLength) >= shortest })
	}

	return func(a *Airport) bool {
		for _, check := range checks {
			if !check(a) {
				return false
			}
		}
		return true
	}, nil
}
