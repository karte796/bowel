//go:build darwin && !ios && cgo

package main

/*
#cgo CFLAGS: -fblocks
#cgo LDFLAGS: -framework Cocoa -framework CoreWLAN -framework CoreLocation
#include <stdlib.h>
void bowelWiFiStart(void);
void bowelWiFiAuthorize(void);
char *bowelWiFiName(void);
char *bowelWiFiEdit(const char *);
*/
import "C"

import (
	"log"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

const wifiAvailable = true

var wifiChanges = make(chan struct{}, 1)

//export bowelWiFiChanged
func bowelWiFiChanged() {
	select {
	case wifiChanges <- struct{}{}:
	default:
	}
}

func routeSSID() string {
	var name string
	mygo.RunOnMain(func() {
		p := C.bowelWiFiName()
		if p != nil {
			name = C.GoString(p)
			C.free(unsafe.Pointer(p))
		}
	})
	return name
}

func (a *App) startWiFi() {
	if hasWiFi(a.settings.Get()) {
		C.bowelWiFiStart()
		C.bowelWiFiAuthorize()
		ssid := routeSSID()
		if len(wifiChangesFor(a.settings.Get(), ssid)) > 0 {
			if _, err := a.settings.Update(func(s *settings.Settings) { applyWiFi(s, ssid) }); err != nil {
				log.Print("BowelLocal: startup Wi-Fi routing failed: ", err)
			}
		}
	}
	go a.watchWiFi()
	bowelWiFiChanged()
}

func (a *App) watchWiFi() {
	for range wifiChanges {
		// Merge bursts while associating. No background polling or external scripts.
		timer := time.NewTimer(350 * time.Millisecond)
	wait:
		for {
			select {
			case <-wifiChanges:
				timer.Reset(350 * time.Millisecond)
			case <-timer.C:
				break wait
			}
		}
		if a.isQuitting() {
			return
		}
		if !hasWiFi(a.settings.Get()) {
			continue
		}
		ssid := routeSSID()
		if len(wifiChangesFor(a.settings.Get(), ssid)) == 0 {
			continue
		}
		var changed []string
		err := a.updateSettings(func(s *settings.Settings) {
			changed = applyWiFi(s, ssid)
		})
		if err == nil {
			for _, id := range changed {
				a.closeRoute(id)
			}
		} else {
			log.Print("BowelLocal: Wi-Fi routing failed: ", err)
		}
	}
}

func (u *UI) configureWiFi(rid string) {
	if u.draftNow(rid) != nil {
		u.setToast("请先应用或取消节点更改，再设置 Wi-Fi")
		return
	}
	q := u.policyNow(rid)
	if q.WiFiSSID == "" && !wifiEligible(q) {
		u.setToast("请先在「选定节点」中选好离开这个 Wi-Fi 后使用的节点")
		return
	}
	var save bool
	var want string
	mygo.RunOnMain(func() {
		old := C.CString(q.WiFiSSID)
		defer C.free(unsafe.Pointer(old))
		p := C.bowelWiFiEdit(old)
		if p != nil {
			defer C.free(unsafe.Pointer(p))
			want, save = C.GoString(p), true
		}
	})
	if !save {
		return
	}
	current := routeSSID()
	u.changeRouting(func(s *settings.Settings) {
		if s.ImportedRouting != "" || s.Routing.Locked(rid) {
			return
		}
		s.Routing.ChangePolicy(rid, func(p *routes.Policy) {
			if want != "" && !wifiEligible(*p) {
				return
			}
			p.WiFiSSID = want
			p.Direct = wifiDirect(want, current)
		})
	}, func() {
		u.app.closeRoute(rid)
		bowelWiFiChanged()
	})
}
