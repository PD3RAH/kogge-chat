package modem

import "testing"

// Fuzztests: willekeurige invoer mag de decoder nooit laten crashen of
// vastlopen. Draaien met: go test -run '^$' -fuzz FuzzUnpackMessage -fuzztime 60s ./modem
// (zonder -fuzz draaien alleen de startgevallen mee met de gewone tests).

func FuzzUnpackMessage(f *testing.F) {
	f.Add(packMessage(MsgText, "CQ de PA3TEST JO22", nil, 0), true)
	f.Add(packMessage(MsgText, "73", nil, 0), false)
	f.Add([]byte{}, true)
	f.Add([]byte{0xFF, 0x00, 0x13, 0x37}, true)
	f.Fuzz(func(t *testing.T, b []byte, compleet bool) {
		_ = unpackMessage(b, compleet)
	})
}

func FuzzParseHdr(f *testing.F) {
	h := ChatHdr{Type: TypeCQ, From: CallHash16("PA3TEST"), NData: 1, Level: ChatIDLevel}
	f.Add(bytesUitBits(h.Bits()))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		bits := make([]uint8, 0, len(b)*8)
		for _, v := range b {
			for i := 7; i >= 0; i-- {
				bits = append(bits, (v>>i)&1)
			}
		}
		_ = ParseAnyHdr(bits)
		if len(bits) >= ChatHdrBits {
			_ = ParseHdr(bits[:ChatHdrBits])
		}
	})
}

func FuzzDecompressText(f *testing.F) {
	f.Add([]byte{0x01, 0x02, 0x03}, 10)
	f.Add([]byte{}, 0)
	f.Fuzz(func(t *testing.T, b []byte, n int) {
		if n < 0 || n > 4096 {
			return
		}
		_, _ = DecompressTextOK(b, n)
	})
}

func bytesUitBits(bits []uint8) []byte {
	b := make([]byte, (len(bits)+7)/8)
	for i, v := range bits {
		b[i/8] |= v << (7 - uint(i%8))
	}
	return b
}
