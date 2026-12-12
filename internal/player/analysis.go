package player

import (
	"math"
	"math/cmplx"
	"sync"
	"sync/atomic"
)

// The analysis of what plays, for Now Playing's analysis pane: the spectrum
// of each channel in finer bands than the visualizers', how loud each is,
// the peak, how alike the two channels are, and the low end that beats
// are found in. Measured as the song decodes, in the spectrum's chunks,
// only while something asks for it (SetAnalyzing): its ring is made then,
// so a listener who never looks at it keeps no more memory than before.

const (
	// AnBands is how many bands each channel's spectrum is in.
	AnBands = 64
	// anSlots is how many chunks the ring keeps: ~11.9 s at 44.1 kHz,
	// some 80 KB, enough history for the tempo.
	anSlots = 512
)

// analyzing is whether the streams measure the analysis.
var analyzing atomic.Bool

// SetAnalyzing starts or stops measuring the analysis of what plays.
func SetAnalyzing(on bool) { analyzing.Store(on) }

// Analysis is what was measured of a chunk of what plays.
type Analysis struct {
	// L and R are the levels of each channel's bands, low to high,
	// spaced evenly in pitch from 30 Hz to 16 kHz, 0 to 1.
	L, R [AnBands]float32
	// RmsL and RmsR are how loud each channel is, its root mean square,
	// 1 at full scale.
	RmsL, RmsR float32
	// Peak is the largest sample of either channel, 1 at full scale.
	Peak float32
	// Corr is how alike the channels are, as the correlation of their
	// samples: 1 the same (mono), 0 unrelated, -1 opposed in phase.
	Corr float32
	// Low is the low end, under 150 Hz, 0 to 1: where the beats are.
	Low float32
}

// anKeySize is how many decimated frames the pitch classes are measured over:
// after 4× decimation (~11 kHz at 44.1/48 kHz), 4096 frames resolve down to
// ~2.7 Hz a bin, covering bass roots from 65 Hz (C2) upward.
const anKeySize = 4096

// keyHalfLife is the exponential decay half-life (in seconds) of the chroma
// accumulator, so key detection adapts cleanly to mid-song modulations.
const keyHalfLife = 10.0

type keyBiquad struct {
	b0, b1, b2, a1, a2 float64
	z1, z2             float64
}

func newLowpassBiquad(fc, rate, q float64) keyBiquad {
	w0 := 2 * math.Pi * fc / rate
	cosW0 := math.Cos(w0)
	alpha := math.Sin(w0) / (2 * q)
	a0 := 1 + alpha
	return keyBiquad{
		b0: (1 - cosW0) / 2 / a0,
		b1: (1 - cosW0) / a0,
		b2: (1 - cosW0) / 2 / a0,
		a1: (-2 * cosW0) / a0,
		a2: (1 - alpha) / a0,
	}
}

func (f *keyBiquad) step(x float64) float64 {
	y := f.b0*x + f.z1
	f.z1 = f.b1*x - f.a1*y + f.z2
	f.z2 = f.b2*x - f.a2*y
	return y
}

type anSlot struct {
	chunk int64
	l, r  [AnBands]uint8
	rmsL  float32
	rmsR  float32
	peak  float32
	corr  float32
	low   float32
	// kms is the K-weighted mean square of the chunk, the channels summed,
	// as ITU-R BS.1770 weighs them for loudness.
	kms float32
}

type analyzer struct {
	mu     sync.RWMutex
	slots  []anSlot
	edges  [AnBands + 1]int
	fl, fr []complex128
	// The K-weighting of the loudness (loudMeter's filters), each
	// channel's state.
	kPre, kRLB [5]float64
	kState     [2][2][4]float64
	// The pitch classes: the mono samples decimated and gathered for the next
	// measure, its window and transform, anti-aliasing low-pass filter, song
	// tuning circular mean, and the weighted energy of each class over keyN
	// measures.
	keyAcc     []float32
	keyWin     []float32
	keyFFT     []complex128
	keyMag     []float64
	keyEx      []float64
	keyDecim   int
	keyPhase   int
	keyLP      [2]keyBiquad
	chroma     [12]float64
	bassChroma [12]float64
	keyW       float64
	bassW      float64
	keyN       int
	tuneRe     float64
	tuneIm     float64
	tuneSum    float64
	rate       int
}

