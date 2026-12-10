//go:build !windows

package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeDiscord udaje aplikację Discord po drugiej stronie potoku.
type fakeDiscord struct {
	mu    sync.Mutex
	out   bytes.Buffer
	log   []string
	dead  bool
	token string
	badID bool
	wrong bool // po poleceniu otwiera inny kanał
}

func (f *fakeDiscord) Avail() (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dead {
		return 0, errors.New("x")
	}
	return f.out.Len(), nil
}
func (f *fakeDiscord) Read(b []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.out.Read(b)
}
func (f *fakeDiscord) Close() error { return nil }
func (f *fakeDiscord) push(op uint32, v any) {
	b, _ := json.Marshal(v)
	h := make([]byte, 8)
	binary.LittleEndian.PutUint32(h, op)
	binary.LittleEndian.PutUint32(h[4:], uint32(len(b)))
	f.out.Write(h)
	f.out.Write(b)
}
func (f *fakeDiscord) notify(ch, title, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.push(1, map[string]any{"cmd": "DISPATCH", "evt": "NOTIFICATION_CREATE", "data": map[string]any{"channel_id": ch, "title": title, "body": body, "message": map[string]any{"id": "1"}}})
}
func (f *fakeDiscord) Write(b []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if binary.LittleEndian.Uint32(b) == 0 {
		if f.badID {
			f.push(2, map[string]any{"code": 4000, "message": "Invalid Client ID"})
		} else {
			f.push(1, map[string]any{"cmd": "DISPATCH", "evt": "READY", "data": map[string]any{"v": 1}})
		}
		return len(b), nil
	}
	var m struct {
		Cmd, Evt, Nonce string
		Args            map[string]any
	}
	json.Unmarshal(b[8:], &m)
	f.log = append(f.log, m.Cmd)
	var d any = map[string]any{}
	evt := ""
	id, _ := m.Args["channel_id"].(string)
	ch := map[string]any{"id": id, "name": "general", "guild_id": "g" + id, "type": 0}
	if id == "dm" {
		ch = map[string]any{"id": id, "type": 1}
	}
	switch m.Cmd {
	case "AUTHENTICATE":
		d = map[string]any{"user": map[string]any{"username": "tester"}}
		if m.Args["access_token"] != f.token {
			evt, d = "ERROR", map[string]any{"code": 4009, "message": "Invalid OAuth2 access token"}
		}
	case "AUTHORIZE":
		d = map[string]any{"code": "kod"}
	case "GET_CHANNEL":
		d = ch
	case "SELECT_TEXT_CHANNEL":
		if f.wrong {
			ch["id"] = "inny"
		}
		d = ch
	case "GET_GUILD":
		d = map[string]any{"name": "Server " + m.Args["guild_id"].(string)}
	}
	f.push(1, map[string]any{"cmd": m.Cmd, "evt": evt, "nonce": m.Nonce, "data": d})
	return len(b), nil
}

