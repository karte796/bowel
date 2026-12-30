package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/oboo/moho/internal/locate"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/speed"
)

// TestLocateTargetOfNode: a node's own site, else the default's, else
// Cloudflare's; one that isn't an address reads as not given.
func TestLocateTargetOfNode(t *testing.T) {
	a, n := routingApp(t, nil)
	jp, hk := n["JP"].Name, n["HK"].Name
	if got := a.locateTarget(jp).URL; got != locate.DefaultTarget.URL {
		t.Fatalf("nothing set: %q", got)
	}
	if _, err := a.settings.Update(func(s *settings.Settings) {
		s.LocateTarget = "https://ipinfo.io/json"
		s.NodeLocateTargets = map[string]string{jp: "https://myip.ipip.net"}
	}); err != nil {
		t.Fatal(err)
	}
	if got := a.locateTarget(jp).URL; got != "https://myip.ipip.net" {
		t.Errorf("the node's own: %q", got)
	}
	if got := a.locateTarget(hk).URL; got != "https://ipinfo.io/json" {
		t.Errorf("the default's: %q", got)
	}
	if _, err := a.settings.Update(func(s *settings.Settings) {
		s.NodeLocateTargets[jp] = "192.168.2.1" // as a file changed by hand
	}); err != nil {
		t.Fatal(err)
	}
	if got := a.locateTarget(jp).URL; got != "https://ipinfo.io/json" {
		t.Errorf("an address without a scheme is the default's: %q", got)
	}
}

// TestSetNodeLocateTarget: the site is kept for the node, "" takes it back
// to the default's, and an address that isn't a link is refused.
func TestSetNodeLocateTarget(t *testing.T) {
	a, n := routingApp(t, nil)
	jp := n["JP"].Name
	// A site the nodes (direct, in the test) reach at once, as relocate
	// measures the node again through it.
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("203.0.113.7\n"))
	}))
	defer site.Close()
	if err := a.setNodeLocateTarget(jp, site.URL); err != nil {
		t.Fatal(err)
	}
	if got := a.settings.Get().NodeLocateTargets[jp]; got != site.URL {
		t.Fatalf("kept: %q", got)
	}
	if err := a.setNodeLocateTarget(jp, "192.168.2.1"); err == nil {
		t.Error("an address without a scheme was taken")
	}
	if err := a.setNodeLocateTarget(jp, ""); err != nil {
		t.Fatal(err)
	}
	if _, kept := a.settings.Get().NodeLocateTargets[jp]; kept {
		t.Error("still the node's own after following the default")
	}
}

// TestNodeTestSiteIsTheNodes: a node with a site of its own shows that
// site's delay in every list it is in, whichever route asks; a node without
// one keeps the route's main site, the default route's in the node list.
func TestNodeTestSiteIsTheNodes(t *testing.T) {
	a, n := routingApp(t, nil)
	hk, jp, us := n["HK"].Name, n["JP"].Name, n["US"].Name
	var home string
	site := "https://registry.npmmirror.com/-/ping"
	if err := a.updateSettings(func(s *settings.Settings) {
		home = s.Routing.AddGroup(s.Rules, "家")
		s.Routing.SetStrategy(home, routes.ModeFixed, jp)
		s.Routing.SetStrategy(routes.Default, routes.ModeFixed, hk)
		s.RouteTargets = map[string][]routes.Target{home: {{Name: "Router", URL: "http://192.168.2.1/"}}}
		s.NodeTestTargets = map[string]string{jp: site}
	}); err != nil {
		t.Fatal(err)
	}
	a.testTarget(speed.Target{Node: jp, URL: site})
	a.readTests()
	a.refresh()
	byName := map[string]NodeView{}
	for _, v := range a.snapshot().Nodes {
		byName[v.Name] = v
	}
	wg := byName[jp]
	if wg.TestSite != site || wg.DelaySite != "registry.npmmirror.com" || !wg.Own.Tested {
		t.Errorf("the node's own site: %+v", wg)
	}
	// Whichever route asks for the node, it is its own delay.
	for _, rid := range []string{"", routes.Default, home, "ai"} {
		if on := wg.On(rid); on.DelaySite != "registry.npmmirror.com" || on.Delay != wg.Own.Delay {
			t.Errorf("On(%q): %q %d, want its own %q %d", rid, on.DelaySite, on.Delay, "registry.npmmirror.com", wg.Own.Delay)
		}
	}
	if got := byName[hk]; got.TestSite != "" || got.DelaySite != "cp.cloudflare.com" {
		t.Errorf("a node without a site: %+v", got)
	}
	if got := byName[us]; got.DelaySite != "cp.cloudflare.com" {
		t.Errorf("a node no route uses: measured on %q", got.DelaySite)
	}
	// Following the groups again is the default route's.
	if err := a.setNodeTestTarget(jp, ""); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	for _, v := range a.snapshot().Nodes {
		if v.Name == jp && (v.TestSite != "" || v.DelaySite != "cp.cloudflare.com") {
			t.Errorf("after following the groups: %+v", v)
		}
	}
	// speed.Fixed tests a fixed node's own site too.
	if err := a.setNodeTestTarget(jp, site); err != nil {
		t.Fatal(err)
	}
	px := coreProxies(t, a)
	var found bool
	for _, t := range speed.Fixed(px, a.routes(), a.settings.Get()) {
		if t.Node == jp && t.URL == site {
			found = true
		}
	}
	if !found {
		t.Errorf("Fixed doesn't test the node's own site: %+v", speed.Fixed(px, a.routes(), a.settings.Get()))
	}
}

