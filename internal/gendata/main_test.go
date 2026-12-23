package main

import (
	"os"
	"strings"
	"testing"
)

const valid = `{"iata":"AAA","icao":"NTGA","time":"Pacific/Tahiti","utc":-10,"country_code":"PF",` +
	`"continent":"OC","airport":"Anaa Airport","latitude":0,"longitude":-145.5,"elevation_ft":null,` +
	`"type":"medium_airport","scheduled_service":"TRUE","wikipedia":"","website":"","runway_length":0,` +
	`"flightradar24_url":"","radarbox_url":"","flightaware_url":"","city":"Anaa","city_code":"AAA"}`

func TestParse(t *testing.T) {
	records, err := parse([]byte("[" + valid + "]"))
	if err != nil {
		t.Fatal(err)
	}
	if r := records[0]; r.ElevationFt != nil || r.RunwayLength == nil || *r.RunwayLength != 0 {
		t.Errorf("null and 0 are not kept apart: %+v", r)
	}
	for _, c := range []struct{ old, new, want string }{
		{`"latitude":0`, `"latitude":null`, "latitude is null"},
		{`"city":"Anaa"`, `"city":null`, "city is null"},
		{`"latitude":0,`, ``, "latitude is missing"},
		{`"latitude":0`, `"latitude":"0"`, "cannot unmarshal"},
		{`"runway_length":0`, `"runway_length":1.5`, "cannot unmarshal"},
		{`"city":`, `"town":"","city":`, "unknown field"},
		{`"iata":"AAA"`, `"iata":"AAA","faa_code":null`, "faa_code is null"},
	} {
		source := "[" + strings.Replace(valid, c.old, c.new, 1) + "]"
		if _, err := parse([]byte(source)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.new, err, c.want)
		}
	}
}

func TestSourceParses(t *testing.T) {
	source, err := os.ReadFile("../../data/airports.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parse(source); err != nil {
		t.Error(err)
	}
}
