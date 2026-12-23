package airportdata

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// SearchMatchType names the field that produced a Search match.
type SearchMatchType string

// Values of SearchMatchType.
const (
	MatchIATA     SearchMatchType = "iata"
	MatchICAO     SearchMatchType = "icao"
	MatchCityCode SearchMatchType = "city_code"
	MatchCity     SearchMatchType = "city"
	MatchName     SearchMatchType = "name"
	MatchFuzzy    SearchMatchType = "fuzzy"
)

// SearchOptions controls Search. The zero value means: 10 results, no filters, typo tolerance on.
type SearchOptions struct {
	// Limit is the maximum number of results (1-100). 0 means 10.
	Limit int
	// ScheduledOnly returns only airports with scheduled commercial service.
	ScheduledOnly bool
	// Types restricts results to these airport types (e.g. "large_airport").
	Types []string
	// CountryCode restricts results to a 2-letter country code (case-insensitive).
	CountryCode string
	// DisableFuzzy turns off typo-tolerant matching.
	DisableFuzzy bool
}

// SearchResult is an Airport returned by Search, with ranking details.
type SearchResult struct {
	Airport
	// Score is the relevance score (higher is better). Only meaningful for ordering.
	Score float64 `json:"score"`
	// MatchType is the field that produced the match.
	MatchType SearchMatchType `json:"matchType"`
}

type searchKey struct {
	name       string
	nameTokens []string
	city       string
	cityBase   string
}

var (
	searchOnce    sync.Once
	searchKeys    []searchKey
	importance    []float64
	cityIndex     map[string][]int
	cityCodeIndex map[string][]int
)

// Latin letters that canonical decomposition does not split, folded to ASCII.
var transliterations = map[rune]string{
	'ø': "o", 'ł': "l", 'ß': "ss", 'đ': "d", 'æ': "ae",
	'œ': "oe", 'ð': "d", 'þ': "th", 'ı': "i",
}

// Lowercase letters whose canonical decomposition (NFD) is an ASCII letter plus
// combining marks, generated from the Unicode database: foldFrom[i] -> foldTo[i].
const (
	foldFrom = "àáâãäåçèéêëìíîïñòóôõöùúûüýÿāăąćĉċčďēĕėęěĝğġģĥĩīĭįĵķĺļľńņňōŏőŕŗřśŝşšţťũūŭůűųŵŷźżžơưǎǐǒǔǖǘǚǜǟǡǧǩǫǭǰǵǹǻȁȃȅȇȉȋȍȏȑȓȕȗșțȟȧȩȫȭȯȱȳḁḃḅḇḉḋḍḏḑḓḕḗḙḛḝḟḡḣḥḧḩḫḭḯḱḳḵḷḹḻḽḿṁṃṅṇṉṋṍṏṑṓṕṗṙṛṝṟṡṣṥṧṩṫṭṯṱṳṵṷṹṻṽṿẁẃẅẇẉẋẍẏẑẓẕẖẗẘẙạảấầẩẫậắằẳẵặẹẻẽếềểễệỉịọỏốồổỗộớờởỡợụủứừửữựỳỵỷỹ"
	foldTo   = "aaaaaaceeeeiiiinooooouuuuyyaaaccccdeeeeegggghiiiijklllnnnooorrrssssttuuuuuuwyzzzouaiouuuuuaagkoojgnaaaeeiioorruusthaeooooyabbbcdddddeeeeefghhhhhiikkkllllmmmnnnnoooopprrrrsssssttttuuuuuvvwwwwwxxyzzzhtwyaaaaaaaaaaaaeeeeeeeeiioooooooooooouuuuuuuyyyy"
)

var foldMap = func() map[rune]byte {
	m := make(map[rune]byte, len(foldTo))
	i := 0
	for _, r := range foldFrom {
		m[r] = foldTo[i]
		i++
	}
	return m
}()

// normalizeText lowercases, strips diacritics ("Zürich" -> "zurich"), folds letters
// that do not decompose ("Tromsø" -> "tromso"), and collapses everything that is not
// a-z or 0-9 into single spaces. It matches airport-data-js.
func normalizeText(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	pendingSpace := false
	write := func(s string) {
		if pendingSpace && b.Len() > 0 {
			b.WriteByte(' ')
		}
		pendingSpace = false
		b.WriteString(s)
	}
	for _, r := range strings.ToLower(value) {
		switch {
		case r >= 0x300 && r <= 0x36f:
			continue // combining mark
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			write(string(r))
		default:
			if t, ok := transliterations[r]; ok {
				write(t)
			} else if f, ok := foldMap[r]; ok {
				write(string(f))
			} else {
				pendingSpace = true
			}
		}
	}
	return b.String()
}

