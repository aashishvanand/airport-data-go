//go:build !airportdata_lite

package airportdata

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // zones for test machines without a zoneinfo database
)

func sourceAirports(t *testing.T) []Airport {
	t.Helper()
	data, err := os.ReadFile("data/airports.json")
	if err != nil {
		t.Fatal(err)
	}
	var source []Airport
	if err := json.Unmarshal(data, &source); err != nil {
		t.Fatal(err)
	}
	return source
}

func TestEmbeddedDatasetIsCurrent(t *testing.T) {
	source := sourceAirports(t)
	embedded, err := decodeDataset(airportsPayload)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(embedded, source) {
		t.Fatal("the embedded dataset differs from data/airports.json: run go generate ./...")
	}

	payload, err := os.ReadFile("data/airports.lite.columns.gz")
	if err != nil {
		t.Fatal(err)
	}
	lite, err := decodeDataset(payload)
	if err != nil {
		t.Fatal(err)
	}
	round4 := func(f float64) float64 { return math.Round(f*1e4) / 1e4 }
	var want []Airport
	for _, a := range source {
		if a.IATA == "" {
			continue
		}
		a.Latitude, a.Longitude = round4(a.Latitude), round4(a.Longitude)
		a.Wikipedia, a.Website, a.Flightradar24URL, a.RadarboxURL, a.FlightawareURL = "", "", "", "", ""
		want = append(want, a)
	}
	if !reflect.DeepEqual(lite, want) {
		t.Fatal("the lite dataset differs from data/airports.json: run go generate ./...")
	}
}

func TestDecodeDatasetErrors(t *testing.T) {
	if _, err := decodeDataset([]byte("not gzip")); err == nil {
		t.Error("a payload that is not gzip should fail")
	}
	if _, err := decodeDataset(airportsPayload[:len(airportsPayload)/2]); err == nil {
		t.Error("a truncated payload should fail")
	}
}

// knownProblems are bad values that came with the data from airport-data-js. Fix them
// there, not in our copy, and remove the entry after the sync.
var knownProblems = map[string]bool{
	`CYR6: bad iata "YR6"`: true,
}

// TestDatasetIsValid has the checks of airport-data-js scripts/check_duplicates.ts.
func TestDatasetIsValid(t *testing.T) {
	var (
		iata      = regexp.MustCompile(`^([A-Z]{3})?$`)
		icao      = regexp.MustCompile(`^([A-Z0-9]{4})?$`)
		faa       = regexp.MustCompile(`^([A-Z0-9]{3})?$`)
		country   = regexp.MustCompile(`^[A-Z]{2}$`)
		continent = regexp.MustCompile(`^(AF|AN|AS|EU|NA|OC|SA)$`)
		kind      = regexp.MustCompile(`^(large_airport|medium_airport|small_airport|heliport|seaplane_base|closed)$`)
		url       = regexp.MustCompile(`^(https?://\S+)?$`)
	)
	problems := 0
	report := func(a Airport, format string, args ...any) {
		problem := fmt.Sprintf(format, args...)
		if knownProblems[a.ICAO+": "+problem] {
			return
		}
		if problems++; problems <= 50 {
			t.Errorf("%s/%s %s: %s", a.IATA, a.ICAO, a.Name, problem)
		}
	}
	seen := map[string]string{}
	unique := func(a Airport, field, value string) {
		key := field + " " + value
		if other, ok := seen[key]; ok {
			report(a, "same %s (%s) as %s", field, value, other)
		}
		seen[key] = a.Name
	}
	zones := map[string]bool{}
	for _, a := range sourceAirports(t) {
		if a.IATA != "" {
			unique(a, "IATA code", a.IATA)
		}
		if a.ICAO != "" {
			unique(a, "ICAO code", a.ICAO)
		}
		unique(a, "position", fmt.Sprint(a.Latitude, ",", a.Longitude))

		for _, c := range []struct {
			field, value string
			pattern      *regexp.Regexp
		}{
			{"iata", a.IATA, iata}, {"icao", a.ICAO, icao}, {"faa_code", a.FAACode, faa}, {"city_code", a.CityCode, iata},
			{"country_code", a.CountryCode, country}, {"continent", a.Continent, continent}, {"type", a.Type, kind},
			{"website", a.Website, url}, {"wikipedia", a.Wikipedia, url},
		} {
			if !c.pattern.MatchString(c.value) {
				report(a, "bad %s %q", c.field, c.value)
			}
		}
		if strings.TrimSpace(a.Name) == "" {
			report(a, "no name")
		}
		if a.ScheduledService != "TRUE" && a.ScheduledService != "FALSE" {
			report(a, "bad scheduled_service %q", a.ScheduledService)
		}
		if err := checkCoordinates(a.Latitude, a.Longitude); err != nil {
			report(a, "%v", err)
		}
		// From the Dead Sea to Daocheng Yading, the highest airport.
		if e := a.ElevationFt; e != nil && (*e < -1500 || *e > 14600) {
			report(a, "impossible elevation %d ft", *e)
		}
		// The longest paved runways are 16,404 ft; only heliports have less than 300 ft.
		if r := a.RunwayLength; r != nil && (*r <= 0 || *r > 16500 || *r < 300 && a.Type != "heliport") {
			report(a, "impossible runway length %d ft", *r)
		}
		if a.CountryCode == "NL" && a.ICAO != "" && !strings.HasPrefix(a.ICAO, "EH") {
			report(a, "Dutch airport with a foreign ICAO code")
		}
		if current, retired := tzRenames[a.Timezone]; retired {
			report(a, "retired time zone %s, use %s", a.Timezone, current)
		}
		valid, known := zones[a.Timezone]
		if !known {
			for _, name := range zoneCandidates(a.Timezone) {
				if _, err := time.LoadLocation(name); a.Timezone != "" && err == nil {
					valid = true
					break
				}
			}
			zones[a.Timezone] = valid
		}
		if !valid {
			report(a, "unknown time zone %q", a.Timezone)
		}
	}
	if problems > 50 {
		t.Errorf("... and %d more", problems-50)
	}
}
