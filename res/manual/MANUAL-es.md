# KOGGE Chat — manual de uso (beta)

KOGGE Chat 3.5 · Richard A. Hendriksen, PD3RAH · https://koggemode.org

Otros idiomas: [English](MANUAL-en.md) · [Nederlands](MANUAL-nl.md) · [Deutsch](MANUAL-de.md) · [Français](MANUAL-fr.md)

El programa está en neerlandés, inglés y alemán. Elija inglés:
**EN** en el selector de idioma, arriba a la derecha de la barra superior. Los nombres de menú de abajo son los de la versión inglesa.

## 1. Qué es

KOGGE Chat es un modo digital de banda estrecha para conversar con otra estación: escribe un
mensaje, se comprime en un pequeño paquete, se transmite, se descomprime en el otro extremo y se
muestra. La respuesta vuelve por el mismo camino. No hay reloj UTC ni periodos fijos: transmite
cuando tiene algo que decir. El programa escucha antes si el canal está libre.

| Perfil | Ancho | Uso | Funciona hasta aprox. |
|---|---|---|---|
| ancho (CHAT-W) | 480 Hz | normal, el más rápido | −10 dB |
| medio (CHAT-M) | 300 Hz | cuando el ancho ya no alcanza | −12 dB |
| estrecho (CHAT-N) | 187,5 Hz | señales débiles, banda llena | −14 dB |

Los tres caben en los 500 Hz que el plan de bandas de la IARU permite a los modos digitales de banda
estrecha. KOGGE Chat solo habla con KOGGE Chat (y con el modo chat del programa KOGGE grande).
No es FT8, PSK31 ni VARA.

## 2. Instalación

1. Descargue `KOGGE-Chat-Setup-<versión>.exe` de koggemode.org o de la página de versiones en GitHub.
2. Si Windows muestra *«Windows protegió su PC»* (SmartScreen), pulse **Más información** y luego
   **Ejecutar de todas formas**. El instalador aún no está firmado digitalmente.
3. Elija el idioma y luego *Siguiente → Acepto → Instalar → Terminar*.
4. Inicie KOGGE Chat desde el escritorio o el menú Inicio. Se abre en su propia ventana
   (una ventana de aplicación de Edge o Chrome).

## 3. Primer inicio

Un breve asistente pide:

1. **Estación** — indicativo y locator. Sin ellos no se transmite nada.
2. **Radio** — elija su modelo, o *No CAT* y sintonice a mano. ¿No aparece? Use Hamlib (rigctld),
   vea la sección 9.
3. **Audio** — la tarjeta de sonido de la radio, entrada y salida (a menudo *USB Audio CODEC*).

Sin radio, pulse **Demo** arriba: no se transmite nada y una estación simulada llama CQ y
responde. El botón se vuelve naranja y abajo aparece *DEMO MODE*. Pulse **Demo** otra vez para
volver a su radio. KOGGE Chat siempre arranca en modo normal, con su radio.

En cada inicio el programa pregunta **«IC-7300 — is that right?»** (con el nombre de su radio) y
muestra los ajustes. Pulse **Yes, that's the one** o **Choose another radio**. Así nunca transmite
con los ajustes de ayer ni con los de otra radio.

## 4. Ajuste de la radio

Icom IC-7300 / IC-9700, menú *SET > Connectors > CI-V*:

| Ajuste | Valor |
|---|---|
| CI-V USB Port | Unlink from [REMOTE] |
| CI-V USB Baud Rate | 19200 (o el mismo valor que en KOGGE Chat) |
| CI-V Transceive | OFF |
| CI-V USB Echo Back | OFF |

Además: *DATA MOD = USB*, trabaje en **USB-D**, filtro de al menos 2,4 kHz, procesador de voz y
ecualizador apagados. En Windows la radio aparece como dos dispositivos USB: para CAT elija el
puerto COM *Silicon Labs CP210x USB to UART Bridge*. En el IC-9700, DATA MOD y el nivel USB se
ajustan por banda.

**Potencia y nivel de audio.** Ajuste la potencia con RF PWR en la radio. Después pulse **Set up**
junto a *Auto-ALC*: el programa transmite una portadora y encuentra solo el nivel de audio
correcto. Más audio no es más potencia; ensancha la señal y la hace menos legible.

## 5. La pantalla

