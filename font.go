package main

// Niewielki czytnik fontów TrueType: kontury, metryki, kolorowe emoji (COLR v0).

import (
	"encoding/binary"
	"errors"
	"os"
)

type pt struct{ x, y float32 }

type ttf struct {
	d                      []byte
	glyf, loca, hmtx, cmap []byte
	colr, cpal             []byte
	upem                   int
	asc, desc              int
	nh, ng                 int
	longLoca               bool
	cm4, cm12              []byte
	runeCache              map[rune]uint16
}

func be16(b []byte, o int) int {
	if o < 0 || o+2 > len(b) {
		return 0
	}
	return int(binary.BigEndian.Uint16(b[o:]))
}
func bes16(b []byte, o int) int { return int(int16(be16(b, o))) }
func be32(b []byte, o int) int {
	if o < 0 || o+4 > len(b) {
		return 0
	}
	return int(binary.BigEndian.Uint32(b[o:]))
}

func loadTTF(path string) (*ttf, error) {
	d, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseTTF(d)
}

func parseTTF(d []byte) (f *ttf, err error) {
	defer func() {
		if recover() != nil {
			f, err = nil, errors.New("damaged font")
		}
	}()
	base := 0
	if len(d) < 16 {
		return nil, errors.New("empty font")
	}
	if string(d[:4]) == "ttcf" {
		base = be32(d, 12)
	}
	f = &ttf{d: d, runeCache: map[rune]uint16{}}
	n := be16(d, base+4)
	t := map[string][]byte{}
	for i := 0; i < n; i++ {
		r := base + 12 + i*16
		o, l := be32(d, r+8), be32(d, r+12)
		if o+l > len(d) {
			l = len(d) - o
		}
		if o <= len(d) && l >= 0 {
			t[string(d[r:r+4])] = d[o : o+l]
		}
	}
	f.glyf, f.loca, f.hmtx, f.cmap = t["glyf"], t["loca"], t["hmtx"], t["cmap"]
	f.colr, f.cpal = t["COLR"], t["CPAL"]
	if f.glyf == nil || f.loca == nil || f.cmap == nil || t["head"] == nil {
		return nil, errors.New("no TrueType outlines")
	}
	f.upem = be16(t["head"], 18)
	if f.upem == 0 {
		return nil, errors.New("upem=0")
	}
	f.longLoca = be16(t["head"], 50) == 1
	f.asc, f.desc = bes16(t["hhea"], 4), bes16(t["hhea"], 6)
	f.nh = be16(t["hhea"], 34)
	f.ng = be16(t["maxp"], 4)
	for i, n := 0, be16(f.cmap, 2); i < n; i++ {
		o := be32(f.cmap, 4+i*8+4)
		if o >= len(f.cmap) {
			continue
		}
		pid := be16(f.cmap, 4+i*8)
		eid := be16(f.cmap, 4+i*8+2)
		switch be16(f.cmap, o) {
		case 4:
			if pid == 0 || (pid == 3 && eid == 1) {
				f.cm4 = f.cmap[o:]
			}
		case 12:
			f.cm12 = f.cmap[o:]
		}
	}
	return f, nil
}

func (f *ttf) gid(r rune) uint16 {
	if g, ok := f.runeCache[r]; ok {
		return g
	}
	g := f.lookup(r)
	f.runeCache[r] = g
	return g
}

func (f *ttf) lookup(r rune) uint16 {
	if f.cm12 != nil {
		n := be32(f.cm12, 12)
		lo, hi := 0, n
		for lo < hi {
			m := (lo + hi) / 2
			o := 16 + m*12
			s, e := be32(f.cm12, o), be32(f.cm12, o+4)
			if int(r) < s {
				hi = m
			} else if int(r) > e {
				lo = m + 1
			} else {
				return uint16(be32(f.cm12, o+8) + int(r) - s)
			}
		}
	}
	if f.cm4 != nil && r < 0x10000 {
		sc := be16(f.cm4, 6) / 2
		for i := 0; i < sc; i++ {
			end := be16(f.cm4, 14+i*2)
			if int(r) > end {
				continue
			}
			st := be16(f.cm4, 16+sc*2+i*2)
			if int(r) < st {
				return 0
			}
			delta := be16(f.cm4, 16+sc*4+i*2)
			ro := 16 + sc*6 + i*2
			off := be16(f.cm4, ro)
			if off == 0 {
				return uint16(int(r) + delta)
			}
			g := be16(f.cm4, ro+off+(int(r)-st)*2)
			if g == 0 {
				return 0
			}
			return uint16(g + delta)
		}
	}
	return 0
}

func (f *ttf) adv(g uint16) int {
	i := int(g)
	if i >= f.nh {
		i = f.nh - 1
	}
	return be16(f.hmtx, i*4)
}

