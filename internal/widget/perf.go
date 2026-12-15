package widget

// Strona „Wydajność”: obciążenie procesora, karty graficznej, pamięci, dysków i sieci oraz miejsce na
// dyskach, z wykresem z ostatniej minuty. Platforma mierzy tylko wtedy, gdy strona jest otwarta
// (WantPerf), co PerfEvery; nic nie jest zapisywane ani wysyłane.

import (
	"fmt"
	"time"

	"wyspa/internal/gfx"
)

// PerfSample: jeden odczyt od platformy. Wartości ujemne = brak danych.
type PerfSample struct {
	CPU      float32 // procent
	Threads  int     // wątki procesora
	Procs    int     // liczba procesów
	Uptime   time.Duration
	GPU      float32 // procent (najbardziej zajęty silnik 3D), <0 brak
	GPUMem   uint64  // zajęta pamięć karty
	RAMUsed  uint64
	RAMTotal uint64
	Disk     float32 // aktywność dysków, procent
	DiskR    float64 // bajty na sekundę
	DiskW    float64
	NetRx    float64 // bajty na sekundę
	NetTx    float64
	Drives   []PerfDrive
}

type PerfDrive struct {
	Name        string // np. C:
	Free, Total uint64
}

type perfCfg struct {
	Every int  `json:"co_ile"`  // sekundy między odczytami (1–5)
	Bytes bool `json:"bajty"`   // sieć w MB/s zamiast Mb/s
	Off   bool `json:"bez_gpu"` // nie mierz karty graficznej (licznik GPU bywa kosztowny)
}

type perfState struct {
	now  PerfSample
	ok   bool  // jest pierwszy odczyt
	at   int64 // kiedy przyszedł ostatni (is.Now)
	hist [7][]float32
}

const (
	perfW    = 600
	perfKeep = 60 // tyle odczytów na wykresie
	perfM    = 18 // margines
	perfGap  = 8
	perfCH   = 104 // wysokość karty
	perfTop  = 18
)

// indeksy historii
const (
	hCPU = iota
	hGPU
	hRAM
	hDisk
	hRx
	hTx
)

// WantPerf: czy platforma ma teraz mierzyć (strona Wydajność otwarta).
func (is *Island) WantPerf() bool { return is.open && is.Cfg.Page == pgPerf && is.tabOn(pgPerf) }

// PerfEvery: odstęp między odczytami.
func (is *Island) PerfEvery() time.Duration {
	return time.Duration(min(max(is.Cfg.Perf.Every, 1), 5)) * time.Second
}

// PerfGPU: czy mierzyć kartę graficzną.
func (is *Island) PerfGPU() bool { return !is.Cfg.Perf.Off }

// SetPerf: nowy odczyt; po dłuższej przerwie wykres zaczyna się od nowa.
func (is *Island) SetPerf(s PerfSample) {
	p := &is.perf
	if p.ok && is.Now-p.at > 15000 {
		p.hist = [7][]float32{}
	}
	p.now, p.ok, p.at = s, true, is.Now
	ram := float32(0)
	if s.RAMTotal > 0 {
		ram = float32(s.RAMUsed) / float32(s.RAMTotal)
	}
	vals := [...]float32{s.CPU / 100, max(s.GPU, 0) / 100, ram, s.Disk / 100, float32(s.NetRx), float32(s.NetTx)}
	for i, v := range vals {
		h := append(p.hist[i], v)
		if len(h) > perfKeep {
			h = h[len(h)-perfKeep:]
		}
		p.hist[i] = h
	}
}

func (is *Island) perfPageH() float32 { return perfTop + 2*perfCH + perfGap + perfTop + 50 }

// gbSize: rozmiar w GB (albo TB) z jedną cyfrą po przecinku dla małych liczb.
func gbSize(n uint64) string {
	g := float64(n) / (1 << 30)
	switch {
	case g >= 1000:
		return fmt.Sprintf("%.1f TB", g/1024)
	case g >= 100:
		return fmt.Sprintf("%.0f GB", g)
	}
	return fmt.Sprintf("%.1f GB", g)
}

