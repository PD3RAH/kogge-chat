// KOGGE Chat - chatmode voor de korte golf
// Reviewtests (externe review 24-12-2026), overgenomen in de testset.

package main

import (
	"errors"
	"testing"

	"kogge/modem"
)

// Reviewtests: deze verwachtingen horen waar te zijn na reparatie.
// Ze gebruiken uitsluitend mocks; er wordt geen audioapparaat of set geopend.
type reviewPaniekRig struct{ *nepCATSet }

func (r *reviewPaniekRig) PTT(on bool) error {
	if err := r.nepCATSet.PTT(on); err != nil {
		return err
	}
	if on {
		panic("panic nadat PTT fysiek aan is")
	}
	return nil
}

func TestReviewPaniekTijdensPTTAan(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	e.rig.rig = &reviewPaniekRig{n}
	var paniek any
	func() {
		defer func() { paniek = recover() }()
		_, _ = e.zendVeilig(&controleUit{}, "", []float64{0}, make(chan struct{}), 0)
	}()
	if paniek != nil || n.zendt() {
		t.Fatalf("panic ontsnapt=%v, PTT blijft aan=%v", paniek != nil, n.zendt())
	}
}

type reviewStopUit struct{ stop chan struct{} }

func (r reviewStopUit) Rate() int          { return 48000 }
func (r reviewStopUit) Check(string) error { return nil }
func (r reviewStopUit) Play(string, []float64, <-chan struct{}) error {
	close(r.stop) // modelleert Stop terwijl Play bezig is; WinMM retourneert nil
	return nil
}

func TestReviewStopIsGeenVoltooideBurst(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	stop := make(chan struct{})
	volledig, err := e.zendVeilig(reviewStopUit{stop}, "", []float64{0}, stop, 0)
	if volledig || err == nil {
		t.Fatalf("afgebroken burst: voltooid=%v, fout=%v", volledig, err)
	}
}

func TestReviewPTTUitFoutKomtBijAanroeper(t *testing.T) {
	n := &nepCATSet{uitFaalt: true}
	e := engineMetNepSet(t, n)
	_, err := e.zendVeilig(&controleUit{}, "", []float64{0}, make(chan struct{}), 0)
	if err == nil {
		t.Fatalf("PTT-uit faalt maar zendVeilig meldt geen fout; PTT=%v", n.zendt())
	}
}

type reviewControleUit struct{}

func (reviewControleUit) Rate() int          { return 48000 }
func (reviewControleUit) Check(string) error { return nil }
func (reviewControleUit) Play(string, []float64, <-chan struct{}) error {
	return errors.New("echt openen faalt na geslaagde formaatcontrole")
}

// Open faalt net als het echte openen in Play: sinds B1 gebeurt dat vóór PTT.
func (reviewControleUit) Open(string, []float64) (speler, error) {
	return nil, errors.New("echt openen faalt na geslaagde formaatcontrole")
}

func TestReviewCheckReserveertGeenAudio(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	_, err := e.zendVeilig(reviewControleUit{}, "", []float64{0}, make(chan struct{}), 0)
	if err == nil {
		t.Fatal("verwacht audiofout")
	}
	if telLog(n, "ptt-aan") != 0 {
		t.Fatal("PTT aangezet voordat de uitgang werkelijk open was")
	}
}

// Meet de bestaande warme callback, inclusief resampler en waterval.
func BenchmarkReviewOnAudio(b *testing.B) {
	cfg := *defaultConfig()
	e := NewEngine(&cfg, NewHub())
	x := make([]float64, 4800)
	for i := 0; i < 10; i++ {
		e.onAudio(x, 48000)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.onAudio(x, 48000)
	}
}

func TestReviewRingPastProtocolMaximum(t *testing.T) {
	e := NewEngine(defaultConfig(), NewHub())
	duur := modem.ChatNarrow.ChatBurstSeconds(modem.ChatMaxData)
	n := int(duur*modem.FS) + 3*modem.ChatNarrow.NSPS
	if e.windowAbs(0, n) == nil {
		t.Fatalf("protocolmaximum %.2fs vraagt %d samples, ring heeft %d", duur, n, ringLen)
	}
}
