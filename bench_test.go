//go:build !airportdata_lite

package airportdata

import "testing"

func check(b *testing.B, err error) {
	b.Helper()
	if err != nil {
		b.Fatal(err)
	}
}

// BenchmarkFirstLoad measures decoding the embedded dataset, without the code indexes.
func BenchmarkFirstLoad(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := decodeDataset(airportsPayload)
		check(b, err)
	}
}

func BenchmarkFindNearbyAirports(b *testing.B) {
	check(b, ensureLoaded())
	latitudeIndex()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := FindNearbyAirports(51.5074, -0.1278, 100)
		check(b, err)
	}
}

func BenchmarkFindNearestAirport(b *testing.B) {
	check(b, ensureLoaded())
	latitudeIndex()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := FindNearestAirport(51.5074, -0.1278, nil)
		check(b, err)
	}
}

func BenchmarkFindNearestAirportFiltered(b *testing.B) {
	check(b, ensureLoaded())
	latitudeIndex()
	filter := &FindAirportsFilter{Type: "large_airport"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := FindNearestAirport(51.5074, -0.1278, filter)
		check(b, err)
	}
}

func benchmarkSearch(b *testing.B, query string) {
	check(b, ensureSearchIndex())
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := Search(query, nil)
		check(b, err)
	}
}

func BenchmarkSearchCode(b *testing.B)  { benchmarkSearch(b, "LHR") }
func BenchmarkSearchCity(b *testing.B)  { benchmarkSearch(b, "new york") }
func BenchmarkSearchFuzzy(b *testing.B) { benchmarkSearch(b, "frankfrut") }
