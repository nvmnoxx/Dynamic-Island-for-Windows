package main

// Połączenia na Discordzie po stronie Windows: szukanie okienka połączenia przychodzącego Discorda
// i klikanie w nim przycisków przez UI Automation. Do dziennika nie trafiają nazwy rozmówców.

import (
	"strings"
	"time"
	"unsafe"
)

var callCh = make(chan string, 4)

func (a *app) Call(action string) {
	select {
	case callCh <- action:
	default:
	}
}

// callWorker co chwilę sprawdza małe okna Discorda. Okienko z przyciskami odebrania i odrzucenia to
// połączenie przychodzące: wyspa dostaje callState i trzyma przyciski do kliknięcia.
func callWorker(post func(func(*island))) {
	clsid := guid{0xFF48DBA4, 0x60EF, 0x4201, [8]byte{0xAA, 0x87, 0x54, 0x10, 0x3E, 0xEF, 0x59, 0x4E}}
	var ui uintptr
	if r, _, _ := pCoCreate.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid_IUIAutomation)), uintptr(unsafe.Pointer(&ui))); !hr(r).ok() {
		logf("discord call: automation unavailable %v", hr(r))
		return
	}
	all := get(ui, IUIAutomation_CreateTrueCondition)
	var acc, dec uintptr // przyciski bieżącego okienka połączenia
	on, last := false, ""
	drop := func() {
		release(acc)
		release(dec)
		acc, dec = 0, 0
	}
	for {
		select {
		case act := <-callCh:
			el := acc
			if act == "decline" {
				el = dec
			}
			logf("discord call: %s %v", act, el != 0 && invoke(el))
			continue
		case <-time.After(700 * time.Millisecond):
		}
		a, d, who := findCall(ui, all)
		found := a != 0 && d != 0
		if found {
			drop()
			acc, dec = a, d
		} else {
			release(a)
			release(d)
		}
		if found != on || found && who != last {
			if found != on {
				logf("discord call: incoming %v", found)
			}
			if !found {
				drop()
			}
			on, last = found, who
			w := who
			post(func(is *island) { is.callState(found, w) })
		}
	}
}

// findCall szuka okienka połączenia w małych oknach Discorda: przyciski odebrania i odrzucenia
// oraz pierwszy tekst (nazwa rozmówcy). Główne okno Discorda jest duże, więc go pomija.
func findCall(ui, all uintptr) (acc, dec uintptr, who string) {
	// najpierw tylko lista okien (wspólna blokada wyliczania okien), automatyzacja już poza nią
	var wins []uintptr
	enumCallback(func(w uintptr) bool {
		if v, _, _ := pIsWindowVisible.Call(w); v == 0 || cloaked(w) || !strings.HasPrefix(exeOf(w), "discord") {
			return true
		}
		var r rect
		pGetWindowRect.Call(w, uintptr(unsafe.Pointer(&r)))
		if r.r-r.l <= 700 && r.b-r.t <= 700 && r.r-r.l >= 120 && len(wins) < 8 {
			wins = append(wins, w)
		}
		return true
	})()
	for _, w := range wins {
		if acc, dec, who = callIn(ui, all, w); acc != 0 {
			return
		}
	}
	return 0, 0, ""
}

// callIn szuka w jednym oknie przycisków odebrania i odrzucenia.
func callIn(ui, all, w uintptr) (acc, dec uintptr, who string) {
	var root, arr uintptr
	if !com(ui, IUIAutomation_ElementFromHandle, w, uintptr(unsafe.Pointer(&root))).ok() || root == 0 {
		return
	}
	com(root, IUIAutomationElement_FindAll, 4, all, uintptr(unsafe.Pointer(&arr)))
	release(root)
	if arr == 0 {
		return
	}
	defer release(arr)
	var btns []uintptr
	var names []string
	text := ""
	for i, n := int32(0), getInt32(arr, IUIAutomationElementArray_Length); i < n && i < 300; i++ {
		var el uintptr
		if !com(arr, IUIAutomationElementArray_GetElement, uintptr(i), uintptr(unsafe.Pointer(&el))).ok() || el == 0 {
			continue
		}
		name := strings.TrimSpace(getBSTR(el, IUIAutomationElement_CurrentName))
		switch getInt32(el, IUIAutomationElement_CurrentControlType) {
		case 50000: // przycisk
			if name != "" && getInt32(el, IUIAutomationElement_CurrentIsEnabled) != 0 {
				btns, names = append(btns, el), append(names, name)
				continue
			}
		case 50020: // tekst: pierwszy krótki to zwykle nazwa rozmówcy
			if text == "" && name != "" && len([]rune(name)) <= 40 && !hasAny(strings.ToLower(name), callAccept) && !hasAny(strings.ToLower(name), callDecline) {
				text = name
			}
		}
		release(el)
	}
	a, d := callButtons(names)
	for i, b := range btns {
		if i != a && i != d {
			release(b)
		}
	}
	if a < 0 || d < 0 {
		if a >= 0 {
			release(btns[a])
		}
		if d >= 0 {
			release(btns[d])
		}
		return 0, 0, ""
	}
	return btns[a], btns[d], text
}
