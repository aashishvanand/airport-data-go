package airportdata

import (
	"math"
	"sort"
	"sync"
)

const earthRadiusKm = 6371.0

func degToRad(deg float64) float64 {
	return deg * math.Pi / 180.0
}

// haversineDistance calculates the great-circle distance in km between two points.
func haversineDistance(lat1, lon1, lat2, lon2 float64) float64 {
	dLat := degToRad(lat2 - lat1)
	dLon := degToRad(lon2 - lon1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(degToRad(lat1))*math.Cos(degToRad(lat2))*
			math.Sin(dLon/2)*math.Sin(dLon/2)
	// Rounding can push a just above 1 for antipodal points, and Sqrt(1-a) would be NaN.
	a = math.Min(a, 1)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusKm * c
}

func roundKm(d float64) float64 {
	return math.Round(d*100) / 100
}

// geoEntry is one airport in the latitude index.
type geoEntry struct {
	lat, lon float64
	index    int
}

var (
	geoOnce sync.Once
	// geoByLatitude lists all airports by latitude, so that proximity searches only visit
	// a band around the point. Read it through latitudeIndex.
	geoByLatitude []geoEntry
)

// latitudeIndex requires ensureLoaded.
func latitudeIndex() []geoEntry {
	geoOnce.Do(func() {
		geoByLatitude = make([]geoEntry, len(airports))
		for i := range airports {
			geoByLatitude[i] = geoEntry{airports[i].Latitude, airports[i].Longitude, i}
		}
		sort.SliceStable(geoByLatitude, func(i, j int) bool {
			return geoByLatitude[i].lat < geoByLatitude[j].lat
		})
	})
	return geoByLatitude
}

// geoMatch is an airport index with its exact distance from the search point.
type geoMatch struct {
	index    int
	distance float64
}

// airportsWithin returns the airports at most radiusKm from a point, nearest first.
func airportsWithin(lat, lon, radiusKm float64) []geoMatch {
	geo := latitudeIndex()
	// A hair wider than the radius, so rounding cannot drop an airport on the edge: the
	// exact distance decides.
	latDelta := radiusKm/(earthRadiusKm*math.Pi/180) + 1e-6
	// Longitude half-width of the search circle. A circle that contains a pole covers
	// every longitude.
	lonDelta := 360.0
	if sinDelta, cosLat := math.Sin(degToRad(latDelta)), math.Cos(degToRad(lat)); latDelta < 90 && sinDelta < cosLat {
		lonDelta = math.Asin(sinDelta/cosLat)*180/math.Pi + 1e-6
	}

	var matches []geoMatch
	start := sort.Search(len(geo), func(i int) bool { return geo[i].lat >= lat-latDelta })
	for _, g := range geo[start:] {
		if g.lat > lat+latDelta {
			break
		}
		// The short way around, so the band spans the ±180° antimeridian.
		dLon := math.Abs(g.lon - lon)
		if math.Min(dLon, 360-dLon) > lonDelta {
			continue
		}
		if d := haversineDistance(lat, lon, g.lat, g.lon); d <= radiusKm {
			matches = append(matches, geoMatch{g.index, d})
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].distance != matches[j].distance {
			return matches[i].distance < matches[j].distance
		}
		return matches[i].index < matches[j].index
	})
	return matches
}

// nearestAirport returns the airport closest to a point among those that accept allows,
// walking away from the point's latitude until no farther latitude can be closer.
func nearestAirport(lat, lon float64, accept func(*Airport) bool) (geoMatch, bool) {
	geo := latitudeIndex()
	best := geoMatch{index: -1, distance: math.Inf(1)}
	above := sort.Search(len(geo), func(i int) bool { return geo[i].lat >= lat })
	below := above - 1
	for below >= 0 || above < len(geo) {
		belowDelta, aboveDelta := math.Inf(1), math.Inf(1)
		if below >= 0 {
			belowDelta = lat - geo[below].lat
		}
		if above < len(geo) {
			aboveDelta = geo[above].lat - lat
		}
		if degToRad(math.Min(belowDelta, aboveDelta))*earthRadiusKm > best.distance+1e-6 {
			break
		}
		var g geoEntry
		if belowDelta <= aboveDelta {
			g = geo[below]
			below--
		} else {
			g = geo[above]
			above++
		}
		if !accept(&airports[g.index]) {
			continue
		}
		d := haversineDistance(lat, lon, g.lat, g.lon)
		if d < best.distance || (d == best.distance && g.index < best.index) {
			best = geoMatch{g.index, d}
		}
	}
	return best, best.index >= 0
}

// checkCoordinates rejects NaN, infinities and values outside the coordinate ranges.
func checkCoordinates(lat, lon float64) error {
	if !(lat >= -90 && lat <= 90) {
		return invalidf("invalid latitude: must be between -90 and 90")
	}
	if !(lon >= -180 && lon <= 180) {
		return invalidf("invalid longitude: must be between -180 and 180")
	}
	return nil
}
