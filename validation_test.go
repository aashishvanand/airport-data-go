//go:build !airportdata_lite

package airportdata

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

func TestErrorKinds(t *testing.T) {
	long := strings.Repeat("a", 101)
	manyCodes := func(n int) []string {
		codes := make([]string, n)
		for i := range codes {
			codes[i] = "SIN"
		}
		return codes
	}
	elevation := func(continent string, limit int, sortBy string) error {
		_, err := GetLargestAirportsByContinent(continent, limit, sortBy)
		return err
	}
	nearby := func(lat, lon, radius float64) error {
		_, err := FindNearbyAirports(lat, lon, radius)
		return err
	}
	nearest := func(lat, lon float64, f *FindAirportsFilter) error {
		_, err := FindNearestAirport(lat, lon, f)
		return err
	}
	second := func(_ any, err error) error { return err }

	for name, c := range map[string]struct {
		err  error
		want error
	}{
		"iata unknown":             {second(GetAirportByIata("XYZ")), ErrNotFound},
		"iata format":              {second(GetAirportByIata("EGLL")), ErrInvalidInput},
		"iata empty":               {second(GetAirportByIata("")), ErrInvalidInput},
		"icao unknown":             {second(GetAirportByIcao("XXXX")), ErrNotFound},
		"icao format":              {second(GetAirportByIcao("LHR")), ErrInvalidInput},
		"country unknown":          {second(GetAirportByCountryCode("XX")), ErrNotFound},
		"country format":           {second(GetAirportByCountryCode("USA")), ErrInvalidInput},
		"continent unknown":        {second(GetAirportByContinent("XX")), ErrNotFound},
		"continent format":         {second(GetAirportByContinent("Europe")), ErrInvalidInput},
		"country stats unknown":    {second(GetAirportStatsByCountry("XX")), ErrNotFound},
		"country stats format":     {second(GetAirportStatsByCountry("XYZ")), ErrInvalidInput},
		"continent stats unknown":  {second(GetAirportStatsByContinent("XX")), ErrNotFound},
		"continent stats format":   {second(GetAirportStatsByContinent("")), ErrInvalidInput},
		"nearby NaN":               {nearby(math.NaN(), 0, 100), ErrInvalidInput},
		"nearby latitude":          {nearby(200, 0, 100), ErrInvalidInput},
		"nearby longitude":         {nearby(0, -180.5, 100), ErrInvalidInput},
		"nearby radius negative":   {nearby(0, 0, -5), ErrInvalidInput},
		"nearby radius zero":       {nearby(0, 0, 0), ErrInvalidInput},
		"nearby radius NaN":        {nearby(0, 0, math.NaN()), ErrInvalidInput},
		"nearby radius infinite":   {nearby(0, 0, math.Inf(1)), ErrInvalidInput},
		"nearby limit":             {second(FindNearbyAirportsWithLimit(0, 0, 1, -1)), ErrInvalidInput},
		"nearest coordinates":      {nearest(999, 999, nil), ErrInvalidInput},
		"nearest NaN":              {nearest(0, math.NaN(), nil), ErrInvalidInput},
		"nearest nothing":          {nearest(0, 0, &FindAirportsFilter{CountryCode: "XX"}), ErrNotFound},
		"type empty":               {second(GetAirportsByType(" ")), ErrInvalidInput},
		"type limit":               {second(GetAirportsByTypeWithLimit("heliport", -1)), ErrInvalidInput},
		"largest sortBy":           {elevation("EU", 5, "size"), ErrInvalidInput},
		"largest limit negative":   {elevation("EU", -1, "runway"), ErrInvalidInput},
		"largest limit too high":   {elevation("EU", 1001, "runway"), ErrInvalidInput},
		"largest unknown":          {elevation("XX", 5, "runway"), ErrNotFound},
		"name too long":            {second(SearchByName(long)), ErrInvalidInput},
		"name too short":           {second(SearchByName("a")), ErrInvalidInput},
		"search too long":          {second(Search(long, nil)), ErrInvalidInput},
		"search limit":             {second(Search("london", &SearchOptions{Limit: 101})), ErrInvalidInput},
		"city too long":            {second(GetAirportsByCity(strings.Repeat("a", 150))), ErrInvalidInput},
		"city empty":               {second(GetAirportsByCity(" ")), ErrInvalidInput},
		"city code format":         {second(GetAirportsByCityCode("NY")), ErrInvalidInput},
		"timezone empty":           {second(GetAirportsByTimezone(" ")), ErrInvalidInput},
		"timezone unknown":         {second(GetAirportsByTimezone("Mars/Base")), ErrNotFound},
		"multiple too many":        {second(GetMultipleAirports(manyCodes(501))), ErrInvalidInput},
		"matrix too many":          {second(CalculateDistanceMatrix(manyCodes(101))), ErrInvalidInput},
		"matrix too few":           {second(CalculateDistanceMatrix(manyCodes(1))), ErrInvalidInput},
		"matrix unknown":           {second(CalculateDistanceMatrix([]string{"SIN", "XYZ"})), ErrNotFound},
		"distance unknown":         {second(CalculateDistance("SIN", "XYZ")), ErrNotFound},
		"distance malformed":       {second(CalculateDistance("!", "LHR")), ErrInvalidInput},
		"distance empty":           {second(CalculateDistance("LHR", "")), ErrInvalidInput},
		"links malformed":          {second(GetAirportLinks("LHRXX")), ErrInvalidInput},
		"matrix malformed":         {second(CalculateDistanceMatrix([]string{"SIN", "A1"})), ErrInvalidInput},
		"operational malformed":    {second(IsAirportOperational("INVALID")), ErrInvalidInput},
		"local time malformed":     {second(GetLocalTime("??", time.Time{})), ErrInvalidInput},
		"links unknown":            {second(GetAirportLinks("XYZ")), ErrNotFound},
		"operational unknown":      {second(IsAirportOperational("XYZ")), ErrNotFound},
		"local time unknown":       {second(GetLocalTime("XYZ", time.Time{})), ErrNotFound},
		"scheduled service filter": {second(FindAirports(FindAirportsFilter{ScheduledService: "maybe"})), ErrInvalidInput},
		"count filter":             {second(GetAirportCount(&FindAirportsFilter{ScheduledService: "maybe"})), ErrInvalidInput},
	} {
		if !errors.Is(c.err, c.want) {
			t.Errorf("%s: got %v, want %v", name, c.err, c.want)
		}
		if errors.Is(c.err, ErrNotFound) && errors.Is(c.err, ErrInvalidInput) {
			t.Errorf("%s: %v is both kinds", name, c.err)
		}
	}
}