| Zona | Contenido |
|---|---|
| Cabecera | indicativo, frecuencia, perfil activo; reloj, luz RX/TX, **Demo**, **Log**, **Settings**, **Manual**, pantalla completa, día/noche. Debajo: la radio, el estado CAT y el enlace |
| Barra de bandas | bandas de 160 m a 23 cm, modo, entrada en kHz, paso de sintonía; ancho/medio/estrecho |
| Cascada | el espectro de audio con la curva encima. Banda naranja = donde usted llama CQ; banderín amarillo con indicativo y reporte = una estación oída. Mientras transmite, la cascada dibuja una línea oscura con una marca roja donde usted está en el aire. **Clear** (junto a Contrast) vacía la cascada |
| The path | reporte por mensaje recibido, en barras |
| Connection | corresponsal, distancia y rumbo, frecuencia de audio, nivel de velocidad, reportes, bloques buenos/malos; **Tune** (portadora, 15 s por defecto, ajustable en *Settings → Radio → Tune duration*; pulsar de nuevo detiene al instante) y **Stop TX** |
| Transmitter | PO, SWR, ALC, Id y Vd leídos de la radio (vacío sin CAT; nada se inventa) |
| Conversation | todo lo recibido y enviado, con hora e indicativo |
| Heard | estaciones oídas con reporte, locator, distancia y frecuencia. Pulse una para conectar |
| On the air now | estaciones KOGGE que el mapa de estaciones de koggemode.org vio en la última media hora, con banda y frecuencia. Pulse una y el programa ajusta banda, modo y frecuencia (se puede desactivar en *Settings → Reporting*) |
| Audio | nivel de recepción, nivel de salida, Auto-ALC |
| Queued | sus skeds y los mensajes esperando en el buzón; **Sked…** y **Mailbox…** |

El color indica la intensidad: azul débil, naranja y amarillo fuertes.

## 6. Hacer un contacto

1. Elija una banda en la barra de bandas.
2. Pulse en un lugar tranquilo de la cascada: ahí llama usted CQ.
3. Pulse **CQ** (F1), o espere a que aparezca una estación en **Heard**.
4. Pulse una estación en *Heard*, o escriba el indicativo y pulse **Connect** (F2).
5. Escriba su mensaje y pulse **Intro**. Mayús+Intro es una línea nueva.
6. Tras su línea aparece *sending…* y luego **delivered ✓** cuando el corresponsal lo ha recibido todo.
7. **LOG QSO** anota el contacto en el libro de guardia; **Disconnect** termina el enlace.

**No hace falta sintonizar.** El programa busca continuamente en toda la banda de paso (250–2500 Hz)
y decodifica cualquier emisión de KOGGE Chat, esté donde esté. Al conectar transmite en la
frecuencia de audio del corresponsal, así todo el QSO queda en un mismo lugar.

Lo que no llega se repite automáticamente por bloques, y la velocidad se adapta a la señal
(niveles 0 a 4).

## 7. Teclas

| Tecla | Acción |
|---|---|
| F1 · Alt+1 | llamar CQ |
| F2 · Alt+2 | conectar con la estación indicada |
| F3–F8 · Alt+3–Alt+8 | sus frases (se editan en *Settings → Keys*) |
| F9 · Alt+9 | enviar |
| F10 · Alt+0 | dejar de transmitir |
| Esc | dejar de transmitir inmediatamente |
| Intro / Mayús+Intro | enviar / línea nueva |

Una ventana de navegador se reserva algunas teclas (F1 abre la ayuda, F6 mueve el foco). Si una
tecla F no funciona, use Alt con el número.

## 8. Buzón, baliza y emisión de prueba

**Buzón.** Deje un mensaje para una estación que ahora no está en el aire: pulse **Mailbox…**,
escriba indicativo y mensaje y pulse *Put in the mailbox*. Deje el programa en marcha. En cuanto
oiga ese indicativo se conecta, envía el mensaje y se desconecta, aunque usted no esté. Debe oír la
estación por sí mismo: quédese en la banda donde la espera. Un mensaje se guarda una semana y se
intenta como máximo veinte veces.

**Baliza.** Cada pocos minutos, un CQ corto en una lista de bandas, para que otros sepan que está.

**Test…** Una emisión sin corresponsal, para comprobar su propia señal con un receptor en línea
(WebSDR, KiwiSDR) o con KOGGE Monitor.

### Skeds
Un sked es una cita con una estación. Pulse **Sked…** bajo *Queued* e indique fecha y hora (UTC),
indicativo, banda y, si quiere, la frecuencia en kHz. Cinco minutos antes el programa pita y muestra
un aviso; a la hora acordada ajusta la banda (y la frecuencia) y rellena el indicativo. Los skeds
pasados desaparecen solos tras media hora.