// cityBase strips qualifiers from a municipality: "Paris (Orly, Val-de-Marne)" -> "Paris".
func cityBase(city string) string {
	if i := strings.IndexAny(city, "(,"); i >= 0 {
		city = city[:i]
	}
	return strings.TrimFunc(city, unicode.IsSpace)
}

// importanceScore breaks ties in ranking: large scheduled airports first, then airports
// with an IATA code, then longer runways.
func importanceScore(a *Airport) float64 {
	score := 0.0
	if a.IATA != "" {
		score = 15
	}
	if a.RunwayLength != nil {
		score += math.Min(float64(*a.RunwayLength), 16000) / 1000
	}
	switch a.Type {
	case "large_airport":
		score += 60
	case "medium_airport":
		score += 30
	case "small_airport":
		score += 10
	case "closed":
		score -= 100
	default:
		score -= 10
	}
	if isScheduledService(a) {
		score += 40
	}
	return score
}

func ensureSearchIndex() error {
	if err := ensureLoaded(); err != nil {
		return err
	}
	searchOnce.Do(func() {
		searchKeys = make([]searchKey, len(airports))
		importance = make([]float64, len(airports))
		cityIndex = make(map[string][]int)
		cityCodeIndex = make(map[string][]int)
		for i := range airports {
			a := &airports[i]
			name := normalizeText(a.Name)
			searchKeys[i] = searchKey{
				name:       name,
				nameTokens: strings.Fields(name),
				city:       normalizeText(a.City),
				cityBase:   normalizeText(cityBase(a.City)),
			}
			importance[i] = importanceScore(a)
			if a.City != "" {
				full, base := searchKeys[i].city, searchKeys[i].cityBase
				if full != "" {
					cityIndex[full] = append(cityIndex[full], i)
				}
				if base != "" && base != full {
					cityIndex[base] = append(cityIndex[base], i)
				}
			}
			if a.CityCode != "" {
				cityCodeIndex[a.CityCode] = append(cityCodeIndex[a.CityCode], i)
			}
		}
	})
	return nil
}

// cityAliases maps former, English and local city names that differ from the stored
// municipality to IATA city codes. Keys are normalized.
var cityAliases = map[string][]string{
	// Former names
	"bangalore": {"BLR"}, "bombay": {"BOM"}, "madras": {"MAA"}, "calcutta": {"CCU"},
	"poona": {"PNQ"}, "trivandrum": {"TRV"}, "cochin": {"COK"}, "peking": {"BJS"},
	"canton": {"CAN"}, "saigon": {"SGN"}, "rangoon": {"RGN"}, "kiev": {"IEV"},
	"leningrad": {"LED"},
	// English names where the data uses a local or district name
	"delhi": {"DEL"}, "goa": {"GOI", "GOX"}, "athens": {"ATH"}, "brussels": {"BRU"},
	"taipei": {"TPE"}, "nagoya": {"NGO"}, "macau": {"MFM"}, "macao": {"MFM"},
	"florence": {"FLR"}, "venice": {"VCE"}, "naples": {"NAP"}, "cologne": {"CGN"},
	"saint petersburg": {"LED"}, "st petersburg": {"LED"}, "rio": {"RIO"}, "izmir": {"IZM"},
	// Local names where the data uses the English name
	"roma": {"ROM"}, "milano": {"MIL"}, "moskva": {"MOW"}, "wien": {"VIE"},
	"praha": {"PRG"}, "lisboa": {"LIS"}, "geneve": {"GVA"}, "bruxelles": {"BRU"},
	"munchen": {"MUC"}, "koln": {"CGN"},
}

// boundedEditDistance is the Levenshtein distance of two ASCII strings, returning
// max+1 as soon as it exceeds max.
func boundedEditDistance(a, b string, max int) int {
	if d := len(a) - len(b); d > max || -d > max {
		return max + 1
	}
	// Fixed buffers keep the common case off the heap: a fuzzy search compares the query
	// with every word of every airport name.
	var prevBuf, currBuf [64]int
	prev, curr := prevBuf[:], currBuf[:]
	if len(b) >= len(prevBuf) {
		prev, curr = make([]int, len(b)+1), make([]int, len(b)+1)
	}
	prev, curr = prev[:len(b)+1], curr[:len(b)+1]
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = i
		rowMin := curr[0]
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
			if curr[j] < rowMin {
				rowMin = curr[j]
			}
		}
		if rowMin > max {
			return max + 1
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}