func TestLimitsAreInclusive(t *testing.T) {
	codes := make([]string, 500)
	for i := range codes {
		codes[i] = "LHR"
	}
	if got, err := GetMultipleAirports(codes); err != nil || len(got) != 500 {
		t.Errorf("500 codes: %d, %v", len(got), err)
	}
	if _, err := CalculateDistanceMatrix(codes[:100]); err != nil {
		t.Errorf("100 codes: %v", err)
	}
	if got, err := GetLargestAirportsByContinent("EU", 1000, "runway"); err != nil || len(got) != 1000 {
		t.Errorf("limit 1000: %d, %v", len(got), err)
	}
	if got, err := GetLargestAirportsByContinent("EU", 0, ""); err != nil || len(got) != 10 {
		t.Errorf("limit 0: %d, %v", len(got), err)
	}
	if _, err := SearchByName(strings.Repeat("a", 100)); err != nil {
		t.Errorf("100 characters: %v", err)
	}
	if _, err := FindNearbyAirports(-90, 180, 1); err != nil {
		t.Errorf("corner coordinates: %v", err)
	}
}

func TestUnknownNumbersAreNil(t *testing.T) {
	total, _ := GetAirportCount(nil)
	var unknown, sea, noRunway int
	all, err := FindAirports(FindAirportsFilter{})
	if err != nil || len(all) != total {
		t.Fatalf("FindAirports = %d of %d, %v", len(all), total, err)
	}
	for _, a := range all {
		switch {
		case a.ElevationFt == nil:
			unknown++
		case *a.ElevationFt == 0:
			sea++
		}
		if a.RunwayLength == nil {
			noRunway++
		}
	}
	if unknown == 0 || sea == 0 || noRunway == 0 {
		t.Errorf("unknown elevation %d, 0 ft %d, unknown runway %d: all should occur", unknown, sea, noRunway)
	}
	zero := 0
	if got, err := FindAirports(FindAirportsFilter{ElevationFt: &zero}); err != nil || len(got) != sea {
		t.Errorf("ElevationFt 0 = %d airports, %v; want %d", len(got), err, sea)
	}
}