// outline dopisuje kontury glifu (odcinki) w jednostkach fontu.
func (f *ttf) outline(g uint16, depth int) [][]pt {
	if depth > 6 || int(g) >= f.ng {
		return nil
	}
	var a, b int
	if f.longLoca {
		a, b = be32(f.loca, int(g)*4), be32(f.loca, int(g)*4+4)
	} else {
		a, b = be16(f.loca, int(g)*2)*2, be16(f.loca, int(g)*2+2)*2
	}
	if b <= a || b > len(f.glyf) {
		return nil
	}
	d := f.glyf[a:b]
	nc := bes16(d, 0)
	if nc < 0 {
		var out [][]pt
		o := 10
		for {
			fl, sub := be16(d, o), be16(d, o+2)
			o += 4
			var dx, dy float32
			if fl&1 != 0 {
				if fl&2 != 0 {
					dx, dy = float32(bes16(d, o)), float32(bes16(d, o+2))
				}
				o += 4
			} else {
				if fl&2 != 0 && o+1 < len(d) {
					dx, dy = float32(int8(d[o])), float32(int8(d[o+1]))
				}
				o += 2
			}
			m := [4]float32{1, 0, 0, 1}
			q := func(i int) float32 { return float32(bes16(d, i)) / 16384 }
			switch {
			case fl&8 != 0:
				m[0] = q(o)
				m[3] = m[0]
				o += 2
			case fl&0x40 != 0:
				m[0], m[3] = q(o), q(o+2)
				o += 4
			case fl&0x80 != 0:
				m[0], m[1], m[2], m[3] = q(o), q(o+2), q(o+4), q(o+6)
				o += 8
			}
			for _, c := range f.outline(uint16(sub), depth+1) {
				for i, p := range c {
					c[i] = pt{p.x*m[0] + p.y*m[2] + dx, p.x*m[1] + p.y*m[3] + dy}
				}
				out = append(out, c)
			}
			if fl&0x20 == 0 || o >= len(d) {
				break
			}
		}
		return out
	}
	if nc == 0 {
		return nil
	}
	ends := make([]int, nc)
	for i := range ends {
		ends[i] = be16(d, 10+i*2)
	}
	np := ends[nc-1] + 1
	o := 10 + nc*2
	o += 2 + be16(d, o)
	fl := make([]byte, 0, np)
	for len(fl) < np && o < len(d) {
		c := d[o]
		o++
		fl = append(fl, c)
		if c&8 != 0 && o < len(d) {
			for r := int(d[o]); r > 0 && len(fl) < np; r-- {
				fl = append(fl, c)
			}
			o++
		}
	}
	if len(fl) < np {
		return nil
	}
	ps := make([]pt, np)
	rd := func(short, same byte, set func(i int, v float32)) {
		v := 0
		for i := 0; i < np; i++ {
			if fl[i]&short != 0 {
				if o < len(d) {
					if fl[i]&same != 0 {
						v += int(d[o])
					} else {
						v -= int(d[o])
					}
				}
				o++
			} else if fl[i]&same == 0 {
				v += bes16(d, o)
				o += 2
			}
			set(i, float32(v))
		}
	}
	rd(2, 16, func(i int, v float32) { ps[i].x = v })
	rd(4, 32, func(i int, v float32) { ps[i].y = v })
	var out [][]pt
	s := 0
	for _, e := range ends {
		if e-s >= 2 {
			out = append(out, flattenQuad(ps[s:e+1], fl[s:e+1]))
		}
		s = e + 1
	}
	return out
}

func mid(a, b pt) pt { return pt{(a.x + b.x) / 2, (a.y + b.y) / 2} }

func flattenQuad(p []pt, fl []byte) []pt {
	n := len(p)
	st := 0
	for st < n && fl[st]&1 == 0 {
		st++
	}
	var start pt
	if st == n {
		start = mid(p[0], p[n-1])
		st = n - 1
	} else {
		start = p[st]
	}
	out := []pt{start}
	cur := start
	var ctrl pt
	have := false
	curve := func(c, e pt) {
		const N = 6
		for i := 1; i <= N; i++ {
			t := float32(i) / N
			u := 1 - t
			out = append(out, pt{u*u*cur.x + 2*u*t*c.x + t*t*e.x, u*u*cur.y + 2*u*t*c.y + t*t*e.y})
		}
		cur = e
	}
	for k := 1; k <= n; k++ {
		i := (st + k) % n
		if k == n && fl[i]&1 != 0 {
			break
		}
		if fl[i]&1 != 0 {
			if have {
				curve(ctrl, p[i])
				have = false
			} else {
				out = append(out, p[i])
				cur = p[i]
			}
		} else {
			if have {
				curve(ctrl, mid(ctrl, p[i]))
			}
			ctrl = p[i]
			have = true
			if k == n {
				break
			}
		}
	}
	if have {
		curve(ctrl, start)
	}
	return out
}

type colorLayer struct {
	g           uint16
	r, gr, b, a uint8
	fg          bool
}

// layers zwraca warstwy kolorowego glifu (COLR v0) albo nil.
func (f *ttf) layers(g uint16) []colorLayer {
	if f.colr == nil || f.cpal == nil {
		return nil
	}
	n, bo, lo := be16(f.colr, 2), be32(f.colr, 4), be32(f.colr, 8)
	a, b := 0, n
	for a < b {
		m := (a + b) / 2
		v := be16(f.colr, bo+m*6)
		if int(g) < v {
			b = m
		} else if int(g) > v {
			a = m + 1
		} else {
			first, cnt := be16(f.colr, bo+m*6+2), be16(f.colr, bo+m*6+4)
			co := be32(f.cpal, 8) + be16(f.cpal, 12)*4
			var out []colorLayer
			for i := first; i < first+cnt; i++ {
				l := colorLayer{g: uint16(be16(f.colr, lo+i*4))}
				pi := be16(f.colr, lo+i*4+2)
				if pi == 0xFFFF {
					l.fg, l.a = true, 255
				} else if o := co + pi*4; o+4 <= len(f.cpal) {
					l.b, l.gr, l.r, l.a = f.cpal[o], f.cpal[o+1], f.cpal[o+2], f.cpal[o+3]
				}
				out = append(out, l)
			}
			return out
		}
	}
	return nil
}