type scoredAirport struct {
	index     int
	score     float64
	matchType SearchMatchType
}

// rankedSearch is the shared ranking used by Search and GetAutocompleteSuggestions.
// opts.CountryCode must already be uppercase.
func rankedSearch(query string, opts SearchOptions) []scoredAirport {
	q := normalizeText(query)
	if len(q) < 2 {
		return nil
	}
	upper := strings.ToUpper(strings.TrimSpace(query))
	qTokens := strings.Split(q, " ")
	maxEdits := 0
	if len(q) >= 8 {
		maxEdits = 2
	} else if len(q) >= 4 {
		maxEdits = 1
	}
	var typeFilter map[string]bool
	if len(opts.Types) > 0 {
		typeFilter = make(map[string]bool, len(opts.Types))
		for _, t := range opts.Types {
			typeFilter[strings.ToLower(strings.TrimSpace(t))] = true
		}
	}
	passes := func(a *Airport) bool {
		if opts.ScheduledOnly && !isScheduledService(a) {
			return false
		}
		if typeFilter != nil && !typeFilter[strings.ToLower(a.Type)] {
			return false
		}
		if opts.CountryCode != "" && a.CountryCode != opts.CountryCode {
			return false
		}
		return true
	}

	matchedCityCodes := map[string]bool{}
	for _, code := range cityAliases[q] {
		matchedCityCodes[code] = true
	}

	// Multi-word typos ("john f kenedy"): every query word must match some name word,
	// as a prefix (0 edits) or within the word's own typo budget, and the summed edits
	// must stay within the whole query's budget.
	tokenDistances := map[[2]string]int{}
	tokenDistance := func(token, target string) int {
		k := [2]string{token, target}
		if d, ok := tokenDistances[k]; ok {
			return d
		}
		d := 0
		if !strings.HasPrefix(target, token) {
			budget := 0
			if len(token) >= 8 {
				budget = 2
			} else if len(token) >= 4 {
				budget = 1
			}
			d = boundedEditDistance(token, target, budget)
			if d > budget {
				d = maxEdits + 1
			}
		}
		tokenDistances[k] = d
		return d
	}
	// Every query word must match a different name word; the edits add up and the
	// total must stay within the query's budget ("john f kenedy" -> John F. Kennedy, but
	// not "john john kenedy", which has one "john" too many). The cheapest assignment wins.
	multiTokenDistance := func(nameTokens []string) int {
		if len(qTokens) > len(nameTokens) {
			return maxEdits + 1
		}
		type option struct{ d, j int }
		candidates := make([][]option, len(qTokens))
		for k, t := range qTokens {
			for j, n := range nameTokens {
				if d := tokenDistance(t, n); d <= maxEdits {
					candidates[k] = append(candidates[k], option{d, j})
				}
			}
			if len(candidates[k]) == 0 {
				return maxEdits + 1
			}
			sort.Slice(candidates[k], func(a, b int) bool {
				x, y := candidates[k][a], candidates[k][b]
				return x.d < y.d || (x.d == y.d && x.j < y.j)
			})
		}
		// Words with the fewest options first, so dead ends are found early.
		order := make([]int, len(candidates))
		for k := range order {
			order[k] = k
		}
		sort.SliceStable(order, func(a, b int) bool { return len(candidates[order[a]]) < len(candidates[order[b]]) })
		best := maxEdits + 1
		used := make([]bool, len(nameTokens))
		var assign func(pos, total int)
		assign = func(pos, total int) {
			if total >= best {
				return
			}
			if pos == len(order) {
				best = total
				return
			}
			for _, o := range candidates[order[pos]] {
				if total+o.d >= best {
					break
				}
				if used[o.j] {
					continue
				}
				used[o.j] = true
				assign(pos+1, total+o.d)
				used[o.j] = false
			}
		}
		assign(0, 0)
		return best
	}

	var scored []scoredAirport
	for i := range airports {
		a := &airports[i]
		if !passes(a) {
			continue
		}
		key := &searchKeys[i]
		score := -1.0
		matchType := MatchName

		switch {
		case a.IATA != "" && a.IATA == upper:
			score, matchType = 10000, MatchIATA
		case a.ICAO != "" && a.ICAO == upper:
			score, matchType = 9500, MatchICAO
		case a.CityCode != "" && a.CityCode == upper && len(upper) == 3:
			score, matchType = 9000, MatchCityCode
		case key.city != "" && (key.city == q || key.cityBase == q):
			score, matchType = 8000, MatchCity
			if a.CityCode != "" && a.Type != "closed" {
				matchedCityCodes[a.CityCode] = true
			}
		case key.city != "" && strings.HasPrefix(key.city, q):
			score, matchType = 7000, MatchCity
		case strings.HasPrefix(key.name, q):
			score, matchType = 6500, MatchName
		case allTokensPrefixed(qTokens, key.nameTokens) && (len(qTokens) == 1 || prefixesDistinctWords(qTokens, key.nameTokens)):
			score, matchType = 5000, MatchName
		case strings.Contains(key.name, q):
			score, matchType = 4000, MatchName
		case key.city != "" && strings.Contains(key.city, q):
			score, matchType = 4000, MatchCity
		case a.IATA != "" && len(q) == 2 && strings.HasPrefix(a.IATA, upper):
			score, matchType = 3000, MatchIATA
		case a.ICAO != "" && len(upper) >= 3 && strings.HasPrefix(a.ICAO, upper):
			score, matchType = 3000, MatchICAO
		case !opts.DisableFuzzy && maxEdits > 0:
			best := maxEdits + 1
			if key.city != "" {
				best = boundedEditDistance(q, key.city, maxEdits)
			}
			if best > 0 {
				if len(qTokens) == 1 {
					for _, token := range key.nameTokens {
						if d := boundedEditDistance(q, token, maxEdits); d < best {
							best = d
						}
						if best <= 1 {
							break
						}
					}
				} else if d := multiTokenDistance(key.nameTokens); d < best {
					best = d
				}
			}
			if best <= maxEdits {
				score, matchType = 1000-float64(best)*200, MatchFuzzy
			}
		}

		if score < 0 {
			continue
		}
		scored = append(scored, scoredAirport{index: i, score: score + importance[i], matchType: matchType})
	}

	// Metro expansion: an exact city match ("new york") also pulls in the other airports
	// of that city's IATA metro code (EWR is listed under "Newark" but belongs to NYC).
	if len(matchedCityCodes) > 0 {
		pos := make(map[int]int, len(scored))
		for p, s := range scored {
			pos[s.index] = p
		}
		for code := range matchedCityCodes {
			for _, i := range cityCodeIndex[code] {
				if !passes(&airports[i]) {
					continue
				}
				score := 8000 + importance[i]
				if p, ok := pos[i]; ok {
					if scored[p].score < score {
						scored[p].score = score
						scored[p].matchType = MatchCityCode
					}
					continue
				}
				pos[i] = len(scored)
				scored = append(scored, scoredAirport{index: i, score: score, matchType: MatchCityCode})
			}
		}
	}

	sort.Slice(scored, func(x, y int) bool {
		if scored[x].score != scored[y].score {
			return scored[x].score > scored[y].score
		}
		return scored[x].index < scored[y].index
	})
	if len(scored) > opts.Limit {
		scored = scored[:opts.Limit]
	}
	return scored
}

