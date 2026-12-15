package widget

// Oficjalne lokalne połączenie z aplikacją Discord (RPC przez potok systemowy).
// Discord mówi nim, z którego dokładnie kanału przyszła wiadomość, i otwiera ten kanał.
// Wiadomości nie są tędy czytane ani wysyłane.

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"wyspa/internal/textutil"
)

const discordRedirect = "http://localhost"

type PipeConn interface {
	Avail() (int, error) // ile bajtów czeka; błąd = połączenie zerwane
	io.ReadWriteCloser
}

type DiscordCreds struct {
	ID      string `json:"id"`
	Secret  string `json:"secret"`
	Access  string `json:"access"`
	Refresh string `json:"refresh"`
}

// discordNote to powiadomienie zgłoszone przez samego Discorda.
type DiscordNote struct {
	Title, Body, Channel, Where string
	Media, Emoji                []MediaRef // obrazki i własne emotki z wiadomości
	At                          int64
	used, paired                bool
	n                           *Notif // powiadomienie utworzone z tego zgłoszenia
}

type DiscordChannel struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Guild string `json:"guild_id"`
	Type  int    `json:"type"`
}

type SelectReq struct {
	Channel string
	Done    chan *DiscordChannel
}

type discordLink struct {
	Dial    func() (PipeConn, error)
	token   func(form url.Values) (access, refresh string, err error)
	Load    func() DiscordCreds
	Save    func(DiscordCreds)
	State   func(state, info string) // off, wait, auth, on, error
	Note    func(DiscordNote)
	Log     func(string, ...any)
	Connect chan DiscordCreds // przycisk Connect (puste ID = Disconnect)
	Sel     chan SelectReq
	nonce   int
	conn    PipeConn
	guilds  map[string]string
	backlog []rpcMsg
	retry   time.Duration
}

