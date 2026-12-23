package airportdata

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// AirportLocalTime is the local time at an airport for a given instant.
type AirportLocalTime struct {
	// TimeZone is the airport's IANA time zone (e.g. "America/New_York").
	TimeZone string `json:"timeZone"`
	// ISO is the local date-time with offset, e.g. "2026-11-10T07:00:00-05:00".
	ISO string `json:"iso"`
	// Date is the local calendar date, "YYYY-MM-DD".
	Date string `json:"date"`
	// Time is the local wall-clock time, "HH:mm:ss" (24-hour).
	Time string `json:"time"`
	// UTCOffset is the UTC offset in hours at that instant (e.g. -5, 5.5).
	UTCOffset float64 `json:"utcOffset"`
	// UTCOffsetString is the offset as "+HH:MM" / "-HH:MM".
	UTCOffsetString string `json:"utcOffsetString"`
	// IsDST reports whether daylight saving time is in effect at that instant.
	IsDST bool `json:"isDst"`
	// Local is the instant in the airport's time zone.
	Local time.Time `json:"-"`
}

// DefaultTimeLayout is the layout FormatAirportTime uses when none is given,
// e.g. "Nov 10, 2026, 9:00 AM".
const DefaultTimeLayout = "Jan 2, 2006, 3:04 PM"

var locationCache sync.Map // stored IANA name -> *time.Location

// tzRetiredNames lists the retired spellings of each current name
// (Europe/Kyiv -> [Europe/Kiev]).
var tzRetiredNames = func() map[string][]string {
	m := make(map[string][]string)
	for retired, current := range tzRenames {
		m[current] = append(m[current], retired)
	}
	for _, names := range m {
		sort.Strings(names)
	}
	return m
}()

// tzKey is one key per location: the current name for a retired spelling.
func tzKey(name string) string {
	if current, ok := tzRenames[name]; ok {
		return current
	}
	return name
}

