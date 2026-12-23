//go:build !airportdata_lite

package airportdata

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

// Expected values below come from airport-data-js 4.1.1 on the same dataset.

func codesOf(airports []Airport) []string {
	out := make([]string, len(airports))
	for i, a := range airports {
		out[i] = a.IATA
		if out[i] == "" {
			out[i] = a.ICAO
		}
	}
	return out
}

func searchCodes(t *testing.T, query string, opts *SearchOptions) []string {
	t.Helper()
	results, err := Search(query, opts)
	if err != nil {
		t.Fatalf("Search(%q): %v", query, err)
	}
	airports := make([]Airport, len(results))
	for i, r := range results {
		airports[i] = r.Airport
	}
	return codesOf(airports)
}

func TestNormalizeText(t *testing.T) {
	cases := map[string]string{
		"Zürich":      "zurich",
		"Tromsø":      "tromso",
		"Łódź":        "lodz",
		"Straße":      "strasse",
		"São Paulo":   "sao paulo",
		"  New-York!": "new york",
		"éte":        "ete",
		"Hồ Chí Minh": "ho chi minh",
	}
	for in, want := range cases {
		if got := normalizeText(in); got != want {
			t.Errorf("normalizeText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSearchRanking(t *testing.T) {
	cases := []struct {
		query string
		want  []string
		match []SearchMatchType
	}{
		{"New York", []string{"JFK", "EWR", "LGA", "JRE", "NBP", "NES"}, []SearchMatchType{MatchCity, MatchCityCode, MatchCity}},
		{"LON", []string{"LHR", "LGW", "STN", "LTN", "LCY", "SEN"}, []SearchMatchType{MatchCityCode}},
		{"heathrow", []string{"LHR"}, []SearchMatchType{MatchName}},
		{"frankfrut", []string{"FRA", "HHN", "KFKR", "FFT", "QEF", "K6B4"}, []SearchMatchType{MatchFuzzy}},
		{"paris", []string{"CDG", "ORY", "BVA", "XCR", "JDP", "JPU"}, nil},
		{"zurich", []string{"ZRH", "LSMD"}, nil},
		{"Bombay", []string{"BOM", "HLBU"}, []SearchMatchType{MatchCityCode, MatchFuzzy}},
		{"lhr", []string{"LHR"}, []SearchMatchType{MatchIATA}},
		{"EGL", []string{"EGL", "LFDE", "KZ01", "EGLB", "KEG", "YABG"}, nil},
		{"Tromsø", []string{"TOS"}, nil},
		{"san fran", []string{"SFO", "SPTE", "SPSF", "SEFM", "PEG", "SI79"}, nil},
		{"munchen", []string{"MUC", "AGB", "EDNS"}, nil},
		{"sao paulo", []string{"GRU", "VCP", "CGH", "JHF", "RTE", "OLC"}, nil},
		{"KJFK", []string{"JFK"}, []SearchMatchType{MatchICAO}},
		{"tokyo", []string{"NRT", "HND", "OKO", "TYQ", "RJTI"}, nil},
		{"kiev", []string{"KBP", "IEV", "GML", "KEL"}, nil},
	}
	for _, c := range cases {
		results, err := Search(c.query, &SearchOptions{Limit: 6})
		if err != nil {
			t.Fatalf("Search(%q): %v", c.query, err)
		}
		got := make([]Airport, len(results))
		for i, r := range results {
			got[i] = r.Airport
		}
		if codes := codesOf(got); !reflect.DeepEqual(codes, c.want) {
			t.Errorf("Search(%q) = %v, want %v", c.query, codes, c.want)
		}
		for i, m := range c.match {
			if results[i].MatchType != m {
				t.Errorf("Search(%q)[%d].MatchType = %s, want %s", c.query, i, results[i].MatchType, m)
			}
		}
	}

	results, _ := Search("New York", nil)
	if results[0].Score != 8129.51 {
		t.Errorf("JFK score = %v, want 8129.51", results[0].Score)
	}
}

func TestSearchOptions(t *testing.T) {
	if got := searchCodes(t, "paris", &SearchOptions{ScheduledOnly: true, Limit: 3}); !reflect.DeepEqual(got, []string{"CDG", "ORY", "BVA"}) {
		t.Errorf("scheduledOnly = %v", got)
	}
	if got := searchCodes(t, "london", &SearchOptions{CountryCode: "gb", Types: []string{"large_airport"}}); !reflect.DeepEqual(got, []string{"LHR", "LGW", "STN", "LTN", "LCY"}) {
		t.Errorf("country/types = %v", got)
	}
	// Validation accepts padded types, so the filter must too.
	if got := searchCodes(t, "london", &SearchOptions{CountryCode: "gb", Types: []string{" LARGE_AIRPORT "}}); !reflect.DeepEqual(got, []string{"LHR", "LGW", "STN", "LTN", "LCY"}) {
		t.Errorf("padded types = %v", got)
	}
	if got := searchCodes(t, "frankfrut", &SearchOptions{DisableFuzzy: true}); len(got) != 0 {
		t.Errorf("DisableFuzzy = %v", got)
	}
	for _, bad := range []struct {
		q    string
		opts *SearchOptions
	}{
		{"!!", nil}, {"a", nil}, {string(make([]byte, 101)), nil},
		{"paris", &SearchOptions{Limit: 101}}, {"paris", &SearchOptions{Limit: -1}},
		{"paris", &SearchOptions{CountryCode: "GBR"}}, {"paris", &SearchOptions{Types: []string{" "}}},
	} {
		if _, err := Search(bad.q, bad.opts); err == nil {
			t.Errorf("Search(%q, %+v) should fail", bad.q, bad.opts)
		}
	}
}

func TestAutocompleteUsesRanking(t *testing.T) {
	cases := map[string][]string{
		"Lon": {"LHR", "LGW", "STN", "LTN", "LCY", "SEN", "QQW", "BQH", "QQS", "QQK"},
		"EGL": {"EGL", "LFDE", "KZ01", "EGLB", "KEG", "YABG", "WIHI", "LHR", "LCY", "EGLJ"},
		"zur": {"ZRH", "LSMD", "NCE", "ERZ", "SZY", "SLSU", "EPRD", "RKZ"},
	}
	for q, want := range cases {
		got, err := GetAutocompleteSuggestions(q)
		if err != nil {
			t.Fatal(err)
		}
		if codes := codesOf(got); !reflect.DeepEqual(codes, want) {
			t.Errorf("GetAutocompleteSuggestions(%q) = %v, want %v", q, codes, want)
		}
	}
	if got, err := GetAutocompleteSuggestions("L"); err != nil || len(got) != 0 {
		t.Errorf("short query = %v, %v", got, err)
	}
}

func TestGetAirportsByCity(t *testing.T) {
	cases := map[string][]string{
		"London":    {"LHR", "LGW", "STN", "LCY", "YXU", "KUYF"},
		"sao paulo": {"GRU", "CGH", "RTE"},
		"Bombay":    {"BOM"},
		"New York":  {"JFK", "LGA", "TSS", "JRA", "NYS", "JRB"},
		"Paris":     {"CDG", "ORY", "KPRG", "LBG", "PRX", "PHT"},
		"Nowhere":   {},
	}
	for city, want := range cases {
		got, err := GetAirportsByCity(city)
		if err != nil {
			t.Fatal(err)
		}
		codes := codesOf(got)
		if len(codes) > 6 {
			codes = codes[:6]
		}
		if !reflect.DeepEqual(codes, want) {
			t.Errorf("GetAirportsByCity(%q) = %v, want %v", city, codes, want)
		}
	}
	if london, _ := GetAirportsByCity("London"); len(london) != 10 {
		t.Errorf("London has %d airports, want 10", len(london))
	}
	if _, err := GetAirportsByCity(" - "); err == nil {
		t.Error("empty city should fail")
	}
}

func TestGetAirportsByCityCode(t *testing.T) {
	cases := map[string][]string{
		"NYC": {"JFK", "EWR", "LGA", "JRE", "NBP", "NES", "NWS", "TSS", "JRA", "NYS", "JRB"},
		"lon": {"LHR", "LGW", "STN", "LTN", "LCY", "SEN", "QQW", "BQH", "QQS", "QQK", "QQP", "QQU"},
		"TYO": {"NRT", "HND", "OKO", "TYQ"},
		"ZZZ": {},
	}
	for code, want := range cases {
		got, err := GetAirportsByCityCode(code)
		if err != nil {
			t.Fatal(err)
		}
		if codes := codesOf(got); !reflect.DeepEqual(codes, want) {
			t.Errorf("GetAirportsByCityCode(%q) = %v, want %v", code, codes, want)
		}
	}
	if _, err := GetAirportsByCityCode("NY"); err == nil {
		t.Error("2-letter code should fail")
	}
}

func TestSearchByNameAccentInsensitive(t *testing.T) {
	got, err := SearchByName("Zurich")
	if err != nil {
		t.Fatal(err)
	}
	if codes := codesOf(got); !reflect.DeepEqual(codes, []string{"ZRH"}) {
		t.Errorf("SearchByName(Zurich) = %v", codes)
	}
	if _, err := SearchByName("!!"); err == nil {
		t.Error("query without letters should fail")
	}
}

func TestNearbyLimitAndOrder(t *testing.T) {
	all, err := FindNearbyAirports(51.5074, -0.1278, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 26 {
		t.Errorf("got %d airports, want 26", len(all))
	}
	limited, _ := FindNearbyAirportsWithLimit(51.5074, -0.1278, 50, 3)
	if codes := codesOf([]Airport{limited[0].Airport, limited[1].Airport, limited[2].Airport}); !reflect.DeepEqual(codes, []string{"QQW", "QQU", "QQS"}) || len(limited) != 3 {
		t.Errorf("limited = %v", codes)
	}
	across, _ := FindNearbyAirports(-16.8, -179.99, 100)
	if len(across) == 0 || across[0].IATA != "TVU" {
		t.Errorf("antimeridian search should find TVU first, got %v", across)
	}
}

func TestTypeLimit(t *testing.T) {
	got, _ := GetAirportsByTypeWithLimit("large_airport", 3)
	if codes := codesOf(got); !reflect.DeepEqual(codes, []string{"AAL", "ABE", "ABQ"}) {
		t.Errorf("large_airport limit = %v", codes)
	}
	got, _ = GetAirportsByTypeWithLimit("airport", 5)
	if len(got) != 5 {
		t.Errorf("airport limit = %d", len(got))
	}
}

func TestNewFieldsAndFilters(t *testing.T) {
	count, _ := GetAirportCount(nil)
	if count != 18766 {
		t.Errorf("count = %d", count)
	}
	faa, _ := FindAirports(FindAirportsFilter{FAACode: "80f"})
	if len(faa) != 1 || faa[0].IATA != "ATE" || faa[0].ICAO != "" || faa[0].FAACode != "80F" {
		t.Errorf("FAA filter = %+v", faa)
	}
	nyc, _ := GetAirportCount(&FindAirportsFilter{CityCode: "nyc"})
	if nyc != 11 {
		t.Errorf("NYC count = %d", nyc)
	}
	lhr, _ := GetAirportByIata(" lhr ")
	if lhr[0].ICAO != "EGLL" || lhr[0].City != "London" || lhr[0].CityCode != "LON" {
		t.Errorf("LHR = %+v", lhr[0])
	}
	if ok, _ := ValidateIataCode("sin"); !ok {
		t.Error("lowercase IATA should validate")
	}
	if ok, _ := ValidateIcaoCode("wsss"); !ok {
		t.Error("lowercase ICAO should validate")
	}
	if ok, _ := ValidateIataCode("HBE"); ok {
		t.Error("HBE was merged into ALY")
	}
	aly, _ := GetAirportByIata("ALY")
	if aly[0].ICAO != "HEAX" || valueOr0(aly[0].ElevationFt) != 171 || aly[0].CityCode != "ALY" {
		t.Errorf("ALY = %+v", aly[0])
	}
}

func TestTimeHelpers(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		code string
		at   string
		want float64
	}{
		{"JFK", "2026-07-01T12:00:00Z", -4},
		{"jfk", "2026-12-01T12:00:00Z", -5},
		{"DEL", "2026-01-01T00:00:00Z", 5.5},
	} {
		got, err := GetUtcOffset(c.code, at(c.at))
		if err != nil || got != c.want {
			t.Errorf("GetUtcOffset(%s, %s) = %v, %v; want %v", c.code, c.at, got, err, c.want)
		}
	}
	if _, err := GetUtcOffset("ZZZ", time.Time{}); err == nil {
		t.Error("unknown airport should fail")
	}

	for _, c := range []struct {
		code, at string
		want     AirportLocalTime
	}{
		{"LHR", "2026-07-01T12:00:00Z", AirportLocalTime{TimeZone: "Europe/London", ISO: "2026-07-01T13:00:00+01:00", Date: "2026-07-01", Time: "13:00:00", UTCOffset: 1, UTCOffsetString: "+01:00", IsDST: true}},
		{"KJFK", "2026-11-10T12:00:00Z", AirportLocalTime{TimeZone: "America/New_York", ISO: "2026-11-10T07:00:00-05:00", Date: "2026-11-10", Time: "07:00:00", UTCOffset: -5, UTCOffsetString: "-05:00", IsDST: false}},
		{"SYD", "2026-01-15T00:00:00Z", AirportLocalTime{TimeZone: "Australia/Sydney", ISO: "2026-01-15T11:00:00+11:00", Date: "2026-01-15", Time: "11:00:00", UTCOffset: 11, UTCOffsetString: "+11:00", IsDST: true}},
		// Morocco's Ramadan shift is a negative DST. 2025, because tzdb 2026f makes UTC+0
		// permanent from October 2026, which turns the 2026 shift into the coming standard.
		{"CMN", "2025-03-15T12:00:00Z", AirportLocalTime{TimeZone: "Africa/Casablanca", ISO: "2025-03-15T12:00:00+00:00", Date: "2025-03-15", Time: "12:00:00", UTCOffset: 0, UTCOffsetString: "+00:00", IsDST: true}},
	} {
		got, err := GetLocalTime(c.code, at(c.at))
		if err != nil {
			t.Fatal(err)
		}
		got.Local = time.Time{}
		if *got != c.want {
			t.Errorf("GetLocalTime(%s, %s) = %+v, want %+v", c.code, c.at, *got, c.want)
		}
	}

	s, err := FormatAirportTime("NRT", at("2026-11-10T00:00:00Z"), "")
	if err != nil || s != "Nov 10, 2026, 9:00 AM" {
		t.Errorf("FormatAirportTime = %q, %v", s, err)
	}
	s, _ = FormatAirportTime("NRT", at("2026-11-10T00:00:00Z"), "15:04 MST")
	if s != "09:00 JST" {
		t.Errorf("FormatAirportTime layout = %q", s)
	}
}

func TestSearchMultiWordTypos(t *testing.T) {
	for _, c := range []struct {
		query string
		want  string
		score float64
	}{
		{"John F Kenedy", "JFK", 929.51},
		{"Charles de Gaule", "CDG", 928.83},
		{"Kenedy Internatonal", "JFK", 729.51},
		{"heathrow airprt", "LHR", 927.8},
	} {
		got, err := Search(c.query, nil)
		if err != nil || len(got) == 0 {
			t.Fatalf("Search(%q) = %v, %v", c.query, got, err)
		}
		if got[0].IATA != c.want || got[0].Score != c.score || got[0].MatchType != MatchFuzzy {
			t.Errorf("Search(%q)[0] = %s %v %s, want %s %v fuzzy", c.query, got[0].IATA, got[0].Score, got[0].MatchType, c.want, c.score)
		}
	}
	got, _ := Search("Kenedy zzzzzz", nil)
	for _, r := range got {
		if r.IATA == "JFK" {
			t.Error("an unrelated word should rule JFK out")
		}
	}
	if got, _ := Search("John F Kenedy", &SearchOptions{DisableFuzzy: true}); len(got) != 0 {
		t.Errorf("fuzzy disabled: got %d results", len(got))
	}
	// A name match closer than the city match decides the score: "sa josee" is
	// 2 edits from the city "San Jose" but 1 from the name words "San" + "Jose".
	if got, _ := Search("sa josee", nil); len(got) == 0 || got[0].IATA != "SJC" {
		t.Errorf("sa josee: want SJC first, got %d results", len(got))
	}
	if got := searchCodes(t, "kenedy john", nil); len(got) == 0 || got[0] != "JFK" {
		t.Errorf("kenedy john = %v, want JFK first", got)
	}
}

func TestSearchDistinctNameWords(t *testing.T) {
	// JFK's name has one "john": a second one must not reuse it, typo or not.
	for _, q := range []string{"john john kenedy", "john john kennedy"} {
		for _, code := range searchCodes(t, q, &SearchOptions{Limit: 50}) {
			if code == "JFK" {
				t.Errorf("%q should not match JFK", q)
			}
		}
	}
	if got := searchCodes(t, "john kennedy", nil); len(got) == 0 || got[0] != "JFK" {
		t.Errorf("john kennedy = %v, want JFK first", got)
	}
}

func TestTimeZoneNames(t *testing.T) {
	all, err := FindAirports(FindAirportsFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range all {
		if current, retired := tzRenames[a.Timezone]; retired {
			t.Errorf("%s%s uses retired spelling %s (now %s)", a.IATA, a.ICAO, a.Timezone, current)
		}
	}
	at := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	goh, err := GetLocalTime("GOH", at)
	if err != nil || goh.ISO != "2026-07-01T11:00:00-01:00" || goh.TimeZone != "America/Nuuk" {
		t.Errorf("GOH = %+v, %v", goh, err)
	}
	kbp, err := GetLocalTime("KBP", at)
	if err != nil || kbp.TimeZone != "Europe/Kyiv" {
		t.Errorf("KBP = %+v, %v", kbp, err)
	}
	// A zone IANA merged into another is still the airport's own zone.
	yzf, err := GetLocalTime("YZF", time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC))
	if err != nil || yzf.TimeZone != "America/Yellowknife" || yzf.UTCOffset != -7 {
		t.Errorf("YZF = %+v, %v", yzf, err)
	}
	if yqt, err := GetAirportByIata("YQT"); err != nil || yqt[0].Timezone != "America/Thunder_Bay" {
		t.Errorf("YQT = %+v, %v", yqt, err)
	}
}

func TestAirportsByRetiredTimeZone(t *testing.T) {
	for _, c := range []struct{ retired, current, member string }{
		{"Europe/Kiev", "Europe/Kyiv", "KBP"},
		{" America/Godthab ", "America/Nuuk", "GOH"},
	} {
		want, err := GetAirportsByTimezone(c.current)
		if err != nil {
			t.Fatal(err)
		}
		got, err := GetAirportsByTimezone(c.retired)
		if err != nil || !reflect.DeepEqual(codesOf(got), codesOf(want)) {
			t.Errorf("GetAirportsByTimezone(%q) = %v, %v; want %v", c.retired, codesOf(got), err, codesOf(want))
		}
		if !slices.Contains(codesOf(want), c.member) {
			t.Errorf("%s missing from %s", c.member, c.current)
		}
	}
	if got, err := GetAirportsByTimezone("America/Yellowknife"); err != nil || !slices.Contains(codesOf(got), "YZF") {
		t.Errorf("America/Yellowknife = %v, %v", codesOf(got), err)
	}
}

func TestPermanentOffsetChangeIsNotDST(t *testing.T) {
	for _, c := range []struct {
		code, at string
		want     bool
	}{
		// Moscow: summer time until 2010, permanent UTC+4 from March 2011, UTC+3 from October 2014.
		{"SVO", "2010-07-01T12:00:00Z", true},
		{"SVO", "2011-06-01T12:00:00Z", false},
		{"SVO", "2014-12-01T12:00:00Z", false},
		// Turkey: summer time in July 2016, made permanent in September 2016.
		{"IST", "2016-07-01T12:00:00Z", true},
		{"IST", "2016-11-01T12:00:00Z", false},
		// Morocco: back to UTC+1 after Ramadan 2026, so its UTC+0 is DST even where tzdb 2026f
		// makes UTC+0 permanent from October; after October it is the standard.
		{"CMN", "2026-03-15T12:00:00Z", true},
		{"CMN", "2026-12-01T12:00:00Z", false},
		// Seasonal zones are unchanged, in both hemispheres.
		{"DUB", "2026-07-01T12:00:00Z", true},
		{"DUB", "2026-01-15T12:00:00Z", false},
		{"SYD", "2026-01-15T12:00:00Z", true},
		{"SYD", "2026-07-01T12:00:00Z", false},
	} {
		at, _ := time.Parse(time.RFC3339, c.at)
		got, err := GetLocalTime(c.code, at)
		if err != nil || got.IsDST != c.want {
			t.Errorf("GetLocalTime(%s, %s).IsDST = %v, %v; want %v", c.code, c.at, got, err, c.want)
		}
	}
}

func TestZoneCandidates(t *testing.T) {
	// Current name first, then its retired spelling, then the zones they link to.
	if got := zoneCandidates("Europe/Kyiv"); !reflect.DeepEqual(got, []string{"Europe/Kyiv", "Europe/Kiev"}) {
		t.Errorf("Europe/Kyiv = %v", got)
	}
	if got := zoneCandidates("America/Yellowknife"); !reflect.DeepEqual(got, []string{"America/Yellowknife", "America/Edmonton"}) {
		t.Errorf("America/Yellowknife = %v", got)
	}
}

func TestReviewDataFixes(t *testing.T) {
	izmir, err := GetAirportsByCity("Izmir")
	if got := codesOf(izmir); err != nil || !reflect.DeepEqual(sortedCopy(got), []string{"ADB", "IGL"}) {
		t.Errorf("GetAirportsByCity(Izmir) = %v, %v; want ADB and IGL", got, err)
	}
	for _, c := range []struct {
		iata string
		elev float64
		city string
	}{
		{"CQW", 5730, "Wulong"}, // OurAirports has metres: 1747
		{"HTT", 9662, "Mengnai"},
		{"PZI", 6483, "Panzhihua (Renhe)"},
		{"CXR", 40, "Nha Trang"},
		{"ENU", 466, "Enugu"},
	} {
		a, err := GetAirportByIata(c.iata)
		if err != nil || float64(valueOr0(a[0].ElevationFt)) != c.elev || a[0].City != c.city {
			t.Errorf("%s = %+v, %v", c.iata, a, err)
		}
	}
}

func sortedCopy(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

func TestDataSync420(t *testing.T) {
	for code, want := range map[string]int{
		"IST": 13451, // was 4100: metres
		"BUF": 8829,  // was 15
		"VLC": 10548, // from Wikipedia: OurAirports is wrong
		"KNS": 5198,  // was -10
	} {
		a, err := GetAirportByIata(code)
		if err != nil || valueOr0(a[0].RunwayLength) != want {
			t.Errorf("%s = %+v, %v; want a runway of %d ft", code, a, err, want)
		}
	}
	zzh, err := GetAirportByIata("ZZH")
	if err != nil || zzh[0].ICAO != "ZSZF" {
		t.Errorf("ZZH = %+v, %v", zzh, err)
	}
	qar, err := GetAirportByIata("QAR") // a Dutch bus station that had a British ICAO code
	if err != nil || qar[0].ICAO != "" {
		t.Errorf("QAR = %+v, %v", qar, err)
	}
	if bsz, err := GetAirportsByCityCode("BSZ"); err != nil || len(bsz) == 0 {
		t.Errorf("BSZ city = %v, %v", bsz, err)
	}
}
