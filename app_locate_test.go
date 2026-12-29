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

// TestNodeDelayByTheOneRouteThatUsesIt: a node one route alone uses shows
// that route's main site as what its delay was measured on; a node several
// or none use keeps the default route's.
func TestNodeDelayByTheOneRouteThatUsesIt(t *testing.T) {
	a, n := routingApp(t, nil)
	hk, jp, us := n["HK"].Name, n["JP"].Name, n["US"].Name
	var home string
	if err := a.updateSettings(func(s *settings.Settings) {
		home = s.Routing.AddGroup(s.Rules, "家")
		s.Routing.SetStrategy(home, routes.ModeFixed, jp)
		s.Routing.SetStrategy(routes.Default, routes.ModeFixed, hk)
		s.RouteTargets = map[string][]routes.Target{home: {{Name: "Router", URL: "http://192.168.2.1/"}}}
	}); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	byName := map[string]NodeView{}
	for _, v := range a.snapshot().Nodes {
		byName[v.Name] = v
	}
	if got := byName[jp].DelaySite; got != "192.168.2.1" {
		t.Errorf("the home route's node: measured on %q", got)
	}
	if got := byName[hk].DelaySite; got != "cp.cloudflare.com" {
		t.Errorf("the default route's node: measured on %q", got)
	}
	if got := byName[us].DelaySite; got != "cp.cloudflare.com" {
		t.Errorf("a node no route uses: measured on %q", got)
	}
	// Several routes: the default route's again.
	if err := a.updateSettings(func(s *settings.Settings) {
		s.Routing.SetStrategy(home, routes.ModeFixed, hk)
	}); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	for _, v := range a.snapshot().Nodes {
		if v.Name == hk && v.DelaySite != "cp.cloudflare.com" {
			t.Errorf("a node two routes use: measured on %q", v.DelaySite)
		}
	}
}

// TestMCPNodesSayTheSiteOfTheDelay: what MCP and the command line answer
// names the site the delay was measured on: the node's own when no route is
// asked for, the route's main site otherwise.
func TestMCPNodesSayTheSiteOfTheDelay(t *testing.T) {
	snap := Snapshot{
		Nodes:  []NodeView{{Name: "a", Tested: true, Delay: 40, DelaySite: "192.168.2.1"}},
		Routes: []RouteView{{ID: "g2", Main: routes.Target{Name: "CF", URL: "http://cp.cloudflare.com/generate_204"}}},
	}
	if got := mcpNodes(snap, "")[0].DelaySite; got != "192.168.2.1" {
		t.Errorf("no route: %q", got)
	}
	if got := mcpNodes(snap, "g2")[0].DelaySite; got != "cp.cloudflare.com" {
		t.Errorf("a route: %q", got)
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
