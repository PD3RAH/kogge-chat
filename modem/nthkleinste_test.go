package modem

import (
	"math/rand"
	"sort"
	"testing"
)

// De selectie moet precies hetzelfde element opleveren als een volledige
// sortering: de drempel van de preamblezoeker mag er geen bit door veranderen.
func TestNthKleinsteGelijkAanSort(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for n := 1; n < 400; n++ {
		for herhaal := 0; herhaal < 5; herhaal++ {
			a := make([]float64, n)
			for i := range a {
				switch herhaal {
				case 0:
					a[i] = rng.NormFloat64()
				case 1:
					a[i] = float64(rng.Intn(4)) // veel gelijke waarden
				case 2:
					a[i] = float64(i) // al gesorteerd
				case 3:
					a[i] = float64(n - i) // omgekeerd
				default:
					a[i] = rng.ExpFloat64() * 1e6
				}
			}
			ref := append([]float64(nil), a...)
			sort.Float64s(ref)
			for _, k := range []int{0, n / 2, n - 1} {
				b := append([]float64(nil), a...)
				if got := nthKleinste(b, k); got != ref[k] {
					t.Fatalf("n=%d k=%d soort=%d: %v, verwacht %v", n, k, herhaal, got, ref[k])
				}
			}
		}
	}
}

func TestFFTPlanGedeeld(t *testing.T) {
	a, b := FFTPlan(512), FFTPlan(512)
	if a != b {
		t.Fatal("FFTPlan geeft elke keer een nieuw plan")
	}
}