// zoneCandidates lists the names to try for a stored zone, best first: the current name,
// its retired spellings (zoneinfo before tzdb 2022b only knows Europe/Kiev), then the
// zone each of those links to in 'backward', for databases built without it, where even
// current names such as America/Yellowknife are missing.
func zoneCandidates(name string) []string {
	current := tzKey(name)
	names := append([]string{current}, tzRetiredNames[current]...)
	names = append(names, name)
	for _, n := range names {
		if target, ok := tzBackwardLinks[n]; ok {
			names = append(names, target)
		}
	}
	seen := make(map[string]bool, len(names))
	out := names[:0]
	for _, n := range names {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// airportLocation resolves an airport code (IATA or ICAO) to its stored IANA time zone
// name and a location for it. Time zones come from the system zoneinfo database;
// programs that run where it is missing (scratch containers, some Windows setups) can
// add `import _ "time/tzdata"`.
func airportLocation(code string) (string, *time.Location, error) {
	if err := ensureLoaded(); err != nil {
		return "", nil, err
	}
	a, err := resolveAirport(code)
	if err != nil {
		return "", nil, err
	}
	if a.Timezone == "" {
		return "", nil, notFoundf("no time zone for airport: %s", code)
	}
	if loc, ok := locationCache.Load(a.Timezone); ok {
		return a.Timezone, loc.(*time.Location), nil
	}
	var firstErr error
	for _, name := range zoneCandidates(a.Timezone) {
		loc, err := time.LoadLocation(name)
		if err == nil {
			locationCache.Store(a.Timezone, loc)
			return a.Timezone, loc, nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return "", nil, fmt.Errorf("failed to load time zone %q: %w", a.Timezone, firstErr)
}

// yearOffsets returns a zone's UTC offsets (seconds) on 1 January and 1 July of a year.
func yearOffsets(loc *time.Location, year int) (int, int) {
	_, jan := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC).In(loc).Zone()
	_, jul := time.Date(year, time.July, 1, 0, 0, 0, 0, time.UTC).In(loc).Zone()
	return jan, jul
}

// holdsUntilNextYear reports whether a zone keeps offset from local to 1 January of the
// next year, checked on the 1st and 15th of each remaining month. A temporary shift such
// as Morocco's Ramadan change (about a month) ends before then; a permanent change does not.
func holdsUntilNextYear(local time.Time, loc *time.Location, offset int) bool {
	for month := time.January; month <= time.December; month++ {
		for _, day := range []int{1, 15} {
			d := time.Date(local.Year(), month, day, 0, 0, 0, 0, time.UTC)
			if _, o := d.In(loc).Zone(); d.After(local) && o != offset {
				return false
			}
		}
	}
	return true
}

// isDST reports whether local is shifted from its zone's standard offset.
//
// The standard offset is the lower of the January/July offsets, which works in both
// hemispheres and counts a temporary backward shift (Morocco's Ramadan change, a
// negative DST) as DST.
//
// A permanent change of the standard offset is not DST. When the new offset holds from
// local through all of the next year: a backward change is the new standard (Moscow, October 2014;
// Morocco, October 2026); a forward one asks the zone's DST flag, which tells a DST
// period later made permanent (Turkey, summer 2016) from a new standard (Turkey after
// September 2016). The flag is only read for forward shifts because zones with negative
// DST set it differently depending on how the tz database was compiled.
// Same rule as airport-data-js and airport-data-python.
func isDST(local time.Time, loc *time.Location, offset int) bool {
	jan, jul := yearOffsets(loc, local.Year())
	standard := min(jan, jul)
	if offset == standard {
		return false
	}
	if local.Year() < 9999 {
		if nextJan, nextJul := yearOffsets(loc, local.Year()+1); nextJan == offset && nextJul == offset && holdsUntilNextYear(local, loc, offset) {
			return offset > standard && local.IsDST()
		}
	}
	return true
}

func instantOrNow(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now()
	}
	return t
}

func formatOffset(seconds int) string {
	minutes := seconds / 60
	sign := '+'
	if minutes < 0 {
		sign = '-'
		minutes = -minutes
	}
	return fmt.Sprintf("%c%02d:%02d", sign, minutes/60, minutes%60)
}

// GetUtcOffset returns an airport's real UTC offset in hours at instant t, accounting
// for daylight saving time (e.g. -4 for JFK in July, -5 in December, 5.5 for DEL).
// A zero t means now. Prefer this over Airport.UTC, which is a July snapshot.
func GetUtcOffset(code string, t time.Time) (float64, error) {
	_, loc, err := airportLocation(code)
	if err != nil {
		return 0, err
	}
	_, offset := instantOrNow(t).In(loc).Zone()
	return float64(offset) / 3600, nil
}

// GetLocalTime returns the local date and time at an airport for instant t,
// accounting for daylight saving time. A zero t means now.
func GetLocalTime(code string, t time.Time) (*AirportLocalTime, error) {
	zone, loc, err := airportLocation(code)
	if err != nil {
		return nil, err
	}
	local := instantOrNow(t).In(loc)
	_, offset := local.Zone()

	offsetString := formatOffset(offset)
	date := local.Format("2006-01-02")
	clock := local.Format("15:04:05")
	return &AirportLocalTime{
		TimeZone:        zone,
		ISO:             date + "T" + clock + offsetString,
		Date:            date,
		Time:            clock,
		UTCOffset:       float64(offset) / 3600,
		UTCOffsetString: offsetString,
		IsDST:           isDST(local, loc, offset),
		Local:           local,
	}, nil
}

// FormatAirportTime formats instant t in an airport's local time with a Go time layout.
// A zero t means now; an empty layout means DefaultTimeLayout ("Nov 10, 2026, 9:00 AM").
//
// There is no localisation: like the time package, it always writes English month and day
// names. airport-data-js takes a locale and Intl options here. For other languages, format
// AirportLocalTime.Local with a localisation library.
func FormatAirportTime(code string, t time.Time, layout string) (string, error) {
	_, loc, err := airportLocation(code)
	if err != nil {
		return "", err
	}
	if layout == "" {
		layout = DefaultTimeLayout
	}
	return instantOrNow(t).In(loc).Format(layout), nil
}