// prefixesDistinctWords reports whether each query word starts a different name word
// ("john john" needs two "john"s). A small bipartite match: a word takes a free name
// word, or moves that word's owner to another one.
func prefixesDistinctWords(qTokens, nameTokens []string) bool {
	if len(qTokens) > len(nameTokens) {
		return false
	}
	owner := make([]int, len(nameTokens)) // name word -> query word + 1 (0 = free)
	var place func(qi int, seen []bool) bool
	place = func(qi int, seen []bool) bool {
		for ni, n := range nameTokens {
			if seen[ni] || !strings.HasPrefix(n, qTokens[qi]) {
				continue
			}
			seen[ni] = true
			if owner[ni] == 0 || place(owner[ni]-1, seen) {
				owner[ni] = qi + 1
				return true
			}
		}
		return false
	}
	for qi := range qTokens {
		if !place(qi, make([]bool, len(nameTokens))) {
			return false
		}
	}
	return true
}

func allTokensPrefixed(qTokens, nameTokens []string) bool {
	for _, t := range qTokens {
		found := false
		for _, n := range nameTokens {
			if strings.HasPrefix(n, t) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

var countryCodeRegexp = regexp.MustCompile(`^[A-Za-z]{2}$`)

// Search is a unified, ranked airport search across codes, cities and names.
//
// Ranking: exact IATA > exact ICAO > IATA city/metro code ("NYC", "LON") > exact city >
// city prefix > name prefix > name word prefix > substring > typo-tolerant match.
// Within each tier, large airports with scheduled service rank first. Matching is case-
// and accent-insensitive ("zurich" finds "Zürich"). An exact city match also returns the
// rest of the metro area, so Search("New York", nil) includes JFK, EWR and LGA.
//
// opts may be nil. The query must be at most 100 characters and contain at least
// 2 Latin letters or digits.
func Search(query string, opts *SearchOptions) ([]SearchResult, error) {
	if err := ensureSearchIndex(); err != nil {
		return nil, err
	}
	if err := checkQuery(query); err != nil {
		return nil, err
	}
	o := SearchOptions{}
	if opts != nil {
		o = *opts
	}
	if o.Limit == 0 {
		o.Limit = 10
	}
	if o.Limit < 1 || o.Limit > 100 {
		return nil, invalidf("invalid limit: must be between 1 and 100")
	}
	for _, t := range o.Types {
		if strings.TrimSpace(t) == "" {
			return nil, invalidf("invalid types: airport types must be non-empty strings")
		}
	}
	if o.CountryCode != "" {
		cc := strings.TrimSpace(o.CountryCode)
		if !countryCodeRegexp.MatchString(cc) {
			return nil, invalidf("invalid country code: expected a 2-letter code, e.g. \"GB\"")
		}
		o.CountryCode = strings.ToUpper(cc)
	}

	ranked := rankedSearch(query, o)
	results := make([]SearchResult, len(ranked))
	for i, r := range ranked {
		results[i] = SearchResult{
			Airport:   airports[r.index],
			Score:     math.Round(r.score*100) / 100,
			MatchType: r.matchType,
		}
	}
	return results, nil
}

// sortedByImportance returns the airports at the given indices, major scheduled-service
// airports first, keeping the given order for ties.
func sortedByImportance(indices []int) []Airport {
	ordered := append([]int(nil), indices...)
	sort.SliceStable(ordered, func(x, y int) bool {
		return importance[ordered[x]] > importance[ordered[y]]
	})
	result := make([]Airport, len(ordered))
	for i, idx := range ordered {
		result[i] = airports[idx]
	}
	return result
}

// GetAirportsByCity finds airports serving a city: a case- and accent-insensitive exact
// match on the city name, major scheduled-service airports first. Common former and
// alternative names are recognized ("Bombay", "Peking", "Athens", "Roma").
// Returns an empty slice when nothing matches.
//
// Some airports list the municipality they are in rather than the metro area they serve
// (EWR is "Newark"); use GetAirportsByCityCode for metro areas.
func GetAirportsByCity(city string) ([]Airport, error) {
	if err := ensureSearchIndex(); err != nil {
		return nil, err
	}
	key := normalizeText(city)
	if key == "" || utf8.RuneCountInString(city) > 100 {
		return nil, invalidf("city must be a non-empty string of at most 100 characters")
	}
	seen := map[int]bool{}
	var indices []int
	add := func(i int) {
		if !seen[i] {
			seen[i] = true
			indices = append(indices, i)
		}
	}
	for _, i := range cityIndex[key] {
		add(i)
	}
	for _, code := range cityAliases[key] {
		for _, i := range cityCodeIndex[code] {
			add(i)
		}
	}
	return sortedByImportance(indices), nil
}

// GetAirportsByCityCode finds all airports sharing an IATA city/metro code
// ("NYC" -> JFK, EWR, LGA, ...; "LON" -> LHR, LGW, STN, ...), major airports first.
// The code is case-insensitive. Returns an empty slice when nothing matches.
func GetAirportsByCityCode(cityCode string) ([]Airport, error) {
	if err := ensureSearchIndex(); err != nil {
		return nil, err
	}
	code := strings.ToUpper(strings.TrimSpace(cityCode))
	if !iataRegexp.MatchString(code) {
		return nil, invalidf("invalid city code format: provide a 3-letter code, e.g. \"NYC\"")
	}
	return sortedByImportance(cityCodeIndex[code]), nil
}
