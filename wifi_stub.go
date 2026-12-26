//go:build !darwin || ios || !cgo

package main

const wifiAvailable = false

func (a *App) startWiFi()          {}
func (u *UI) configureWiFi(string) {}
