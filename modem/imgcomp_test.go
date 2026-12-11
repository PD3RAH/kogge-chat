// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"testing"
)

func readPPM(path string) ([]byte, int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, 0, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	var magic string
	var w, h, mx int
	fmt.Fscan(r, &magic, &w, &h, &mx)
	r.ReadByte()
	buf := make([]byte, w*h*3)
	if _, err := ioReadFull(r, buf); err != nil {
		return nil, 0, 0, err
	}
	return buf, w, h, nil
}

func ioReadFull(r *bufio.Reader, b []byte) (int, error) {
	n := 0
	for n < len(b) {
		m, err := r.Read(b[n:])
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

func psnr(a, b []byte) float64 {
	var se float64
	for i := range a {
		d := float64(a[i]) - float64(b[i])
		se += d * d
	}
	mse := se / float64(len(a))
	if mse == 0 {
		return 99
	}
	return 10 * math.Log10(255*255/mse)
}

func writePPM(path string, rgb []byte, w, h int) {
	f, _ := os.Create(path)
	defer f.Close()
	fmt.Fprintf(f, "P6\n%d %d\n255\n", w, h)
	f.Write(rgb)
}

func TestImageCompress(t *testing.T) {
	if v := os.Getenv("RECON"); v != "" {
		fmt.Sscan(v, &ReconOffset)
	}
	if v := os.Getenv("CHROMA"); v != "" {
		fmt.Sscan(v, &ChromaWeight)
	}
	if os.Getenv("IMG") == "" {
		t.Skip()
	}
	for _, name := range []string{"shack", "landschap"} {
		src, w, h, err := readPPM("/tmp/" + name + ".ppm")
		if err != nil {
			t.Skip("geen testbeeld:", err)
		}
		for _, size := range ImgSizes {
			ref := resizeRGB(src, w, h, size.W, size.H)
			line := fmt.Sprintf("%-10s %-7s %3dx%-3d:", name, size.Name, size.W, size.H)
			for _, bytes := range []int{150, 250, 400, 700, 1200} {
				c := CompressImage(src, w, h, size, bytes)
				out := DecompressImage(c, size)
				line += fmt.Sprintf("  %4dB:%.1fdB", len(c), psnr(ref, out))
				if bytes == 400 {
					writePPM(fmt.Sprintf("/tmp/out_%s_%s.ppm", name, size.Name), out, size.W, size.H)
				}
			}
			fmt.Println(line)
		}
	}
}