func TestDiscordLink(t *testing.T) {
	f := &fakeDiscord{token: "nowy"}
	d := newDiscordLink()
	d.retry = 50 * time.Millisecond
	var mu sync.Mutex
	var saved discordCreds
	states := make(chan string, 50)
	notes := make(chan discordNote, 10)
	var forms []string
	d.dial = func() (pipeConn, error) { return f, nil }
	d.load = func() discordCreds { return discordCreds{} }
	d.save = func(c discordCreds) { mu.Lock(); saved = c; mu.Unlock() }
	d.state = func(s, i string) { states <- s + ":" + i }
	d.note = func(n discordNote) { notes <- n }
	d.token = func(v url.Values) (string, string, error) {
		forms = append(forms, v.Get("grant_type")+"/"+v.Get("client_secret"))
		return "nowy", "odnowienie", nil
	}
	want := func(s string) {
		t.Helper()
		for {
			select {
			case g := <-states:
				if g == s {
					return
				}
			case <-time.After(3 * time.Second):
				t.Fatal("brak stanu ", s)
			}
		}
	}
	go d.run()
	want("off:")
	d.connect <- discordCreds{ID: "123", Secret: "tajne"}
	want("auth:")
	want("on:tester")
	if len(forms) != 1 || forms[0] != "authorization_code/tajne" {
		t.Fatal(forms)
	}
	mu.Lock()
	if saved.Access != "nowy" || saved.Refresh != "odnowienie" {
		t.Fatal(saved)
	}
	mu.Unlock()
	f.notify("7", "Kuba (#general)", "hej")
	f.notify("dm", "Kuba", "priv")
	if n := <-notes; n.Channel != "7" || n.Where != "Server g7" {
		t.Fatal(n)
	}
	if n := <-notes; n.Channel != "dm" || n.Where != "Direct message" {
		t.Fatal(n)
	}
	r := selectReq{"7", make(chan *discordChannel, 1)}
	d.sel <- r
	if c := <-r.done; c == nil || c.ID != "7" {
		t.Fatal("wybór kanału")
	}
	f.mu.Lock()
	f.wrong = true
	f.mu.Unlock()
	r = selectReq{"8", make(chan *discordChannel, 1)}
	d.sel <- r
	if c := <-r.done; c != nil {
		t.Fatal("inny kanał uznany za właściwy")
	}
	// Discord uruchomiony ponownie: łączy się sam, bez pytania
	f.mu.Lock()
	f.dead = true
	f.mu.Unlock()
	want("wait:")
	f.mu.Lock()
	f.dead = false
	f.mu.Unlock()
	want("on:tester")
	d.connect <- discordCreds{}
	want("off:")
	mu.Lock()
	if saved.ID != "" {
		t.Fatal("rozłączenie nie usunęło danych")
	}
	mu.Unlock()
	f.mu.Lock()
	f.badID = true
	f.mu.Unlock()
	d.connect <- discordCreds{ID: "9", Secret: "x"}
	want("error:Discord doesn't recognize this Application ID.")
}