// fmtRate: prędkość w bajtach (KB/s, MB/s) albo w bitach (Kb/s, Mb/s); osobno liczba i jednostka.
func fmtRate(bps float64, bits bool) (string, string) {
	u := []string{"B/s", "KB/s", "MB/s", "GB/s"}
	if bits {
		bps *= 8
		u = []string{"b/s", "Kb/s", "Mb/s", "Gb/s"}
	}
	i := 0
	for bps >= 1000 && i < len(u)-1 {
		bps /= 1000
		i++
	}
	if bps >= 100 || i == 0 {
		return fmt.Sprintf("%.0f", bps), u[i]
	}
	return fmt.Sprintf("%.1f", bps), u[i]
}

func fmtUptime(d time.Duration) string {
	h := int(d.Hours())
	if h >= 24 {
		return fmt.Sprintf(Tr("%d d %d h"), h/24, h%24)
	}
	return fmt.Sprintf(Tr("%d h %d min"), h, int(d.Minutes())%60)
}

// perfMax: największa wartość historii (do skali wykresu sieci), co najmniej lo.
func perfMax(h []float32, lo float32) float32 {
	m := lo
	for _, v := range h {
		m = max(m, v)
	}
	return m
}

func scaled(h []float32, by float32) []float32 {
	out := make([]float32, len(h))
	for i, v := range h {
		out[i] = v / by
	}
	return out
}

// perfCard: karta z tytułem, dużą wartością, dwiema liniami szczegółów po prawej i wykresem.
func perfCard(c *gfx.Canvas, x, y, w float32, title, big, unit string, sub [2]string, hist []float32, col, valCol gfx.RGB) {
	c.Rect(x, y, w, perfCH, 16, White, .06)
	c.Text(x+14, y+22, title, 12, gfx.Semi, 0, gray, 1)
	bx := x + 14 + c.Text(x+14, y+54, big, 26, gfx.Semi, 0, valCol, 1)
	if unit != "" {
		c.Text(bx+3, y+54, unit, 12, gfx.Semi, 0, valCol, .8)
	}
	for i, s := range sub {
		if s != "" {
			c.Text(x+w-14, y+38+float32(i)*16, s, 10.5, gfx.Reg, 1, gray, 1)
		}
	}
	c.Spark(x+10, y+64, w-20, perfCH-74, hist, perfKeep, col, 1)
}

