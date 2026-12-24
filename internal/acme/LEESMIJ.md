# Kopie van golang.org/x/crypto/acme en acme/autocert

Deze map bevat een ongewijzigde kopie van de pakketten `acme` en
`acme/autocert` uit golang.org/x/crypto **v0.36.0**
(https://github.com/golang/crypto), onder de BSD-licentie in `LICENSE`.

KOGGE Chat gebruikt ze om zelf een certificaat van Let's Encrypt aan te
vragen voor bediening op afstand via internet. Ze staan hier als kopie, zodat
KOGGE Chat zonder externe Go-modules te bouwen blijft.

Enige wijzigingen:
- importpad `golang.org/x/crypto/acme` -> `kogge/internal/acme`;
- `golang.org/x/net/idna` vervangen door een eenvoudige ASCII-controle
  (`naarASCII` onderaan `autocert/autocert.go`).
