package settings

import (
	"encoding/json"
	"testing"
)

// TestLocateTargets: the two settings travel as JSON, a clone doesn't share
// the map, and only http(s) addresses are kept.
func TestLocateTargets(t *testing.T) {
	s := Defaults.Clone()
	if s.LocateTarget != "" || s.NodeLocateTargets != nil {
		t.Fatalf("defaults: %q %v", s.LocateTarget, s.NodeLocateTargets)
	}
	s.LocateTarget = "https://ipinfo.io/json"
	s.NodeLocateTargets = map[string]string{"WireGuard‹p": "http://192.168.2.1/"}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if back.LocateTarget != s.LocateTarget || back.NodeLocateTargets["WireGuard‹p"] != "http://192.168.2.1/" {
		t.Fatalf("after JSON: %q %v", back.LocateTarget, back.NodeLocateTargets)
	}
	c := back.Clone()
	c.NodeLocateTargets["WireGuard‹p"] = "https://myip.ipip.net"
	if back.NodeLocateTargets["WireGuard‹p"] != "http://192.168.2.1/" {
		t.Error("Clone shares the map")
	}
	if err := back.Validate(); err != nil {
		t.Error(err)
	}
	back.LocateTarget = "ftp://example.com/"
	if back.Validate() == nil {
		t.Error("a default that isn't http(s) was kept")
	}
	back.LocateTarget = ""
	back.NodeLocateTargets["WireGuard‹p"] = "192.168.2.1"
	if back.Validate() == nil {
		t.Error("a node's site without a scheme was kept")
	}
	// A file from before the settings has neither, and reads as neither.
	old, err := Decode([]byte(`{"language":"zh"}`))
	if err != nil || old.LocateTarget != "" || old.NodeLocateTargets != nil {
		t.Fatalf("an old file: %+v %v", old, err)
	}
}
