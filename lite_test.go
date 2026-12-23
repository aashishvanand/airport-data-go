//go:build airportdata_lite

package airportdata

import "testing"

func TestLiteDataset(t *testing.T) {
	count, err := GetAirportCount(nil)
	if err != nil || count < 9000 {
		t.Fatalf("GetAirportCount = %d, %v", count, err)
	}
	all, err := FindAirports(FindAirportsFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range all {
		if a.IATA == "" || a.Wikipedia+a.Website+a.Flightradar24URL+a.RadarboxURL+a.FlightawareURL != "" {
			t.Fatalf("not a lite record: %+v", a)
		}
	}
	if got, err := Search("New York", nil); err != nil || got[0].IATA != "JFK" {
		t.Errorf("Search = %v, %v", got, err)
	}
	if got, err := FindNearestAirport(1.35, 103.99, nil); err != nil || got.IATA != "SIN" {
		t.Errorf("FindNearestAirport = %v, %v", got, err)
	}
	if links, err := GetAirportLinks("LHR"); err != nil || *links != (AirportLinks{}) {
		t.Errorf("GetAirportLinks = %+v, %v", links, err)
	}
}
