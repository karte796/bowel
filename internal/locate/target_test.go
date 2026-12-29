package locate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/oboo/moho/internal/geo"
)

const ipipBody = "当前 IP：139.227.137.177  来自于：中国 上海 上海  联通 \n"

func TestParseExit(t *testing.T) {
	for _, c := range []struct {
		name, body string
		want       Exit
	}{
		{"trace", sampleTrace, Exit{IP: "203.0.113.7", Country: "JP", Colo: "NRT"}},
		{"ipinfo", `{"ip":"203.0.113.8","hostname":"h.example","city":"Los Angeles","region":"California","country":"US"}`,
			Exit{IP: "203.0.113.8", Country: "US", City: "Los Angeles"}},
		{"cloudflare meta", `{"hostname":"speed.cloudflare.com","clientIp":"203.0.113.9","httpProtocol":"HTTP/2","asn":13335,"colo":"LAX","country":"US","city":"Los Angeles"}`,
			Exit{IP: "203.0.113.9", Country: "US", City: "Los Angeles", Colo: "LAX"}},
		{"ip-api", `{"status":"success","country":"United States","countryCode":"US","region":"CA","city":"Los Angeles","query":"203.0.113.10"}`,
			Exit{IP: "203.0.113.10", Country: "US", City: "Los Angeles"}},
		{"ipip", ipipBody, Exit{IP: "139.227.137.177", Country: "CN", City: "上海"}},
		{"bare address", "139.227.137.177 \n", Exit{IP: "139.227.137.177"}},
		{"ipv6 text", "2605:52c0:2:5607:be24:11ff:fe49:1bc6\n", Exit{IP: "2605:52c0:2:5607:be24:11ff:fe49:1bc6"}},
	} {
		got, ok := ParseExit(c.body)
		if !ok || got != c.want {
			t.Errorf("%s: got %+v, %v; want %+v", c.name, got, ok, c.want)
		}
	}
	for _, body := range []string{"", "<!DOCTYPE html><html><head><title>Router</title></head></html>", "no address here"} {
		if got, ok := ParseExit(body); ok {
			t.Errorf("%q: read as %+v", body, got)
		}
	}
}

func TestTarget(t *testing.T) {
	for address, ok := range map[string]bool{
		"https://www.cloudflare.com/cdn-cgi/trace": true,
		"http://192.168.2.1/":                      true,
		"ftp://example.com/":                       false,
		"not a url":                                false,
		"https:///no-host":                         false,
	} {
		if _, got := NewTarget(address); got != ok {
			t.Errorf("%q: NewTarget ok = %v", address, got)
		}
	}
	router, _ := NewTarget("http://192.168.2.1/")
	if !router.LAN() || router.Host() != "192.168.2.1" {
		t.Errorf("a router's page: LAN %v, host %q", router.LAN(), router.Host())
	}
	if DefaultTarget.LAN() || DefaultTarget.Label() != "Cloudflare" {
		t.Errorf("the default: LAN %v, label %q", DefaultTarget.LAN(), DefaultTarget.Label())
	}
	if custom, _ := NewTarget("https://example.com/trace"); custom.Label() != "example.com" {
		t.Errorf("a target without a name is called by its host: %q", custom.Label())
	}
}

// TestRecordTargets: a target of the node's own is kept with its result, a
// private address makes the exit a LAN one, and the words of a text answer
// place it; a router's page, by a LAN target, is a result, and by another
// is nothing.
func TestRecordTargets(t *testing.T) {
	sh, _ := geo.FromName("上海")
	ipip, _ := NewTarget("https://myip.ipip.net")
	router, _ := NewTarget("http://192.168.2.1/")
	l := New(filepath.Join(t.TempDir(), "locations.json"))
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	r, err := l.record("wg", ipipBody, ipip)
	if err != nil || r.Place == nil || r.Place.Country != "CN" || r.Place.City != sh.City || r.Probe != ipip.URL || r.LAN {
		t.Fatalf("ipip: %+v, %v", r, err)
	}
	if !l.Stale("wg", DefaultTarget) || l.Stale("wg", ipip) {
		t.Fatal("a probe by one target is stale by another, fresh by its own")
	}
	if _, err := l.record("router", "<html>router</html>", router); err != nil {
		t.Fatal(err)
	}
	if r := New(l.path).Guess("router", ""); !r.LAN || r.Place != nil || r.IP != "192.168.2.1" || r.Probe != router.URL {
		t.Fatalf("a router's page from the file: %+v", r)
	}
	if _, err := l.record("lan", "ip=192.168.2.4\n", DefaultTarget); err != nil {
		t.Fatal(err)
	}
	if r := l.Guess("lan", ""); !r.LAN || r.Place != nil {
		t.Fatalf("a private address is a LAN exit: %+v", r)
	}
	if _, err := l.record("x", "<html>router</html>", DefaultTarget); err == nil {
		t.Fatal("a page with no address, by a target of the internet, was a result")
	}
	// An entry from before targets is one by the default.
	l.mu.Lock()
	l.cache["old"] = Result{Source: SourceProbe, IP: "203.0.113.7", At: now}
	l.mu.Unlock()
	if l.Stale("old", DefaultTarget) || !l.Stale("old", ipip) {
		t.Fatal("an entry without a target is the default's")
	}
	b, err := os.ReadFile(l.path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"probe": "https://myip.ipip.net"`) || !strings.Contains(string(b), `"lan": true`) {
		t.Fatalf("the cache keeps the target and the LAN: %s", b)
	}
}