### Informe tras un contacto
Al terminar un contacto, KOGGE Chat muestra un breve informe: duración, reporte medio y
mínimo/máximo recibido aquí, su reporte medio allí, los niveles de velocidad usados, bloques buenos y
malos, y cuántos bloques hubo que repetir. **Copy** lo copia al portapapeles: útil para un informe de
prueba de su radio.

## 9. Otras radios (Hamlib)

En *Settings → Radio*, **Source**:

- **Directo** — CI-V (Icom), Yaesu, Kenwood/Elecraft/FlexRadio, Xiegu: elija modelo, puerto COM y
  velocidad. Solo el IC-7300 y el IC-9700 se han probado con una radio real.
- **Hamlib (rigctld)** — para casi cualquier radio. Inicie rigctld, por ejemplo:
  ```
  rigctld -l                                  (lista de modelos y su número)
  rigctld -m 1035 -r COM4 -s 38400 -T 127.0.0.1 -t 4532
  ```
  Introduzca 127.0.0.1 y el puerto 4532 en KOGGE Chat y pulse *Test CAT connection*. Si su programa
  de registro ya usa rigctld (Log4OM, N1MM, WSJT-X), puede compartirlo.

El PTT va por CAT, o elija RTS, DTR o VOX con un puerto PTT aparte.

## 10. Dónde en la banda

Los segmentos digitales de banda estrecha donde se permiten 500 Hz, entre otros:

| Banda | Segmento |
|---|---|
| 80 m | 3580–3590 kHz |
| 30 m | 10140–10150 kHz |
| 20 m | 14070–14089 kHz |
| 2 m | 144,150–144,400 MHz |
| 70 cm | 432,000–432,100 MHz (no 432,400–432,500: solo balizas) |
| 23 cm | alrededor de 1296,600 MHz |

No en los segmentos de 200 Hz, que son para CW. Las frecuencias predeterminadas son un punto de
partida; cámbielas en *Settings → Bands*. Compruebe siempre su plan de bandas nacional y su
licencia, y acuerde una frecuencia con el corresponsal.

## 11. Si algo falla

| Problema | Qué hacer |
|---|---|
| Ninguna estación | KOGGE Chat es nuevo; quizá no hay nadie. Mire el mapa en koggemode.org. Pruebe primero el modo demo. |
| «COM4: no se puede abrir» | ¿Está la radio encendida y conectada por USB? ¿Otro programa ocupa el puerto? *Settings → Radio → Free the port*. |
| Cascada con rayas verticales, recepción «--» | No entra audio: revise la entrada de audio en *Settings → Audio*. Si el USB de la radio está apagado, su tarjeta de sonido también desaparece. |
| Mensaje *No audio coming in* sobre la cascada | El programa no recibe audio, o solo silencio, desde hace un rato. ¿Está la radio encendida y el cable USB conectado? ¿Está elegida la entrada correcta en *Settings → Audio*? El mensaje desaparece en cuanto llega sonido. |
| La radio no transmite | Revise puerto CAT, velocidad y método de PTT. |
| Reportes bajos | ALC demasiado alto. Ajuste la potencia con RF PWR, no con el nivel de audio. |
| Los bloques no llegan | El programa baja de nivel solo; si sigue fallando, elija un perfil más estrecho. |

## 12. Archivos

| Qué | Dónde |
|---|---|
| Ajustes, buzón, `kogge.log` | `%APPDATA%\KOGGEChat` |
| Libro de guardia (ADIF, MODE=MFSK, SUBMODE=KOGGECHAT) | `Documentos\KOGGE Chat\koggechat_log.adi` |

El programa no necesita permisos de administrador y no escribe en ningún otro sitio. ¿Otro PC?
Lleve ambas carpetas.

## 13. Comentarios

Esto es una beta. Comunique problemas e ideas con el botón de bocadillo arriba (o *Settings → Feedback*): indique radio, ordenador, sistema operativo y el mensaje de error si lo hay, y adjunte una captura si ayuda (Win+Mayús+S y luego Ctrl+V en el formulario). O, por correo a
feedback@koggemode.org o como *issue* en GitHub. Indique la versión (abajo a la derecha), su radio
y su versión de Windows.

KOGGE Chat es software libre bajo la licencia MIT.
