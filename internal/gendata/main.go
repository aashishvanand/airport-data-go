// Command gendata builds the compressed datasets that the library embeds from
// data/airports.json. Run it with "go generate ./..." after changing that file.
//
// Each output is gzipped text, stored column by column because that compresses better
// than records and needs no JSON parsing at run time: a header line with the number of
// rows and the field names, separated by tabs, then one line per value, all rows of the
// first field first. An empty line is an empty string or an unknown number.
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// record mirrors one entry of airports.json. Unknown fields and unexpected types fail
// the build of the dataset, so an upstream change is noticed here and not by users.
type record struct {
	IATA             string  `json:"iata"`
	ICAO             string  `json:"icao"`
	FAACode          string  `json:"faa_code"`
	Time             string  `json:"time"`
	UTC              float64 `json:"utc"`
	CountryCode      string  `json:"country_code"`
	Continent        string  `json:"continent"`
	Airport          string  `json:"airport"`
	City             string  `json:"city"`
	CityCode         string  `json:"city_code"`
	Latitude         float64 `json:"latitude"`
	Longitude        float64 `json:"longitude"`
	ElevationFt      *int    `json:"elevation_ft"`
	Type             string  `json:"type"`
	ScheduledService string  `json:"scheduled_service"`
	RunwayLength     *int    `json:"runway_length"`
	Wikipedia        string  `json:"wikipedia"`
	Website          string  `json:"website"`
	Flightradar24URL string  `json:"flightradar24_url"`
	RadarboxURL      string  `json:"radarbox_url"`
	FlightawareURL   string  `json:"flightaware_url"`
}

type column struct {
	name  string
	value func(*record) string
}

func number(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func optional(n *int) string {
	if n == nil {
		return ""
	}
	return strconv.Itoa(*n)
}

var columns = []column{
	{"iata", func(r *record) string { return r.IATA }},
	{"icao", func(r *record) string { return r.ICAO }},
	{"faa_code", func(r *record) string { return r.FAACode }},
	{"time", func(r *record) string { return r.Time }},
	{"utc", func(r *record) string { return number(r.UTC) }},
	{"country_code", func(r *record) string { return r.CountryCode }},
	{"continent", func(r *record) string { return r.Continent }},
	{"airport", func(r *record) string { return r.Airport }},
	{"city", func(r *record) string { return r.City }},
	{"city_code", func(r *record) string { return r.CityCode }},
	{"latitude", func(r *record) string { return number(r.Latitude) }},
	{"longitude", func(r *record) string { return number(r.Longitude) }},
	{"elevation_ft", func(r *record) string { return optional(r.ElevationFt) }},
	{"type", func(r *record) string { return r.Type }},
	{"scheduled_service", func(r *record) string { return r.ScheduledService }},
	{"runway_length", func(r *record) string { return optional(r.RunwayLength) }},
}

// The lite dataset leaves these out, like airport-data-js/lite.
var urlColumns = []column{
	{"wikipedia", func(r *record) string { return r.Wikipedia }},
	{"website", func(r *record) string { return r.Website }},
	{"flightradar24_url", func(r *record) string { return r.Flightradar24URL }},
	{"radarbox_url", func(r *record) string { return r.RadarboxURL }},
	{"flightaware_url", func(r *record) string { return r.FlightawareURL }},
}

func encode(records []record, columns []column) ([]byte, error) {
	var out bytes.Buffer
	zw, err := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	var text strings.Builder
	text.WriteString(strconv.Itoa(len(records)))
	for _, c := range columns {
		text.WriteString("\t" + c.name)
	}
	text.WriteByte('\n')
	for _, c := range columns {
		for i := range records {
			v := c.value(&records[i])
			if strings.Contains(v, "\n") {
				return nil, fmt.Errorf("record %d: %s contains a line break: %q", i, c.name, v)
			}
			text.WriteString(v)
			text.WriteByte('\n')
		}
	}
	if _, err := zw.Write([]byte(text.String())); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// checkRequired rejects null and missing values, which encoding/json would turn into 0 or
// "" without an error. Only the two optional numbers may be null, and only US airports
// have the faa_code key.
func checkRequired(source []byte) error {
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal(source, &rows); err != nil {
		return err
	}
	for i, row := range rows {
		for _, c := range append(append([]column(nil), columns...), urlColumns...) {
			value, present := row[c.name]
			null := string(value) == "null"
			switch {
			case !present && c.name != "faa_code":
				return fmt.Errorf("record %d (%s): %s is missing", i, row["iata"], c.name)
			case null && c.name != "elevation_ft" && c.name != "runway_length":
				return fmt.Errorf("record %d (%s): %s is null", i, row["iata"], c.name)
			}
		}
	}
	return nil
}

// parse decodes airports.json strictly.
func parse(source []byte) ([]record, error) {
	decoder := json.NewDecoder(bytes.NewReader(source))
	decoder.DisallowUnknownFields()
	var records []record
	if err := decoder.Decode(&records); err != nil {
		return nil, err
	}
	return records, checkRequired(source)
}

func run(dir string) error {
	source, err := os.ReadFile(filepath.Join(dir, "airports.json"))
	if err != nil {
		return err
	}
	records, err := parse(source)
	if err != nil {
		return fmt.Errorf("airports.json: %w", err)
	}

	round4 := func(f float64) float64 { return math.Round(f*1e4) / 1e4 }
	var lite []record
	for _, r := range records {
		if r.IATA != "" {
			r.Latitude, r.Longitude = round4(r.Latitude), round4(r.Longitude)
			lite = append(lite, r)
		}
	}

	for _, output := range []struct {
		file    string
		records []record
		columns []column
	}{
		{"airports.columns.gz", records, append(append([]column(nil), columns...), urlColumns...)},
		{"airports.lite.columns.gz", lite, columns},
	} {
		data, err := encode(output.records, output.columns)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, output.file), data, 0o644); err != nil {
			return err
		}
		fmt.Printf("%s: %d airports, %d KB\n", output.file, len(output.records), len(data)/1024)
	}
	return nil
}

func main() {
	if err := run("data"); err != nil {
		log.Fatal(err)
	}
}
