package modem

import (
	"fmt"
	"testing"
)

// Wat levert het korte kopblok op in zendtijd?
func TestKortKopblokWinst(t *testing.T) {
	for _, p := range ChatProfiles {
		fmt.Printf("\n== %s ==\n", p.Name)
		for _, n := range []int{0, 1, 2, 3} {
			lang := p.ChatBurstSeconds(n)
			kort := p.ChatBurstSecondsKort(n)
			fmt.Printf("%d blok(ken): lang %5.1f s  kort %5.1f s  (%.0f%% korter)\n",
				n, lang, kort, 100*(lang-kort)/lang)
		}
		// een regel heen en weer: data + bevestiging
		langRt := p.ChatBurstSeconds(3) + p.ChatBurstSeconds(0)
		kortRt := p.ChatBurstSecondsKort(3) + p.ChatBurstSecondsKort(0)
		fmt.Printf("regel heen en weer: %.1f s -> %.1f s\n", langRt, kortRt)
	}
}
