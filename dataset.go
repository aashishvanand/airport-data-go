package airportdata

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"strconv"
	"strings"
)

//go:generate go run ./internal/gendata

// fieldSetters stores the text of one dataset value in an Airport, by column name.
var fieldSetters = map[string]func(a *Airport, value string) error{
	"iata":              func(a *Airport, v string) error { a.IATA = v; return nil },
	"icao":              func(a *Airport, v string) error { a.ICAO = v; return nil },
	"faa_code":          func(a *Airport, v string) error { a.FAACode = v; return nil },
	"time":              func(a *Airport, v string) error { a.Timezone = v; return nil },
	"utc":               func(a *Airport, v string) error { return setFloat(&a.UTC, v) },
	"country_code":      func(a *Airport, v string) error { a.CountryCode = v; return nil },
	"continent":         func(a *Airport, v string) error { a.Continent = v; return nil },
	"airport":           func(a *Airport, v string) error { a.Name = v; return nil },
	"city":              func(a *Airport, v string) error { a.City = v; return nil },
	"city_code":         func(a *Airport, v string) error { a.CityCode = v; return nil },
	"latitude":          func(a *Airport, v string) error { return setFloat(&a.Latitude, v) },
	"longitude":         func(a *Airport, v string) error { return setFloat(&a.Longitude, v) },
	"elevation_ft":      func(a *Airport, v string) error { return setOptionalInt(&a.ElevationFt, v) },
	"type":              func(a *Airport, v string) error { a.Type = v; return nil },
	"scheduled_service": func(a *Airport, v string) error { a.ScheduledService = v; return nil },
	"runway_length":     func(a *Airport, v string) error { return setOptionalInt(&a.RunwayLength, v) },
	"wikipedia":         func(a *Airport, v string) error { a.Wikipedia = v; return nil },
	"website":           func(a *Airport, v string) error { a.Website = v; return nil },
	"flightradar24_url": func(a *Airport, v string) error { a.Flightradar24URL = v; return nil },
	"radarbox_url":      func(a *Airport, v string) error { a.RadarboxURL = v; return nil },
	"flightaware_url":   func(a *Airport, v string) error { a.FlightawareURL = v; return nil },
}

func setFloat(dst *float64, value string) error {
	f, err := strconv.ParseFloat(value, 64)
	*dst = f
	return err
}

// setOptionalInt leaves dst nil for an empty value, which means unknown.
func setOptionalInt(dst **int, value string) error {
	if value == "" {
		return nil
	}
	n, err := strconv.Atoi(value)
	*dst = &n
	return err
}

// decodeDataset reads the format written by internal/gendata.
func decodeDataset(payload []byte) ([]Airport, error) {
	zr, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var b strings.Builder
	if _, err := io.Copy(&b, zr); err != nil {
		return nil, err
	}
	header, rest, _ := strings.Cut(b.String(), "\n")
	fields := strings.Split(header, "\t")
	count, err := strconv.Atoi(fields[0])
	if err != nil || count < 0 {
		return nil, fmt.Errorf("bad header %q", header)
	}
	result := make([]Airport, count)
	for _, field := range fields[1:] {
		set, ok := fieldSetters[field]
		if !ok {
			return nil, fmt.Errorf("unknown field %q", field)
		}
		for i := range result {
			// The values are substrings of the text, so they need no copies.
			value, after, found := strings.Cut(rest, "\n")
			if !found {
				return nil, fmt.Errorf("%s ends at row %d of %d", field, i, count)
			}
			if err := set(&result[i], value); err != nil {
				return nil, fmt.Errorf("row %d: %s: %w", i, field, err)
			}
			rest = after
		}
	}
	if rest != "" {
		return nil, fmt.Errorf("unexpected data after the last row")
	}
	return result, nil
}
