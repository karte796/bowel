package main

import (
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// wifiDirect matches the exact network name. Missing, redacted or denied
// network information must never turn on direct routing.
func wifiDirect(want, current string) bool {
	return want != "" && current == want
}

func wifiEligible(q routes.Policy) bool {
	return !q.Follow && q.Mode == routes.ModeFixed && q.Fixed != ""
}

func hasWiFi(s settings.Settings) bool {
	if s.ImportedRouting != "" {
		return false
	}
	for _, group := range s.Routing.Groups {
		if group.Policy.WiFiSSID != "" {
			return true
		}
	}
	return false
}

func wifiChangesFor(s settings.Settings, current string) []string {
	if s.ImportedRouting != "" {
		return nil
	}
	var ids []string
	for _, g := range s.Routing.Groups {
		p := g.Policy
		if p.WiFiSSID == "" || !wifiEligible(p) || s.Routing.Locked(g.ID) || !routes.ChoosesExit(g.ID) {
			continue
		}
		if p.Direct != wifiDirect(p.WiFiSSID, current) {
			ids = append(ids, g.ID)
		}
	}
	return ids
}

func applyWiFi(s *settings.Settings, current string) []string {
	ids := wifiChangesFor(*s, current)
	for _, id := range ids {
		s.Routing.ChangePolicy(id, func(p *routes.Policy) {
			p.Direct = wifiDirect(p.WiFiSSID, current)
		})
	}
	return ids
}
