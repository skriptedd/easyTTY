package main

import "easytty/internal/ping"

// PingState is what the ping dialog shows on open.
type PingState struct {
	ping.State
	Networks []ping.Network `json:"networks"`
}

func (a *App) pinger() *ping.Monitor {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ping == nil {
		a.ping = ping.New(func(u ping.Update) { a.emit("ping:update", u) })
	}
	return a.ping
}

// PingState returns the current (or last) pool run and this PC's networks.
func (a *App) PingState() PingState {
	return PingState{State: a.pinger().State(), Networks: ping.LocalNetworks()}
}

// PingStart pings a pool (addresses, ranges, networks, names) in the
// background, once or every cfg.IntervalSec seconds; progress comes as ping:update.
func (a *App) PingStart(cfg ping.Config) (ping.State, error) {
	return a.pinger().Start(cfg)
}

// PingStop ends the running pool.
func (a *App) PingStop() { a.pinger().Stop() }

// PingPreview says how many addresses spec stands for (or what is wrong with it).
func (a *App) PingPreview(spec string) (int, error) { return ping.Count(spec) }
