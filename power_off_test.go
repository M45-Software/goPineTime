package main

import (
	"testing"
	"time"
)

func TestPowerOffRequiresFreshHold(t *testing.T) {
	now := time.Unix(100, 0)
	low := powerStatus{Percent: 1}
	press := inputEvent{Kind: inputPress, X: 120, Y: 195}
	hold := inputEvent{Kind: inputHold, X: 120, Y: 195, Held: 3 * time.Second}
	for _, state := range []updateState{firmwareConfirmed, firmwareUnavailable} {
		u := newWatchUI(state)
		u.handle(inputEvent{Kind: inputSwipeLeft}, now, state, low)
		tap := inputEvent{Kind: inputTap, X: 180, Y: 154}
		if a := u.handle(tap, now, state, low); a != actionNone || u.page != pagePowerOff {
			t.Fatal("power off prompt unavailable at low battery", state)
		}
		if a := u.handle(hold, now, state, low); a != actionNone {
			t.Fatal("stale hold powered off")
		}
		u.handle(press, now, state, low)
		if a := u.handle(hold, now.Add(2999*time.Millisecond), state, low); a != actionNone {
			t.Fatal("short hold powered off")
		}
		if a := u.handle(hold, now.Add(3*time.Second), state, low); a != actionPowerOff {
			t.Fatal("full hold did not power off", a)
		}
		if a := u.handle(hold, now.Add(4*time.Second), state, low); a != actionNone {
			t.Fatal("hold fired twice")
		}
	}
}

func TestPowerOffCancellation(t *testing.T) {
	now := time.Unix(100, 0)
	for _, kind := range []inputKind{inputRelease, inputTap, inputCancel, inputSwipeRight, inputSleep, inputWake, inputPower} {
		u := newWatchUI(firmwareConfirmed)
		u.page, u.expires = pagePowerOff, now.Add(30*time.Second)
		u.handle(inputEvent{Kind: inputPress, X: 120, Y: 195}, now, firmwareConfirmed, powerStatus{})
		if kind == inputPower {
			u.showPowerNotice()
		}
		u.handle(inputEvent{Kind: kind}, now, firmwareConfirmed, powerStatus{})
		if u.holding || ((kind == inputSwipeRight || kind == inputSleep) && u.page != pageSettings) {
			t.Fatal("did not cancel power off", kind)
		}
	}
}

func TestExpiredPowerOffHoldReturnsToSettings(t *testing.T) {
	now := time.Unix(100, 0)
	u := newWatchUI(firmwareConfirmed)
	u.page = pageSettings
	clockTap(&u, now, 180, 154)
	u.handle(inputEvent{Kind: inputPress, X: 120, Y: 195}, now.Add(28*time.Second), firmwareConfirmed, powerStatus{})
	hold := inputEvent{Kind: inputHold, X: 120, Y: 195, Held: 3 * time.Second}
	if a := u.handle(hold, now.Add(31*time.Second), firmwareConfirmed, powerStatus{}); a != actionNone || u.page != pageSettings || u.holding {
		t.Fatal("expired power off prompt accepted a hold")
	}
}

func TestPowerOffStopsWatchLoop(t *testing.T) {
	d := newScriptDisplay()
	u := newWatchUI(firmwareConfirmed)
	device := &fakeHealthDevice{}
	u.health, u.healthOptions = &healthState{device: device}, stepsEnabled
	d.steps = []scriptStep{
		{event: inputEvent{Kind: inputSwipeLeft}},
		{at: 10 * time.Millisecond, event: inputEvent{Kind: inputTap, X: 180, Y: 154}},
		{at: 20 * time.Millisecond, event: inputEvent{Kind: inputPress, X: 120, Y: 195}},
		{at: 3020 * time.Millisecond, event: inputEvent{Kind: inputHold, X: 120, Y: 195, Held: 3 * time.Second}},
		{at: 4 * time.Second, event: inputEvent{Kind: inputQuit}},
	}
	u.phoneAuto = true
	r := &fakePhoneRadio{}
	c := timeSyncController{radio: r}
	l := watchLoop{display: d, ui: &u, sync: &c, renderer: &frameRenderer{},
		now: func() time.Time { return d.now }, state: func() updateState { return firmwareConfirmed }}
	if err := l.run(); err != nil {
		t.Fatal(err)
	}
	if r.starts != 1 || r.stops != 1 || c.running || !u.phoneAuto {
		t.Fatal("shutdown should disconnect without changing the saved Bluetooth preference")
	}
	if !l.powerOff || len(d.steps) != 1 || d.vibrating || device.steps || device.stepStops != 1 {
		t.Fatal("shutdown did not exit cleanly", l.powerOff, len(d.steps), device)
	}
}

func TestPowerOffDrainsActiveRadio(t *testing.T) {
	r := &drainingTimeRadio{}
	c := timeSyncController{radio: r, running: true, phoneMode: phoneConnected}
	if !c.stopForPowerOff() || c.running || r.Busy() || c.phoneMode != phoneOff {
		t.Fatal("power off left Bluetooth running")
	}
}