func newAnalyzer(rate int) *analyzer {
	an := &analyzer{slots: make([]anSlot, anSlots), fl: make([]complex128, fftSize), fr: make([]complex128, fftSize)}
	for i := range an.slots {
		an.slots[i].chunk = -1
	}
	lo, hi := math.Log(30), math.Log(16000)
	for i := range an.edges {
		f := math.Exp(lo + (hi-lo)*float64(i)/AnBands)
		an.edges[i] = max(1, min(fftSize/2-1, int(f*fftSize/float64(rate))))
	}
	for i := 1; i < len(an.edges); i++ {
		an.edges[i] = max(an.edges[i], an.edges[i-1]+1)
	}
	km := newLoudMeter(rate, 2)
	an.kPre, an.kRLB, an.rate = km.preB, km.rlbB, rate
	an.keyAcc = make([]float32, 0, anKeySize)
	an.keyWin = make([]float32, anKeySize)
	an.keyFFT = make([]complex128, anKeySize)
	an.keyMag = make([]float64, anKeySize/2)
	an.keyEx = make([]float64, anKeySize/2)
	for i := range an.keyWin {
		an.keyWin[i] = float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(anKeySize-1)))
	}
	an.keyDecim = max(1, rate/11025)
	if an.keyDecim > 1 {
		effRate := float64(rate) / float64(an.keyDecim)
		fc := min(2400.0, 0.35*effRate)
		an.keyLP[0] = newLowpassBiquad(fc, float64(rate), 1/(2*math.Cos(math.Pi/8)))
		an.keyLP[1] = newLowpassBiquad(fc, float64(rate), 1/(2*math.Cos(3*math.Pi/8)))
	}
	return an
}

// lowBands is how many of the bands are under 150 Hz, at most.
var lowBands = int(math.Ceil(AnBands * math.Log(150.0/30) / math.Log(16000.0/30)))

// analyze measures the chunk of samples l and r, windowed by window.
func (an *analyzer) analyze(chunk int64, l, r []float32, window *[fftSize]float32) {
	var sl, sr, slr float64
	var peak float32
	for i := range fftSize {
		a, b := l[i], r[i]
		sl += float64(a * a)
		sr += float64(b * b)
		slr += float64(a * b)
		peak = max(peak, abs32(a), abs32(b))
		an.fl[i] = complex(float64(a*window[i]), 0)
		an.fr[i] = complex(float64(b*window[i]), 0)
	}
	fft(an.fl)
	fft(an.fr)
	slot := anSlot{chunk: chunk, peak: peak}
	// The loudness: each channel K-weighted, as the ear weighs it.
	var kms float64
	for c, x := range [2][]float32{l[:fftSize], r[:fftSize]} {
		st := &an.kState[c]
		for _, v := range x {
			y := kStage(&an.kRLB, &st[1], kStage(&an.kPre, &st[0], float64(v)))
			kms += y * y
		}
	}
	slot.kms = float32(kms / fftSize)
	an.pitch(l[:fftSize], r[:fftSize])
	slot.rmsL = float32(math.Sqrt(sl / fftSize))
	slot.rmsR = float32(math.Sqrt(sr / fftSize))
	if den := math.Sqrt(sl * sr); den > 1e-9 {
		slot.corr = float32(slr / den)
	}
	level := func(x []complex128, b int) float64 {
		var sum float64
		for k := an.edges[b]; k < an.edges[b+1]; k++ {
			sum += cmplx.Abs(x[k])
		}
		mag := sum / float64(an.edges[b+1]-an.edges[b]) / (fftSize / 4)
		// Tilted up a little as the bands rise, as the ear hears them.
		mag *= 1 + float64(b)/24
		db := 20 * math.Log10(mag+1e-9)
		// Measured over songs (tools/level_probe_test.go.txt): a loud
		// master's bands sit about -30 dB, at -20 a tenth of the time, a
		// quiet piece's 10 to 20 dB under; from -62 dB, so that the loud
		// sits about the middle with room over it, and the quiet shows.
		return math.Max(0, math.Min(1, (db+62)/70))
	}
	var low float64
	for b := range AnBands {
		vl, vr := level(an.fl, b), level(an.fr, b)
		slot.l[b], slot.r[b] = uint8(vl*255+0.5), uint8(vr*255+0.5)
		if b < lowBands {
			low += (vl + vr) / 2
		}
	}
	slot.low = float32(low / float64(lowBands))
	an.mu.Lock()
	an.slots[chunk%anSlots] = slot
	an.mu.Unlock()
}