func TestDiscordRefresh(t *testing.T) {
	f := &fakeDiscord{token: "nowy"}
	d := newDiscordLink()
	on := make(chan string, 9)
	d.dial = func() (pipeConn, error) { return f, nil }
	d.load = func() discordCreds { return discordCreds{ID: "1", Secret: "s", Access: "stary", Refresh: "r"} }
	d.save = func(discordCreds) {}
	d.state = func(s, i string) { on <- s }
	d.token = func(v url.Values) (string, string, error) {
		if v.Get("grant_type") != "refresh_token" || v.Get("refresh_token") != "r" {
			t.Error(v)
		}
		return "nowy", "r2", nil
	}
	go d.run()
	select {
	case s := <-on:
		if s != "on" {
			t.Fatal(s)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("brak połączenia")
	}
	f.mu.Lock()
	if strings.Contains(strings.Join(f.log, " "), "AUTHORIZE") {
		t.Fatal("niepotrzebne pytanie o zgodę")
	}
	f.mu.Unlock()
}

// Ta sama osoba pisze na dwóch serwerach i prywatnie: każda wiadomość ma trafić do swojego kanału.
func TestExactRouting(t *testing.T) {
	const D = "com.squirrel.Discord.Discord"
	is, _ := mk()
	now := is.now
	add := func(id int64, title, body string, dt int64) *notif {
		n := &notif{ID: id, App: D, AppName: "Discord", Title: title, Body: body, At: now + dt, Chat: true}
		is.addNotif(n, false)
		return n
	}
	ev := func(ch, title, body string, dt int64) {
		is.discordEvent(discordNote{Title: title, Body: body, Channel: ch, Where: "S" + ch, At: now + dt})
	}
	a := add(1, "Kuba (#general)", "gramy?", 0) // powiadomienie przed zgłoszeniem
	ev("B", "Kuba (#general)", "masz chwilę?", 300)
	if a.Channel != "" {
		t.Fatal("złe dopasowanie", a.Channel)
	}
	ev("A", "Kuba (#general)", "gramy?", 100)
	b := add(2, "Kuba (#general)", "masz chwilę?", 400)
	ev("P", "Kuba", "gramy?", 500)
	p := add(3, "Kuba", "gramy?", 600)
	// pozostałe pokazał już sam Discord, więc Windows ich nie dubluje
	if a.Channel != "A" || len(is.notifs) != 3 {
		t.Fatal(a.Channel, len(is.notifs))
	}
	for _, n := range is.notifs {
		if want := map[string]string{"Kuba (#general)|gramy?": "A", "Kuba (#general)|masz chwilę?": "B", "Kuba|gramy?": "P"}[n.Title+"|"+n.Body]; n.Channel != want {
			t.Fatal(n.Title, n.Body, n.Channel)
		}
	}
	_, _ = b, p
	dn := []*discordNote{{Title: "Ola (#general)", Body: "hej", Channel: "X", At: now}, {Title: "Ola (#general)", Body: "hej", Channel: "Y", At: now + 200}}
	if d := pickNote(dn, "Ola (#general)", "hej", now+100); d != nil {
		t.Fatal("niejednoznaczne, a wybrano", d.Channel)
	}
	if s := add(5, "Kuba (#general)", "hej", 90000); s.Channel != "" {
		t.Fatal("stare zgłoszenie")
	}
	if !toastIs("Discord\nKuba (#general)\ngramy?", "Kuba (#general)", "gramy?") || toastIs("Discord\nKuba (#general)\nmasz chwilę?", "Kuba (#general)", "gramy?") {
		t.Fatal("kliknąłby dymek innej wiadomości")
	}
	srv := &discordChannel{Name: "general", Guild: "g"}
	dm := &discordChannel{Type: 1}
	if !channelShown(srv, "(2) Discord | #general | S") || channelShown(srv, "Discord | @Kuba") || channelShown(srv, "Discord | #inny | S") ||
		!channelShown(dm, "Discord | @Kuba") || channelShown(dm, "Discord | #general | S") {
		t.Fatal("sprawdzanie tytułu okna")
	}
	if place("(3) Discord | #general | S") != place("Discord | #general | S") {
		t.Fatal("licznik nieprzeczytanych udaje zmianę rozmowy")
	}
}

func TestDiscordSettings(t *testing.T) {
	is, p := mk()
	is.hover = true
	is.openPage(pgSettings)
	at := run(is, base, .6)
	at = hit(t, is, at, "stab", 2)
	at = hit(t, is, at, "dconnect", 0)
	if is.dc.state != "error" {
		t.Fatal("puste pola")
	}
	at = hit(t, is, at, "dportal", 0)
	at = hit(t, is, at, "dfield", 1)
	is.typed("12345 6789x0123456789")
	at = hit(t, is, at, "dfield", 2)
	is.typed("abcDEF_-0123456789 \n")
	is.mouse(3000, 900)
	at = run(is, at, 2)
	if is.key.kind != vPage {
		t.Fatal("zamknęło się przy wpisywaniu")
	}
	is.keydown(0x0D, false)
	is.mouse(0, 100)
	at = run(is, at, .3)
	at = hit(t, is, at, "dconnect", 0)
	if p.log[len(p.log)-1] != "dc:1234567890123456789" || is.focused {
		t.Fatal(p.log)
	}
	is.discordState("on", "tester")
	at = run(is, at, .6)
	hit(t, is, at, "doff", 0)
	if p.log[len(p.log)-1] != "dc:" || len(is.dc.secret.txt) != 0 {
		t.Fatal("rozłączenie")
	}
}

func TestNoGuessing(t *testing.T) {
	for note, want := range map[string]bool{"Kuba": false, "Kuba (#general)": true, "Kuba (#ogólny, Tekstowe)": true, "Kuba (Ekipa)": true} {
		if onServer(note) != want {
			t.Error(note)
		}
	}
	is, _ := mk()
	at := run(is, base, .5)
	n := &notif{ID: 3, AppName: "Discord", Title: "Kuba (#general)", Body: "hej", At: is.now, Chat: true}
	is.addNotif(n, true)
	at = run(is, at, 1)
	at = hit(t, is, at, "breply", 0)
	is.replyDone(3, false, "Discord doesn't say which server this came from, so it can't be sent safely from here. Turn on Exact replies in Settings.")
	is.replyReady(3)
	if is.rep.state != "fail" || is.focused {
		t.Fatal("pozwala pisać bez znanego miejsca")
	}
	at = run(is, at, .5)
	hit(t, is, at, "rback", 0)
	if is.banner != n {
		t.Fatal("brak powrotu do wyboru")
	}
}

// Kolejne wiadomości muszą wyskakiwać, niezależnie od tego, co robi Windows.
func TestDiscordEveryMessage(t *testing.T) {
	const D = "com.squirrel.Discord.Discord"
	is, p := mk()
	at := run(is, base, .5)
	for i, body := range []string{"hej", "jesteś?", "ok", "ok", "pa"} {
		is.discordEvent(discordNote{Title: "Kuba", Body: body, Channel: "P", Where: "Direct message", At: is.now})
		at = run(is, at, .4)
		if i == 0 { // tylko pierwsze dociera też z Windows
			is.addNotif(&notif{ID: 50, App: D, AppName: "Discord", Title: "Kuba", Body: "hej", At: is.now, Chat: true}, true)
		}
		at = run(is, at, .6)
		if is.banner == nil || is.banner.Body != body {
			t.Fatal("nie pokazano", i, body)
		}
		at = run(is, at, 8)
		if is.banner != nil {
			t.Fatal("baner został")
		}
	}
	if len(is.notifs) != 5 || is.notifs[4].WinID != 50 {
		t.Fatal("zła lista", len(is.notifs))
	}
	is.mouse(0, 20)
	is.openPage(pgNotif)
	at = run(is, at, .6)
	over(t, is, "nopen", 0)
	is.wheel(-2)
	at = hit(t, is, at, "ndel", 4)
	if len(is.notifs) != 4 || p.log[len(p.log)-1] != "dismiss" {
		t.Fatal("usuwanie")
	}
	is.open = false
	// Windows pierwszy, z inaczej zapisaną treścią: jedna pozycja, treść i kanał od Discorda
	is.addNotif(&notif{ID: 60, App: D, AppName: "Discord", Title: "Ola", Body: "📷", At: is.now, Chat: true}, true)
	is.discordEvent(discordNote{Title: "Ola", Body: "Uploaded cat.png", Channel: "O", At: is.now + 100})
	if len(is.notifs) != 5 || is.notifs[0].Channel != "O" || is.notifs[0].Body != "Uploaded cat.png" {
		t.Fatal("podwójne powiadomienie", len(is.notifs))
	}
	if !sameBody("hej :smile: co tam", "hej 😄 co tam") || sameBody("hej", "nie") {
		t.Fatal("porównanie treści")
	}
	// Windows podmienia treść pod tym samym numerem: obie wiadomości zostają
	is.addNotif(&notif{ID: 70, App: "x!y", AppName: "Chat", Title: "Z", Body: "1", At: is.now, Chat: true}, true)
	is.replaced(70)
	is.addNotif(&notif{ID: 70, App: "x!y", AppName: "Chat", Title: "Z", Body: "2", At: is.now, Chat: true}, true)
	if len(is.notifs) != 7 || is.notifs[0].ID == is.notifs[1].ID {
		t.Fatal("podmiana treści", len(is.notifs))
	}
}
