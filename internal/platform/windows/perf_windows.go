package windows

// Strona Wydajność po stronie Windows: liczniki PDH (procesor, karta graficzna, dyski, sieć), pamięć
// z GlobalMemoryStatusEx i miejsce na dyskach. Mierzymy tylko wtedy, gdy strona jest otwarta, a zapytanie
// PDH zamykamy, gdy przestaje być potrzebne. Nic nie jest zapisywane ani wysyłane.

import (
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"wyspa/internal/widget"
	"wyspa/internal/winapi"
)

var (
	perfWant  atomic.Bool  // strona Wydajność jest otwarta
	perfGPU   atomic.Bool  // mierzyć kartę graficzną
	perfEvery atomic.Int64 // odstęp między odczytami (ns)
)

const (
	pdhMore   = 0x800007D2     // PDH_MORE_DATA
	pdhDouble = 0x200 | 0x8000 // PDH_FMT_DOUBLE | PDH_FMT_NOCAP100
)

// pdhValue: PDH_FMT_COUNTERVALUE (status i liczba).
type pdhValue struct {
	status uint32
	_      uint32
	v      float64
}

// pdhItem: PDH_FMT_COUNTERVALUE_ITEM_W.
type pdhItem struct {
	name *uint16
	val  pdhValue
}

type pdhQuery struct {
	q                        uintptr
	cpu, procs, idle, dr, dw uintptr
	rx, tx                   uintptr
	gpu, gmem                uintptr
	gpuOn                    bool
}

func openPerf(gpu bool) *pdhQuery {
	var q uintptr
	if r, _, _ := winapi.PPdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&q))); r != 0 {
		winapi.Logf("perf: PdhOpenQuery %#x", r)
		return nil
	}
	p := &pdhQuery{q: q, gpuOn: gpu}
	add := func(path string) uintptr {
		var c uintptr
		if r, _, _ := winapi.PPdhAddCounter.Call(q, uintptr(unsafe.Pointer(winapi.U16(path))), 0, uintptr(unsafe.Pointer(&c))); r != 0 {
			winapi.Logf("perf: counter %s: %#x", path, r)
			return 0
		}
		return c
	}
	// „Processor Utility” pokazuje to samo co Menedżer zadań; starsze systemy mają tylko „Processor Time”
	if p.cpu = add(`\Processor Information(_Total)\% Processor Utility`); p.cpu == 0 {
		p.cpu = add(`\Processor(_Total)\% Processor Time`)
	}
	p.procs = add(`\System\Processes`)
	p.idle = add(`\PhysicalDisk(_Total)\% Idle Time`)
	p.dr = add(`\PhysicalDisk(_Total)\Disk Read Bytes/sec`)
	p.dw = add(`\PhysicalDisk(_Total)\Disk Write Bytes/sec`)
	p.rx = add(`\Network Interface(*)\Bytes Received/sec`)
	p.tx = add(`\Network Interface(*)\Bytes Sent/sec`)
	if gpu {
		p.gpu = add(`\GPU Engine(*engtype_3D)\Utilization Percentage`)
		p.gmem = add(`\GPU Adapter Memory(*)\Dedicated Usage`)
	}
	winapi.PPdhCollect.Call(q) // liczniki „na sekundę” liczą się z dwóch odczytów
	return p
}

func (p *pdhQuery) close() { winapi.PPdhCloseQuery.Call(p.q) }

func (p *pdhQuery) val(c uintptr) (float64, bool) {
	if c == 0 {
		return 0, false
	}
	var v pdhValue
	if r, _, _ := winapi.PPdhValue.Call(c, pdhDouble, 0, uintptr(unsafe.Pointer(&v))); r != 0 || v.status > 1 {
		return 0, false
	}
	return v.v, true
}

// arr: licznik z gwiazdką, po jednej wartości na wystąpienie (np. kartę sieciową).
func (p *pdhQuery) arr(c uintptr, f func(name string, v float64)) bool {
	if c == 0 {
		return false
	}
	var size, n uint32
	if r, _, _ := winapi.PPdhArray.Call(c, pdhDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&n)), 0); uint32(r) != pdhMore || size == 0 {
		return false
	}
	buf := make([]uint64, (size+7)/8)
	if r, _, _ := winapi.PPdhArray.Call(c, pdhDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
		return false
	}
	for _, it := range unsafe.Slice((*pdhItem)(unsafe.Pointer(&buf[0])), n) {
		if it.val.status <= 1 {
			f(wstr(it.name), it.val.v)
		}
	}
	runtime.KeepAlive(buf)
	return true
}

func wstr(p *uint16) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), n*2)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