// pitch decimates and gathers the chunk l, r for the pitch classes, and
// measures an HPCP-style chroma frame once it has anKeySize decimated frames.
func (an *analyzer) pitch(l, r []float32) {
	for i := range l {
		x := float64(l[i]+r[i]) / 2
		if an.keyDecim > 1 {
			x = an.keyLP[1].step(an.keyLP[0].step(x))
		}
		an.keyPhase++
		if an.keyPhase < an.keyDecim {
			continue
		}
		an.keyPhase = 0
		an.keyAcc = append(an.keyAcc, float32(x))
		if len(an.keyAcc) == anKeySize {
			an.measureChroma()
			an.keyAcc = an.keyAcc[:0]
		}
	}
}

type chromaPeak struct {
	k                  int
	freq, midi, excess float64
}

func maxRange(s []float64, lo, hi int) float64 {
	var best float64
	for i := lo; i <= hi; i++ {
		if s[i] > best {
			best = s[i]
		}
	}
	return best
}

func (an *analyzer) measureChroma() {
	for i, v := range an.keyAcc {
		an.keyFFT[i] = complex(float64(v*an.keyWin[i]), 0)
	}
	fft(an.keyFFT)
	effRate := float64(an.rate) / float64(an.keyDecim)
	const fLo = 65.0
	fHi := min(2100.0, 0.45*effRate)
	kLo := max(2, int(math.Floor(fLo*anKeySize/effRate)))
	kHi := min(anKeySize/2-3, int(math.Ceil(fHi*anKeySize/effRate)))
	if kHi <= kLo {
		return
	}
	magLo := max(0, kLo-8)
	magHi := min(anKeySize/2-1, kHi+8)
	for k := magLo; k <= magHi; k++ {
		an.keyMag[k] = cmplx.Abs(an.keyFFT[k])
	}
	var peakMag, sumMag float64
	for k := kLo; k <= kHi; k++ {
		m := an.keyMag[k]
		if m > peakMag {
			peakMag = m
		}
		sumMag += m
	}
	if peakMag < 1e-4 {
		return // silence says nothing of the key
	}
	meanMag := sumMag / float64(kHi-kLo+1)
	clear(an.keyEx[kLo : kHi+1])
	var peaks []chromaPeak
	for k := kLo; k <= kHi; k++ {
		m := an.keyMag[k]
		if m <= an.keyMag[k-1] || m < an.keyMag[k+1] {
			continue
		}
		var bgSum float64
		var bgN int
		for j := max(0, k-8); j <= k-2; j++ {
			bgSum += an.keyMag[j]
			bgN++
		}
		for j := k + 2; j <= min(anKeySize/2-1, k+8); j++ {
			bgSum += an.keyMag[j]
			bgN++
		}
		if bgN == 0 {
			continue
		}
		excess := m - bgSum/float64(bgN)
		if excess <= 0 {
			continue
		}
		a, b, c := an.keyMag[k-1], m, an.keyMag[k+1]
		delta := 0.0
		if denom := a - 2*b + c; denom < 0 {
			delta = min(max(0.5*(a-c)/denom, -0.5), 0.5)
		}
		freq := (float64(k) + delta) * effRate / anKeySize
		if freq < fLo || freq > fHi {
			continue
		}
		an.keyEx[k] = excess
		midi := 69 + 12*math.Log2(freq/440)
		frac := midi - math.Round(midi)
		ang := 2 * math.Pi * frac
		an.tuneRe += excess * math.Cos(ang)
		an.tuneIm += excess * math.Sin(ang)
		an.tuneSum += excess
		peaks = append(peaks, chromaPeak{k: k, freq: freq, midi: midi, excess: excess})
	}
	if len(peaks) == 0 {
		return
	}
	tuneOffset := 0.0
	if an.tuneSum > 0 && math.Hypot(an.tuneRe, an.tuneIm)/an.tuneSum > 0.25 {
		tuneOffset = math.Atan2(an.tuneIm, an.tuneRe) / (2 * math.Pi)
	}
	var cls, bcls [12]float64
	for _, p := range peaks {
		harmAtten := 1.0
		for _, h := range [2]int{3, 5} {
			if kf := int(math.Round(float64(p.k) / float64(h))); kf >= kLo {
				if maxRange(an.keyEx, max(kLo, kf-1), min(kHi, kf+1)) > 0.2*p.excess {
					harmAtten *= 0.3
				}
			}
		}
		if k2 := int(math.Round(float64(p.k) * 2.0 / 3.0)); k2 >= kLo {
			if maxRange(an.keyEx, max(kLo, k2-1), min(kHi, k2+1)) > 0.5*p.excess {
				harmAtten *= 0.5
			}
		}
		bw := 1.0
		if p.freq < 260 {
			bw = 1.5
		} else if p.freq > 800 {
			bw = 1.0 / (1 + (p.freq-800)/800)
		}
		val := math.Log1p(10.0*p.excess/peakMag) * bw * harmAtten
		adj := p.midi - tuneOffset
		fl := math.Floor(adj)
		d := adj - fl
		w0 := math.Cos(0.5 * math.Pi * d)
		w0 *= w0
		w1 := 1 - w0
		c0 := (int(fl)%12 + 12) % 12
		c1 := (c0 + 1) % 12
		cls[c0] += val * w0
		cls[c1] += val * w1
		if p.freq < 260 {
			bval := math.Log1p(10.0 * p.excess / peakMag)
			bcls[c0] += bval * w0
			bcls[(c0+1)%12] += bval * w1
		}
	}
	var top, sum float64
	for _, v := range cls {
		top = max(top, v)
		sum += v
	}
	if top < 1e-12 {
		return
	}
	chromaClarity := max(0.0, min(1.0, 1-(sum/12)/top))
	peakRatio := 0.0
	if meanMag > 0 {
		peakRatio = min(1.0, peakMag/(meanMag*8))
	}
	frameWeight := chromaClarity * peakRatio
	if frameWeight < 0.05 {
		return
	}
	dt := float64(anKeySize*an.keyDecim) / float64(an.rate)
	decay := math.Pow(0.5, dt/keyHalfLife)
	var bTop float64
	for _, v := range bcls {
		bTop = max(bTop, v)
	}
	an.mu.Lock()
	for c, v := range cls {
		an.chroma[c] = an.chroma[c]*decay + frameWeight*(v/top)
	}
	an.keyW = an.keyW*decay + frameWeight
	if bTop > 1e-12 {
		for c, v := range bcls {
			an.bassChroma[c] = an.bassChroma[c]*decay + frameWeight*(v/bTop)
		}
		an.bassW = an.bassW*decay + frameWeight
	} else {
		for c := range an.bassChroma {
			an.bassChroma[c] *= decay
		}
		an.bassW *= decay
	}
	an.keyN++
	an.mu.Unlock()
}