// TestMCPNodesSayTheSiteOfTheDelay: what MCP and the command line answer
// names the site the delay was measured on: the node's own when it has one,
// whichever route is asked; the route's otherwise.
func TestMCPNodesSayTheSiteOfTheDelay(t *testing.T) {
	snap := Snapshot{
		Nodes: []NodeView{
			{Name: "own", TestSite: "http://192.168.2.1/", Own: NodeTest{Tested: true, Delay: 40}},
			{Name: "route", Routes: map[string]NodeTest{"g2": {Tested: true, Delay: 70}}},
		},
		Routes: []RouteView{{ID: "g2", Main: routes.Target{Name: "CF", URL: "http://cp.cloudflare.com/generate_204"}}},
	}
	own, byRoute := mcpNodes(snap, "g2")[0], mcpNodes(snap, "g2")[1]
	if own.DelaySite != "192.168.2.1" || *own.DelayMs != 40 {
		t.Errorf("a node's own site under a route: %+v", own)
	}
	if byRoute.DelaySite != "" || *byRoute.DelayMs != 70 {
		t.Errorf("a route's site: %+v", byRoute)
	}
}

// TestSettingsPatchReplacesMaps: a map given to update_settings replaces
// the whole map, as a list does, so an entry can be dropped by leaving it
// out; json.Unmarshal alone would have kept it.
func TestSettingsPatchReplacesMaps(t *testing.T) {
	a, n := routingApp(t, nil)
	jp, hk := n["JP"].Name, n["HK"].Name
	if _, err := a.settings.Update(func(s *settings.Settings) {
		s.NodeLocateTargets = map[string]string{jp: "https://myip.ipip.net", hk: "https://ipinfo.io/json"}
	}); err != nil {
		t.Fatal(err)
	}
	patch, err := a.settingsPatch(map[string]json.RawMessage{
		"nodeLocateTargets": json.RawMessage(`{"` + jp + `":"https://myip.ipip.net"}`),
	}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	// As update_settings applies it: to the next settings changeSettings
	// hands its edit, which starts as a clone of the old ones.
	next := a.settings.Get().Clone()
	clearMaps(reflect.ValueOf(&next).Elem(), map[string]json.RawMessage{"nodeLocateTargets": json.RawMessage(`{}`)})
	if err := json.Unmarshal(patch, &next); err != nil {
		t.Fatal(err)
	}
	if got := next.NodeLocateTargets; len(got) != 1 || got[jp] != "https://myip.ipip.net" {
		t.Errorf("the map wasn't replaced: %v", got)
	}
}