func (is *Island) pagePerf(c *gfx.Canvas) {
	p := &is.perf
	s := p.now
	cw := (float32(perfW) - 2*perfM - 2*perfGap) / 3
	col := func(i int) float32 { return perfM + float32(i)*(cw+perfGap) }
	y0, y1 := float32(perfTop), float32(perfTop+perfCH+perfGap)
	pct := func(v float32) (string, gfx.RGB) {
		if !p.ok || v < 0 {
			return "–", White
		}
		if v >= 90 {
			return fmt.Sprintf("%d%%", int(v+.5)), red
		}
		return fmt.Sprintf("%d%%", int(v+.5)), White
	}
	// procesor
	v, vc := pct(s.CPU)
	sub := [2]string{}
	if p.ok {
		sub = [2]string{fmt.Sprintf(Tr("Threads: %d"), s.Threads), fmt.Sprintf(Tr("Processes: %d"), s.Procs)}
		if s.Uptime > 0 {
			sub[1] = Tr("Up") + " " + fmtUptime(s.Uptime)
		}
	}
	perfCard(c, col(0), y0, cw, "CPU", v, "", sub, p.hist[hCPU], blue, vc)
	// karta graficzna
	v, vc = pct(s.GPU)
	sub = [2]string{}
	switch {
	case !p.ok:
	case is.Cfg.Perf.Off:
		sub[0] = Tr("Off in Settings")
	case s.GPU < 0:
		sub[0] = Tr("No data")
	case s.GPUMem > 0:
		sub = [2]string{Tr("Video memory"), gbSize(s.GPUMem)}
	}
	perfCard(c, col(1), y0, cw, "GPU", v, "", sub, p.hist[hGPU], green, vc)
	// pamięć
	ram := float32(-1)
	sub = [2]string{}
	if s.RAMTotal > 0 {
		ram = float32(s.RAMUsed) / float32(s.RAMTotal) * 100
		sub = [2]string{gbSize(s.RAMUsed) + " / " + gbSize(s.RAMTotal), Tr("Free") + " " + gbSize(s.RAMTotal-min(s.RAMUsed, s.RAMTotal))}
	}
	v, vc = pct(ram)
	perfCard(c, col(2), y0, cw, "RAM", v, "", sub, p.hist[hRAM], orange, vc)
	// dysk
	v, vc = pct(s.Disk)
	sub = [2]string{}
	if p.ok {
		r, ru := fmtRate(s.DiskR, false)
		wr, wu := fmtRate(s.DiskW, false)
		sub = [2]string{Tr("Read") + " " + r + " " + ru, Tr("Write") + " " + wr + " " + wu}
	}
	perfCard(c, col(0), y1, cw, Tr("Disk"), v, "", sub, p.hist[hDisk], blue, vc)
	// sieć: pobieranie i wysyłanie w dwóch wierszach, kropki w kolorach linii wykresu (jedna skala dla obu)
	big := "–"
	if p.ok {
		big = ""
	}
	top := max(perfMax(p.hist[hRx], 125000), perfMax(p.hist[hTx], 0)) * 1.15
	x := col(1)
	perfCard(c, x, y1, cw, Tr("Network"), big, "", [2]string{}, scaled(p.hist[hRx], top), green, White)
	c.Spark(x+10, y1+64, cw-20, perfCH-74, scaled(p.hist[hTx], top), perfKeep, orange, .9)
	if p.ok {
		for i, r := range []struct {
			v    float64
			name string
			cl   gfx.RGB
		}{{s.NetRx, Tr("Download"), green}, {s.NetTx, Tr("Upload"), orange}} {
			ry := y1 + 41 + float32(i)*18
			n, u := fmtRate(r.v, !is.Cfg.Perf.Bytes)
			c.Circle(x+18, ry-5, 3, r.cl, 1)
			c.Text(x+28, ry, n+" "+u, 15, gfx.Semi, 0, White, 1)
			c.Text(x+cw-14, ry, r.name, 10.5, gfx.Reg, 1, gray, 1)
		}
	}
	// miejsce na dyskach
	x = col(2)
	c.Rect(x, y1, cw, perfCH, 16, White, .06)
	c.Text(x+14, y1+22, Tr("Storage"), 12, gfx.Semi, 0, gray, 1)
	if len(s.Drives) == 0 {
		c.Text(x+14, y1+56, "–", 26, gfx.Semi, 0, White, 1)
	}
	for i, d := range s.Drives {
		if i == 3 {
			break
		}
		ry := y1 + 44 + float32(i)*22
		c.Text(x+14, ry, d.Name, 11.5, gfx.Semi, 0, White, 1)
		c.Text(x+cw-14, ry, fmt.Sprintf(Tr("%s free"), gbSize(d.Free)), 10.5, gfx.Reg, 1, gray, 1)
		f := float32(0)
		if d.Total > 0 {
			f = 1 - float32(d.Free)/float32(d.Total)
		}
		bc := blue
		if f > .9 {
			bc = red
		}
		progress(c, x+14, ry+7, cw-28, 4, f, bc)
	}
}

// perfSection: ustawienia strony Wydajność.
func (is *Island) perfSection(sw *setWin) ssec {
	pc := &is.Cfg.Perf
	return ssec{name: Tr("Performance"), icon: "perf", groups: []sgroup{{rows: []srow{
		is.showPage(pgPerf),
		{kind: rStep, title: Tr("Refresh every"), val: fmt.Sprintf(Tr("%d s"), int(is.PerfEvery()/time.Second)), act: func(s int) {
			is.Cfg.Perf.Every = min(max(int(is.PerfEvery()/time.Second)+s*2-3, 1), 5)
			is.p.Save()
		}},
		{kind: rChoice, title: Tr("Network speed"), opts: []string{"Mb/s", "MB/s"}, sel: onOff(pc.Bytes), act: func(i int) { is.Cfg.Perf.Bytes = i == 1; is.p.Save() }},
		{kind: rToggle, title: Tr("Graphics card"), desc: Tr("Measuring the graphics card costs a little more processor time"), on: !pc.Off, act: func(int) { is.Cfg.Perf.Off = !is.Cfg.Perf.Off; is.p.Save() }},
	}, note: Tr("Measured only while the Performance page is open. Nothing is saved or sent anywhere.")}}}
}