// loudness returns the mean square, K-weighted, of the n chunks up to last,
// or false unless all were measured.
func (an *analyzer) loudness(last int64, n int) (float64, bool) {
	an.mu.RLock()
	defer an.mu.RUnlock()
	var sum float64
	for c := last - int64(n) + 1; c <= last; c++ {
		if c < 0 || an.slots[c%anSlots].chunk != c {
			return 0, false
		}
		sum += float64(an.slots[c%anSlots].kms)
	}
	return sum / float64(n), true
}

// peakOver returns the largest peak of the n chunks up to last, of those
// measured.
func (an *analyzer) peakOver(last int64, n int) float32 {
	an.mu.RLock()
	defer an.mu.RUnlock()
	var p float32
	for c := max(0, last-int64(n)+1); c <= last; c++ {
		if s := &an.slots[c%anSlots]; s.chunk == c {
			p = max(p, s.peak)
		}
	}
	return p
}

func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

// at returns the analysis of chunk, or false if it was not measured.
func (an *analyzer) at(chunk int64) (Analysis, bool) {
	if chunk < 0 {
		return Analysis{}, false
	}
	an.mu.RLock()
	defer an.mu.RUnlock()
	s := &an.slots[chunk%anSlots]
	if s.chunk != chunk {
		return Analysis{}, false
	}
	out := Analysis{RmsL: s.rmsL, RmsR: s.rmsR, Peak: s.peak, Corr: s.corr, Low: s.low}
	for b := range AnBands {
		out.L[b], out.R[b] = float32(s.l[b])/255, float32(s.r[b])/255
	}
	return out, true
}

