//go:build !airportdata_lite

package airportdata

import (
	"math"
	"math/rand"
	"testing"
)

// geoPoints are the awkward places (poles, antimeridian, corners) and random ones.
func geoPoints() [][2]float64 {
	points := [][2]float64{
		{90, 0}, {-90, 0}, {89.9, 120}, {-89.5, -60}, {0, 180}, {0, -180}, {-17.7, 179.9},
		{-17.7, -179.9}, {52, 179.99}, {51.5, -0.1}, {0, 0}, {90, 180}, {-90, -180}, {70, -179},
	}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 60; i++ {
		points = append(points, [2]float64{r.Float64()*180 - 90, r.Float64()*360 - 180})
	}
	return points
}

func TestNearbyMatchesFullScan(t *testing.T) {
	if err := ensureLoaded(); err != nil {
		t.Fatal(err)
	}
	distances := make([]float64, len(airports))
	for _, p := range geoPoints() {
		for i := range airports {
			distances[i] = haversineDistance(p[0], p[1], airports[i].Latitude, airports[i].Longitude)
		}
		for _, radius := range []float64{1, 50, 500, 3000, 10100, 19000, 25000} {
			want := 0
			for _, d := range distances {
				if d <= radius {
					want++
				}
			}
			got := airportsWithin(p[0], p[1], radius)
			if len(got) != want {
				t.Errorf("%v within %v km: %d airports, want %d", p, radius, len(got), want)
				continue
			}
			for i, m := range got {
				if distances[m.index] != m.distance {
					t.Errorf("%v within %v km: airport %d at %v, want %v", p, radius, m.index, m.distance, distances[m.index])
				}
				if i > 0 && got[i-1].distance > m.distance {
					t.Errorf("%v within %v km: not sorted at %d", p, radius, i)
				}
			}
		}
	}
}

func TestNearestMatchesFullScan(t *testing.T) {
	filters := map[string]*FindAirportsFilter{
		"none": {}, "large": {Type: "large_airport"}, "Fiji": {CountryCode: "FJ"}, "Antarctica": {Continent: "AN"},
	}
	for name, f := range filters {
		accept, err := f.compile()
		if err != nil {
			t.Fatal(err)
		}
		if err := ensureLoaded(); err != nil {
			t.Fatal(err)
		}
		for _, p := range geoPoints() {
			want, best := -1, math.Inf(1)
			for i := range airports {
				if !accept(&airports[i]) {
					continue
				}
				if d := haversineDistance(p[0], p[1], airports[i].Latitude, airports[i].Longitude); d < best {
					want, best = i, d
				}
			}
			if got, ok := nearestAirport(p[0], p[1], accept); !ok || got.index != want || got.distance != best {
				t.Errorf("%s nearest %v = %+v, want %d at %v", name, p, got, want, best)
			}
		}
	}
}

func TestAntipodalDistanceIsNotNaN(t *testing.T) {
	half := math.Pi * earthRadiusKm
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 200000; i++ {
		lat, lon := r.Float64()*180-90, r.Float64()*180
		if d := haversineDistance(lat, lon, -lat, lon-180); math.IsNaN(d) || math.Abs(d-half) > 0.01 {
			t.Fatalf("distance from %v,%v to its antipode = %v", lat, lon, d)
		}
	}
}