// adapterOf: z nazwy silnika karty („pid_12_luid_0x0_0x1A_phys_0_eng_0_engtype_3D”) sama karta.
func adapterOf(inst string) string {
	if i := strings.Index(inst, "luid_"); i >= 0 {
		inst = inst[i:]
		if j := strings.Index(inst, "_eng_"); j >= 0 {
			return inst[:j]
		}
	}
	return inst
}

func (p *pdhQuery) sample() widget.PerfSample {
	winapi.PPdhCollect.Call(p.q)
	s := widget.PerfSample{GPU: -1, Threads: runtime.NumCPU()}
	if v, ok := p.val(p.cpu); ok {
		s.CPU = float32(min(v, 100))
	}
	if v, ok := p.val(p.procs); ok {
		s.Procs = int(v)
	}
	if v, ok := p.val(p.idle); ok {
		s.Disk = float32(max(0, min(100, 100-v)))
	}
	s.DiskR, _ = p.val(p.dr)
	s.DiskW, _ = p.val(p.dw)
	p.arr(p.rx, func(_ string, v float64) { s.NetRx += v })
	p.arr(p.tx, func(_ string, v float64) { s.NetTx += v })
	if p.gpu != 0 {
		// jak Menedżer zadań: silniki 3D jednej karty zsumowane, pokazana najbardziej zajęta karta
		per := map[string]float64{}
		if p.arr(p.gpu, func(n string, v float64) { per[adapterOf(n)] += v }) {
			s.GPU = 0
			for _, v := range per {
				s.GPU = max(s.GPU, float32(min(v, 100)))
			}
		}
		p.arr(p.gmem, func(_ string, v float64) { s.GPUMem += uint64(v) })
	}
	var m struct {
		size, load                                  uint32
		total, avail, pageT, pageA, virT, virA, ext uint64
	}
	m.size = uint32(unsafe.Sizeof(m))
	if r, _, _ := winapi.PGlobalMemStatus.Call(uintptr(unsafe.Pointer(&m))); r != 0 {
		s.RAMTotal, s.RAMUsed = m.total, m.total-min(m.avail, m.total)
	}
	t, _, _ := winapi.PGetTickCount64.Call()
	s.Uptime = time.Duration(t) * time.Millisecond
	return s
}

// drives: dyski lokalne (bez wymiennych i sieciowych) z wolnym miejscem.
func drives() []widget.PerfDrive {
	buf := make([]uint16, 512)
	n, _, _ := winapi.PGetLogicalDrives.Call(uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	if n == 0 || int(n) > len(buf) {
		return nil
	}
	var out []widget.PerfDrive
	start := 0
	for i := 0; i < int(n); i++ {
		if buf[i] != 0 {
			continue
		}
		root := syscall.UTF16ToString(buf[start:i])
		start = i + 1
		if root == "" {
			continue
		}
		p := winapi.U16(root)
		if t, _, _ := winapi.PGetDriveType.Call(uintptr(unsafe.Pointer(p))); t != 3 { // DRIVE_FIXED
			continue
		}
		var free, total, totalFree uint64
		if r, _, _ := winapi.PGetDiskFreeSpace.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&totalFree))); r == 0 || total == 0 {
			continue
		}
		out = append(out, widget.PerfDrive{Name: strings.TrimSuffix(root, `\`), Free: totalFree, Total: total})
	}
	return out
}

// perfWorker mierzy co PerfEvery, gdy strona jest otwarta; po 20 s bez strony zamyka zapytanie.
func perfWorker(post func(func(*widget.Island))) {
	var q *pdhQuery
	var seen, drvAt time.Time
	var drv []widget.PerfDrive
	for {
		if !perfWant.Load() {
			if q != nil && time.Since(seen) > 20*time.Second {
				q.close()
				q = nil
			}
			time.Sleep(250 * time.Millisecond)
			continue
		}
		seen = time.Now()
		if q != nil && q.gpuOn != perfGPU.Load() {
			q.close()
			q = nil
		}
		if q == nil {
			if q = openPerf(perfGPU.Load()); q == nil {
				time.Sleep(5 * time.Second)
				continue
			}
			time.Sleep(400 * time.Millisecond)
		}
		s := q.sample()
		if time.Since(drvAt) > 10*time.Second {
			drvAt, drv = time.Now(), drives()
		}
		s.Drives = drv
		post(func(is *widget.Island) { is.SetPerf(s) })
		// czekaj w krótkich krokach, żeby zamknięcie strony nie czekało na cały odstęp
		for end := time.Now().Add(time.Duration(perfEvery.Load())); time.Now().Before(end) && perfWant.Load(); {
			time.Sleep(100 * time.Millisecond)
		}
	}
}