// Analysis returns the analysis of what plays now, if it was measured.
func (p *Player) Analysis() (Analysis, bool) {
	an, chunk := p.analyzerNow()
	if an == nil {
		return Analysis{}, false
	}
	return an.at(chunk)
}

func (p *Player) analyzerNow() (*analyzer, int64) {
	if p.stream == nil || p.out == nil || !p.playing {
		return nil, 0
	}
	_, spec := p.stream.source()
	if spec == nil {
		return nil, 0
	}
	an := spec.analyzer()
	if an == nil {
		return nil, 0
	}
	frame := int64(p.Position().Seconds() * float64(p.stream.SampleRate()))
	return an, frame / fftSize
}

// AnalysisBandHz returns the frequency in the middle of band b of the
// analysis of what plays, or 0 if it is not measured.
func (p *Player) AnalysisBandHz(b int) float32 {
	an, _ := p.analyzerNow()
	if an == nil || b < 0 || b >= AnBands {
		return 0
	}
	mid := float32(an.edges[b]+an.edges[b+1]) / 2
	return mid * float32(p.stream.SampleRate()) / fftSize
}

// AnalysisLoudness returns how loud what plays is, in LUFS, as EBU R128
// has it: momentary, over the last 400 ms, and short-term, over the last
// 3 s; false while either has not been measured whole.
func (p *Player) AnalysisLoudness() (momentary, shortTerm float64, ok bool) {
	an, chunk := p.analyzerNow()
	if an == nil {
		return 0, 0, false
	}
	per := float64(an.rate) / fftSize
	m, ok1 := an.loudness(chunk, max(1, int(math.Round(0.4*per))))
	s, ok2 := an.loudness(chunk, min(anSlots-1, int(math.Round(3*per))))
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	lufs := func(ms float64) float64 {
		if ms <= 1e-12 {
			return -70
		}
		return max(-70, lufsOf(ms))
	}
	return lufs(m), lufs(s), true
}

// AnalysisPeak returns the largest sample of the last d of what plays, 1
// at full scale, as decoded, before the volume.
func (p *Player) AnalysisPeak(seconds float64) float32 {
	an, chunk := p.analyzerNow()
	if an == nil {
		return 0
	}
	return an.peakOver(chunk, max(1, int(seconds*float64(an.rate)/fftSize)))
}

// AnalysisChroma returns the energy of each pitch class, C first, over
// what of the song was measured, and how many seconds that was.
func (p *Player) AnalysisChroma() ([12]float32, float64) {
	an, _ := p.analyzerNow()
	var out [12]float32
	if an == nil {
		return out, 0
	}
	an.mu.RLock()
	defer an.mu.RUnlock()
	if an.keyN == 0 || an.keyW <= 0 {
		return out, 0
	}
	var cMax, bMax float64
	for c := range 12 {
		cMax = max(cMax, an.chroma[c])
		bMax = max(bMax, an.bassChroma[c])
	}
	if cMax <= 0 {
		return out, 0
	}
	useBass := an.bassW > 0.1*an.keyW && bMax > 0
	for c := range 12 {
		v := an.chroma[c] / cMax
		if useBass {
			v = 0.65*v + 0.35*(an.bassChroma[c]/bMax)
		}
		out[c] = float32(v)
	}
	return out, float64(an.keyN) * float64(anKeySize*an.keyDecim) / float64(an.rate)
}

// formatOf is a stream that knows its source's format: its rate, which
// for DSD is the rate of its bits, and its bits a sample.
type formatOf interface {
	format() (rate, bits int)
}

// SourceFormat returns the format of what plays: its sample rate, and its
// bits a sample, 0 where the format has none (lossy ones), 1 for DSD,
// whose rate is then its bits'.
func (p *Player) SourceFormat() (rate, bits int) {
	s := p.stream
	if s == nil {
		return 0, 0
	}
	if c, ok := s.(*checkedStream); ok {
		s = c.stream
	}
	if f, ok := s.(formatOf); ok {
		return f.format()
	}
	return s.SampleRate(), 0
}