type rpcMsg struct {
	Cmd   string          `json:"cmd"`
	Evt   string          `json:"evt"`
	Nonce string          `json:"nonce"`
	Data  json.RawMessage `json:"data"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("%s (%d)", e.Message, e.Code) }

var ErrPipe = errors.New("connection closed")

func NewDiscordLink() *discordLink {
	return &discordLink{Connect: make(chan DiscordCreds, 2), Sel: make(chan SelectReq, 4), guilds: map[string]string{},
		token: discordToken, Log: func(string, ...any) {}, retry: 5 * time.Second}
}

func (d *discordLink) write(op uint32, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f := make([]byte, 8, 8+len(b))
	binary.LittleEndian.PutUint32(f, op)
	binary.LittleEndian.PutUint32(f[4:], uint32(len(b)))
	_, err = d.conn.Write(append(f, b...))
	return err
}

// read zwraca następną wiadomość albo nil, gdy przez czas limit nic nie przyszło.
func (d *discordLink) read(limit time.Duration) (*rpcMsg, error) {
	end := time.Now().Add(limit)
	for {
		n, err := d.conn.Avail()
		if err != nil {
			return nil, ErrPipe
		}
		if n < 8 {
			if time.Now().After(end) {
				return nil, nil
			}
			time.Sleep(20 * time.Millisecond)
			continue
		}
		h := make([]byte, 8)
		if _, err := io.ReadFull(d.conn, h); err != nil {
			return nil, ErrPipe
		}
		op, l := binary.LittleEndian.Uint32(h), binary.LittleEndian.Uint32(h[4:])
		if l > 8<<20 {
			return nil, ErrPipe
		}
		b := make([]byte, l)
		if _, err := io.ReadFull(d.conn, b); err != nil {
			return nil, ErrPipe
		}
		switch op {
		case 1:
			m := &rpcMsg{}
			if json.Unmarshal(b, m) == nil {
				return m, nil
			}
		case 2:
			e := &rpcError{}
			json.Unmarshal(b, e)
			return nil, e
		case 3:
			d.write(4, json.RawMessage(b))
		}
	}
}

// call wysyła polecenie i czeka na odpowiedź; zdarzenia z międzyczasu odkłada.
func (d *discordLink) call(cmd, evt string, args any, limit time.Duration) (json.RawMessage, error) {
	d.nonce++
	nonce := strconv.Itoa(d.nonce)
	p := map[string]any{"cmd": cmd, "nonce": nonce, "args": args}
	if evt != "" {
		p["evt"] = evt
	}
	if err := d.write(1, p); err != nil {
		return nil, ErrPipe
	}
	for end := time.Now().Add(limit); time.Now().Before(end); {
		m, err := d.read(200 * time.Millisecond)
		if err != nil {
			return nil, err
		}
		if m == nil {
			continue
		}
		if m.Nonce != nonce {
			d.backlog = append(d.backlog, *m)
			continue
		}
		if m.Evt == "ERROR" {
			e := &rpcError{}
			json.Unmarshal(m.Data, e)
			return nil, e
		}
		return m.Data, nil
	}
	return nil, errors.New("no answer from Discord")
}

// run działa przez cały czas życia programu.
func (d *discordLink) Run() {
	c, ask := d.Load(), false
	for {
		if c.ID == "" {
			d.State("off", "")
			c, ask = <-d.Connect, true
			d.Save(c)
			continue
		}
		err := d.session(&c, ask)
		var n *DiscordCreds
		if err != nil {
			d.Log("discord link: %v", err)
		}
		var re *rpcError
		switch {
		case err == nil: // nowe dane albo rozłączenie z ustawień
			c, ask = <-d.Connect, true
			d.Save(c)
			continue
		case errors.Is(err, ErrPipe) || errors.Is(err, ErrNoDiscord):
			d.State("wait", "")
		case errors.As(err, &re) && re.Code == 4000:
			d.State("error", "Discord doesn't recognize this Application ID.")
			n = &DiscordCreds{}
		default:
			d.State("error", shortErr(err))
			n = &DiscordCreds{}
		}
		if n != nil { // błąd wymagający użytkownika: czekaj na ponowne Connect
			c, ask = <-d.Connect, true
			d.Save(c)
			continue
		}
		select {
		case c = <-d.Connect:
			ask = true
			d.Save(c)
		case r := <-d.Sel:
			r.Done <- nil
		case <-time.After(d.retry):
		}
	}
}

func shortErr(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "invalid_client"):
		return "Wrong Client Secret. Copy it again."
	case strings.Contains(s, "redirect"):
		return "Add the redirect http://localhost in the OAuth2 tab."
	case strings.Contains(s, "cancel") || strings.Contains(s, "denied"):
		return "Access wasn't approved in Discord."
	}
	if len(s) > 90 {
		s = s[:90]
	}
	return s
}

var ErrNoDiscord = errors.New("Discord is not running")

func (d *discordLink) session(c *DiscordCreds, ask bool) error {
	conn, err := d.Dial()
	if err != nil {
		return ErrNoDiscord
	}
	d.conn, d.backlog = conn, nil
	for stale := true; stale; { // stare prośby nie mogą później przełączyć kanału
		select {
		case r := <-d.Sel:
			r.Done <- nil
		default:
			stale = false
		}
	}
	defer conn.Close()
	if err := d.write(0, map[string]any{"v": 1, "client_id": c.ID}); err != nil {
		return ErrPipe
	}
	ready := false
	for end := time.Now().Add(10 * time.Second); !ready; {
		m, err := d.read(500 * time.Millisecond)
		if err != nil {
			return err
		}
		ready = m != nil && m.Evt == "READY"
		if !ready && time.Now().After(end) {
			return ErrPipe
		}
	}
	user, err := d.login(c, ask)
	if err != nil {
		return err
	}
	if _, err := d.call("SUBSCRIBE", "NOTIFICATION_CREATE", map[string]any{}, 8*time.Second); err != nil {
		return err
	}
	d.State("on", user)
	d.Log("discord link: connected")
	for {
		var m *rpcMsg
		if len(d.backlog) > 0 {
			m = &d.backlog[0]
			d.backlog = d.backlog[1:]
		} else if m, err = d.read(40 * time.Millisecond); err != nil {
			return err
		}
		if m != nil && m.Evt == "NOTIFICATION_CREATE" {
			var e struct {
				Channel string          `json:"channel_id"`
				Title   string          `json:"title"`
				Body    string          `json:"body"`
				Message json.RawMessage `json:"message"`
			}
			if json.Unmarshal(m.Data, &e) == nil && e.Channel != "" {
				n := DiscordNote{Title: e.Title, Body: e.Body, Channel: e.Channel, At: time.Now().UnixMilli()}
				n.Media, n.Emoji = parseDcMedia(e.Message)
				n.Where = d.where(e.Channel)
				d.Note(n)
			}
			continue
		}
		select {
		case r := <-d.Sel:
			ch, err := d.open(r.Channel)
			if err != nil {
				d.Log("discord link: opening the channel: %v", err)
			}
			r.Done <- ch
			if errors.Is(err, ErrPipe) {
				return err
			}
		case n := <-d.Connect:
			d.Connect <- n // obsłuży run
			return nil
		default:
		}
	}
}

func (d *discordLink) login(c *DiscordCreds, ask bool) (string, error) {
	auth := func() (string, error) {
		b, err := d.call("AUTHENTICATE", "", map[string]any{"access_token": c.Access}, 10*time.Second)
		if err != nil {
			return "", err
		}
		var r struct {
			User struct {
				Name   string `json:"username"`
				Global string `json:"global_name"`
			} `json:"user"`
		}
		json.Unmarshal(b, &r)
		if r.User.Global != "" {
			return r.User.Global, nil
		}
		return r.User.Name, nil
	}
	swap := func(f url.Values) error {
		f.Set("client_id", c.ID)
		f.Set("client_secret", c.Secret)
		a, r, err := d.token(f)
		if err != nil {
			return err
		}
		c.Access, c.Refresh = a, r
		d.Save(*c)
		return nil
	}
	if c.Access != "" {
		u, err := auth()
		if err == nil || errors.Is(err, ErrPipe) {
			return u, err
		}
		if c.Refresh != "" && swap(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.Refresh}}) == nil {
			return auth()
		}
	}
	if !ask {
		return "", errors.New("Discord asks you to connect again.")
	}
	d.State("auth", "")
	b, err := d.call("AUTHORIZE", "", map[string]any{"client_id": c.ID, "scopes": []string{"rpc", "rpc.notifications.read"}}, 3*time.Minute)
	if err != nil {
		return "", err
	}
	var r struct {
		Code string `json:"code"`
	}
	json.Unmarshal(b, &r)
	if err := swap(url.Values{"grant_type": {"authorization_code"}, "code": {r.Code}, "redirect_uri": {discordRedirect}}); err != nil {
		return "", err
	}
	return auth()
}

func (d *discordLink) channel(id string) (*DiscordChannel, error) {
	b, err := d.call("GET_CHANNEL", "", map[string]any{"channel_id": id}, 4*time.Second)
	if err != nil {
		return nil, err
	}
	ch := &DiscordChannel{}
	if json.Unmarshal(b, ch) != nil || ch.ID != id {
		return nil, errors.New("channel not found")
	}
	return ch, nil
}

// where opisuje miejsce wiadomości: nazwa serwera albo rodzaj rozmowy prywatnej.
func (d *discordLink) where(id string) string {
	ch, err := d.channel(id)
	if err != nil {
		return ""
	}
	switch {
	case ch.Type == 1:
		return "Direct message"
	case ch.Type == 3:
		return "Group chat"
	case ch.Guild == "":
		return ""
	}
	if n, ok := d.guilds[ch.Guild]; ok {
		return n
	}
	b, err := d.call("GET_GUILD", "", map[string]any{"guild_id": ch.Guild}, 4*time.Second)
	if err != nil {
		return ""
	}
	var g struct {
		Name string `json:"name"`
	}
	json.Unmarshal(b, &g)
	d.guilds[ch.Guild] = g.Name
	return g.Name
}

// open przełącza Discorda na kanał i potwierdza, że to właśnie on.
func (d *discordLink) open(id string) (*DiscordChannel, error) {
	b, err := d.call("SELECT_TEXT_CHANNEL", "", map[string]any{"channel_id": id, "timeout": 5}, 7*time.Second)
	if err != nil {
		return nil, err
	}
	ch := &DiscordChannel{}
	if json.Unmarshal(b, ch) != nil || ch.ID != id {
		return nil, errors.New("Discord opened a different channel")
	}
	return ch, nil
}

func discordToken(f url.Values) (string, string, error) {
	cl := &http.Client{Timeout: 20 * time.Second}
	r, err := cl.PostForm("https://discord.com/api/oauth2/token", f)
	if err != nil {
		return "", "", errors.New("Couldn't reach discord.com.")
	}
	defer r.Body.Close()
	var t struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Err     string `json:"error"`
		Desc    string `json:"error_description"`
	}
	json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&t)
	if t.Access == "" {
		return "", "", fmt.Errorf("%s %s", t.Err, t.Desc)
	}
	return t.Access, t.Refresh, nil
}

// --- łączenie powiadomienia z Windows z kanałem zgłoszonym przez Discorda ---

func sameBody(a, b string) bool {
	if strings.TrimSpace(a) == strings.TrimSpace(b) {
		return true
	}
	x, y := []rune(textutil.Fold(plain(a))), []rune(textutil.Fold(plain(b)))
	if len(x) > len(y) {
		x, y = y, x
	}
	return len(x) > 0 && (len(x) == len(y) || len(x) >= 12) && string(y[:len(x)]) == string(x)
}

func gapMS(a, b int64) int64 { return max(a-b, b-a) }

// pickNote wybiera zgłoszenie pasujące do powiadomienia; nil, gdy nie ma pewności.
func pickNote(notes []*DiscordNote, title, body string, at int64) *DiscordNote {
	var best, second *DiscordNote
	for _, n := range notes {
		if n.used || strings.TrimSpace(n.Title) != strings.TrimSpace(title) || gapMS(n.At, at) > 20000 {
			continue
		}
		// bez liter do porównania (same emoji, obrazek) wystarczy tytuł i bliski czas
		blank := (textutil.Fold(n.Body) == "" || textutil.Fold(body) == "") && gapMS(n.At, at) < 3000
		if !sameBody(n.Body, body) && !blank {
			continue
		}
		if best == nil || gapMS(n.At, at) < gapMS(best.At, at) {
			best, second = n, best
		} else if second == nil || gapMS(n.At, at) < gapMS(second.At, at) {
			second = n
		}
	}
	if second != nil && second.Channel != best.Channel && gapMS(second.At, at)-gapMS(best.At, at) < 1500 {
		return nil // ta sama treść w dwóch miejscach prawie naraz
	}
	return best
}

// channelShown: tytuł okna nie zaprzecza, że otwarty jest kanał potwierdzony przez Discorda.
func ChannelShown(ch *DiscordChannel, window string) bool {
	parts := TitleParts(window)
	if len(parts) == 0 {
		return true
	}
	for _, p := range parts {
		if ch.Guild == "" && strings.HasPrefix(p, "#") {
			return false
		}
		if ch.Guild != "" && sameName(p, ch.Name) {
			return true
		}
	}
	return ch.Guild == ""
}
