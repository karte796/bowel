package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

func TestWiFiExactMatch(t *testing.T) {
	for _, tc := range []struct {
		want, current string
		direct        bool
	}{
		{"", "", false}, {"home", "", false}, {"home", "home", true},
		{"home", "Home", false}, {"home", "home ", false},
		{"home", "home-guest", false}, {"家", "家", true},
	} {
		if wifiDirect(tc.want, tc.current) != tc.direct {
			t.Errorf("%+v", tc)
		}
	}
}

func TestWiFiTransitions(t *testing.T) {
	var s settings.Settings
	const id = "wifi-test"
	p := routes.Policy{Mode: routes.ModeFixed, Fixed: "saved-node", WiFiSSID: "test-private-network"}
	s.Routing.Groups = []routes.GroupConf{
		{ID: id, Policy: p},
		{ID: "manual", Policy: routes.Policy{Direct: true}},
		{ID: "locked-test", Locked: true, Policy: p},
	}
	if len(applyWiFi(&s, p.WiFiSSID)) != 1 || !s.Routing.Groups[0].Policy.Direct {
		t.Fatal("arrival")
	}
	if len(applyWiFi(&s, p.WiFiSSID)) != 0 {
		t.Fatal("duplicate event")
	}
	if !s.Routing.Groups[1].Policy.Direct || s.Routing.Groups[2].Policy.Direct {
		t.Fatal("unrelated route changed")
	}
	portable, err := json.Marshal(settings.Portable(s))
	if err != nil || bytes.Contains(portable, []byte(p.WiFiSSID)) {
		t.Fatal("portable settings")
	}
	if len(applyWiFi(&s, "")) != 1 || s.Routing.Groups[0].Policy.Direct || s.Routing.Groups[0].Policy.Fixed != p.Fixed {
		t.Fatal("lost permission")
	}
	if len(applyWiFi(&s, "away")) != 0 {
		t.Fatal("already away")
	}
	s.ImportedRouting = "imported"
	if len(applyWiFi(&s, p.WiFiSSID)) != 0 {
		t.Fatal("imported plan")
	}
}

func TestWiFiLockAndImport(t *testing.T) {
	var s settings.Settings
	p := routes.Policy{Mode: routes.ModeFixed, Fixed: "test-node", Direct: true, WiFiSSID: "test-ssid"}
	s.Routing.Groups = []routes.GroupConf{{ID: "wifi-test", Policy: p}}
	imported := settings.KeepMachine(settings.Defaults, s)
	if q := imported.Routing.Groups[0].Policy; q.Direct || q.WiFiSSID != "" || q.Fixed != p.Fixed {
		t.Fatal("importing machine-specific state")
	}
	if !s.Routing.SetLocked("wifi-test", true) || hasWiFi(s) || s.Routing.Groups[0].Policy.Direct {
		t.Fatal("lock must disable Wi-Fi routing")
	}
}
