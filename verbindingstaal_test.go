// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// voorbeeldTekst maakt van een tekst in de broncode een voorbeeld zoals die op
// het scherm komt: %d wordt 5 en een variabel deel wordt PE1DEMO.
func voorbeeldTekst(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.BasicLit:
		s, _ := strconv.Unquote(v.Value)
		return strings.ReplaceAll(s, "%d", "5")
	case *ast.BinaryExpr:
		return voorbeeldTekst(v.X) + voorbeeldTekst(v.Y)
	case *ast.CallExpr:
		if s, ok := v.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "Sprintf" {
			return voorbeeldTekst(v.Args[0])
		}
	}
	return "PE1DEMO"
}

// Elke regel die de verbinding zelf in het gesprek zet, heeft een Engelse en
// Duitse tekst. "geen antwoord meer, verbinding gesloten" bleef Nederlands
// op een Engels scherm (26-12-2026).
func TestVerbindingsmeldingenVertaald(t *testing.T) {
	js, err := uiFS.ReadFile("ui/app.js")
	if err != nil {
		t.Fatal(err)
	}
	_, lijst, ok := strings.Cut(string(js), "const SYSREGELS = [")
	if !ok {
		t.Fatal("SYSREGELS niet gevonden in app.js")
	}
	lijst, _, _ = strings.Cut(lijst, "\n];")
	var regels []*regexp.Regexp
	for _, m := range regexp.MustCompile(`(?m)^\s*\[/(.+)/, "[^"]+", "[^"]+"\],`).FindAllStringSubmatch(lijst, -1) {
		regels = append(regels, regexp.MustCompile(m[1]))
	}

	teksten := map[string]string{}
	fset := token.NewFileSet()
	for _, naam := range []string{"modem/chatlink.go", "chatengine.go"} {
		f, err := parser.ParseFile(fset, naam, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		erbij := func(e ast.Expr) {
			if _, variabel := e.(*ast.Ident); !variabel {
				teksten[voorbeeldTekst(e)] = fset.Position(e.Pos()).String()
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.CallExpr:
				if s, ok := v.Fun.(*ast.SelectorExpr); ok && len(v.Args) == 1 && (s.Sel.Name == "closeLink" || s.Sel.Name == "Afbreken") {
					erbij(v.Args[0])
				}
			case *ast.CompositeLit:
				var status bool
				var tekst ast.Expr
				for _, el := range v.Elts {
					kv, ok := el.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					k, _ := kv.Key.(*ast.Ident)
					if k != nil && k.Name == "Kind" && voorbeeldTekst(kv.Value) == "status" {
						status = true
					}
					if k != nil && k.Name == "Text" {
						tekst = kv.Value
					}
				}
				if status && tekst != nil {
					erbij(tekst)
				}
			}
			return true
		})
	}
	if len(regels) < 10 || len(teksten) < 10 {
		t.Fatalf("te weinig gevonden: %d regels, %d teksten", len(regels), len(teksten))
	}
	for tekst, plaats := range teksten {
		vertaald := false
		for _, r := range regels {
			vertaald = vertaald || r.MatchString(tekst)
		}
		if !vertaald {
			t.Errorf("%s: %q heeft geen vertaling in SYSREGELS", plaats, tekst)
		}
	}
}
