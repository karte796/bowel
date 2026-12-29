package locate

import (
	"encoding/json"
	"net/netip"
	"net/url"
	"regexp"
	"strings"

	"github.com/oboo/moho/internal/geo"
)

// Target is the site a node's exit is measured through: what it answers
// says where the node leaves, or at least that the node reaches it. Before
// targets could be chosen every node was measured by DefaultTarget.
type Target struct {
	URL string `json:"url"`
	// Name is what the UI calls it; the host when empty.
	Name string `json:"name,omitempty"`
}

// DefaultTarget is Cloudflare's trace, which says the address it saw and
// the country and data centre it reached.
var DefaultTarget = Target{URL: "https://www.cloudflare.com/cdn-cgi/trace", Name: "Cloudflare"}

// Presets are the targets the UI offers: Cloudflare's, in three shapes, a
// JSON one, and a Chinese one that names the place in words, for a node
// that leaves by a Chinese network, where Cloudflare's would be reached by
// another way.
var Presets = []Target{
	DefaultTarget,
	{URL: "https://1.1.1.1/cdn-cgi/trace", Name: "Cloudflare 1.1.1.1"},
	{URL: "https://speed.cloudflare.com/meta", Name: "Cloudflare Meta"},
	{URL: "https://ipinfo.io/json", Name: "ipinfo.io"},
	{URL: "https://myip.ipip.net", Name: "ipip.net（国内）"},
}

// NewTarget is the target of address, ok false unless it is an http or
// https one with a host.
func NewTarget(address string) (Target, bool) {
	address = strings.TrimSpace(address)
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return Target{}, false
	}
	return Target{URL: address}, true
}

// Host is the target's host, as the UI names it: a URL's host, or the
// whole of an address that isn't one.
func (t Target) Host() string {
	if u, err := url.Parse(t.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return t.URL
}

// Label is the target's name, or its host.
func (t Target) Label() string {
	if t.Name != "" {
		return t.Name
	}
	return t.Host()
}

// LAN says the target is an address of a private network, as a router's
// own page: reached says the node leads there, and where it is isn't a
// question for the wider internet.
func (t Target) LAN() bool {
	addr, err := netip.ParseAddr(t.Host())
	return err == nil && privateAddr(addr)
}

func privateAddr(addr netip.Addr) bool {
	return addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLoopback()
}

// Exit is what a target's answer said of the node that asked it.
type Exit struct {
	IP      string // the address the site saw
	Country string // its ISO code, or its name as the site wrote it
	City    string
	Colo    string // the data centre that answered, by a trace
}

// ParseExit reads a target's answer in the order the kinds of site answer:
// a trace's key=value lines, JSON, then plain text with an address in it
// and, as ipip.net and cip.cc write, the place's name in words. ok is
// false when nothing in the body says where the node left, as a page of
// a router's own, which only says it was reached.
func ParseExit(body string) (Exit, bool) {
	if ip, loc, colo := parseTrace(body); ip != "" {
		return Exit{IP: ip, Country: strings.ToUpper(strings.TrimSpace(loc)), Colo: strings.TrimSpace(colo)}, true
	}
	if ex, ok := parseJSONExit(body); ok {
		return ex, true
	}
	return parseTextExit(body)
}

// parseJSONExit reads what ipinfo.io, speed.cloudflare.com/meta and
// ip-api.com answer, by the names each gives its fields.
func parseJSONExit(body string) (Exit, bool) {
	var m map[string]any
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		return Exit{}, false
	}
	str := func(keys ...string) string {
		for _, k := range keys {
			if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
		return ""
	}
	ex := Exit{
		IP:      str("ip", "clientIp", "query", "address"),
		Country: str("countryCode", "country_code", "country", "loc"),
		City:    str("city"),
		Colo:    str("colo"),
	}
	return ex, ex.IP != ""
}

var (
	ipv4InText = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	ipv6InText = regexp.MustCompile(`\b(?:[0-9a-fA-F]{0,4}:){2,7}[0-9a-fA-F]{0,4}\b`)
)

// parseTextExit takes the first address of a plain answer, and the place
// from its words, as "当前 IP：139.227.137.177  来自于：中国 上海 上海".
func parseTextExit(body string) (Exit, bool) {
	var ip string
	for _, line := range ipv4InText.FindAllString(body, -1) {
		if _, err := netip.ParseAddr(line); err == nil {
			ip = line
			break
		}
	}
	if ip == "" {
		for _, line := range ipv6InText.FindAllString(body, -1) {
			if a, err := netip.ParseAddr(line); err == nil && a.Is6() && !a.Is4In6() {
				ip = line
				break
			}
		}
	}
	if ip == "" {
		return Exit{}, false
	}
	ex := Exit{IP: ip}
	if p, ok := geo.FromName(body); ok {
		ex.Country, ex.City = p.Country, p.City
	}
	return ex, true
}

// placeOf is where the exit is, by what the answer said: a trace's data
// centre, the city's name, the country's code, then the words of the body.
// A city beats a country, as in FromName. ok is false when it says nothing
// the tables know.
func placeOf(ex Exit, body string) (geo.Place, bool) {
	if ex.Colo != "" {
		if p, ok := geo.FromTrace(ex.Country, ex.Colo); ok {
			return p, true
		}
	}
	if ex.City != "" {
		if p, ok := geo.FromName(ex.City); ok {
			return p, true
		}
	}
	if len(ex.Country) == 2 {
		if p, ok := geo.Country(ex.Country); ok {
			return p, true
		}
	}
	if p, ok := geo.FromName(body); ok {
		return p, true
	}
	return geo.Place{}, false
}