// The averages are those of airport-data-js for the same dataset: 0 ft counts and an
// unknown value does not.
func TestStatsAveragesMatchJS(t *testing.T) {
	for _, c := range []struct {
		country           string
		elevation, runway float64
	}{
		{"US", 1284, 5036},
		{"AE", 143, 11636},
		{"NL", 949, 5937},
		{"SG", 52, 9989},
	} {
		s, err := GetAirportStatsByCountry(c.country)
		if err != nil || s.AverageElevation != c.elevation || s.AverageRunwayLength != c.runway {
			t.Errorf("%s = %+v, %v; want elevation %v, runway %v", c.country, s, err, c.elevation, c.runway)
		}
	}
	s, err := GetAirportStatsByContinent("OC")
	if err != nil || s.AverageElevation != 679 || s.AverageRunwayLength != 4072 {
		t.Errorf("OC = %+v, %v", s, err)
	}
}

func TestNewFilters(t *testing.T) {
	lhr, err := GetAirportByIata("LHR")
	if err != nil {
		t.Fatal(err)
	}
	a := lhr[0]
	for name, f := range map[string]FindAirportsFilter{
		"iata":        {IATA: " lhr "},
		"icao":        {ICAO: "egll"},
		"name":        {Name: a.Name},
		"wikipedia":   {Wikipedia: a.Wikipedia},
		"website":     {Website: a.Website},
		"flightradar": {Flightradar24URL: a.Flightradar24URL},
		"radarbox":    {RadarboxURL: a.RadarboxURL},
		"flightaware": {FlightawareURL: a.FlightawareURL},
		"numbers":     {CityCode: "lon", ElevationFt: a.ElevationFt, RunwayLength: a.RunwayLength},
	} {
		if got, err := FindAirports(f); err != nil || len(got) != 1 || got[0].IATA != "LHR" {
			t.Errorf("%s: %d airports, %v; want LHR", name, len(got), err)
		}
	}
	if got, err := FindAirports(FindAirportsFilter{IATA: "LHR", CountryCode: "FR"}); err != nil || got == nil || len(got) != 0 {
		t.Errorf("no match = %v, %v; want an empty slice", got, err)
	}

	kyiv, err := GetAirportsByTimezone("Europe/Kyiv")
	if err != nil {
		t.Fatal(err)
	}
	for _, zone := range []string{"Europe/Kyiv", " Europe/Kiev "} {
		if n, err := GetAirportCount(&FindAirportsFilter{Timezone: zone}); err != nil || n != len(kyiv) {
			t.Errorf("Timezone %q = %d, %v; want %d", zone, n, err, len(kyiv))
		}
	}

	yes := true
	want, _ := GetAirportCount(&FindAirportsFilter{HasScheduledService: &yes})
	for _, v := range []string{"TRUE", "yes", " true "} {
		if n, err := GetAirportCount(&FindAirportsFilter{ScheduledService: v}); err != nil || n != want {
			t.Errorf("ScheduledService %q = %d, %v; want %d", v, n, err, want)
		}
	}
}
