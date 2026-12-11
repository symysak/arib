# arib

Receivers for digital radio systems defined in ARIB standards, written for testing and research.

> If you build something based on this repository, please put this line somewhere in it:
>
> `Based on symysak/arib — https://github.com/symysak/arib`

## Legal

Read [LEGAL.md](LEGAL.md) before use. The tools ask for your consent once, the first time you start receiving.

Article 59 of the Japanese Radio Act prohibits divulging or making use of the existence or content of radio
communications addressed to specific parties. Do not publish or stream what you receive, do not expose the web monitor
to other hosts, and do not hand recordings to anyone.

## Supported systems

| Standard | System | Binary | Voice |
|---|---|---|---|
| STD-T86 | Municipal digital broadcast system (60 MHz band, 16QAM) | `std-t86` | G.722.1 |
| STD-T115 QPSK narrow | Municipal digital broadcast system (60 MHz band, QPSK) | `std-t115-qpsknarrow` | AMR-WB+ |
| STD-T79 TYPE1 | Prefectural and municipal digital mobile system (260 MHz band) | `std-t79` | AMBE+ 4000/2400 |
| RCR STD-39 Part 2 | Narrowband digital TDMA (π/4-shift QPSK) | `std-39-qpsk` | none |
| STD-T61 SCPC/FDMA | Narrowband digital | `std-t61` | AMBE+ and AMBE+2 on some networks |
| STD-T102 Part 2, STD-B54 | Narrowband digital (SCPC, 4-level FSK) | `std-t102` | AMBE+2 3600x2450 |
| STD-T98 Part 3 | Digital convenience radio (4-level FSK) | `std-t98-fsk4` | AMBE+2 3600x2450 |
| RCR STD-28 | Second-generation cordless telephone (PHS), private-use systems only | `std-28` | G.726 |

`arib` bundles all of them. `arib live --std <standard>` is the same as each binary's `live`, and `arib probe` tries one
channel against every standard and reports which one matches.

| | |
|---|---|
| STD-T86<br>![std-t86](screenshots/std-t86.png) | STD-T115 QPSK narrow<br>![std-t115-qpsknarrow](screenshots/std-t115-qpsknarrow.png) |
| STD-T79 TYPE1<br>![std-t79](screenshots/std-t79.png) | STD-T61<br>![std-t61](screenshots/std-t61.png) |
| STD-T102 Part 2<br>![std-t102](screenshots/std-t102.png) | STD-T98 Part 3<br>![std-t98-fsk4](screenshots/std-t98-fsk4.png) |

## Getting it

`std-t86` and `std-t115-qpsknarrow` are on [Releases](https://github.com/symysak/arib/releases/latest) as zip files.
Keep `build/` next to the executable. AMR-WB+ cannot be redistributed, so build it with `build_amrwbplus.sh` / `.ps1`
from the zip.

Everything else is built from source (Go, a C compiler and git are required).

```sh
bash scripts/std-t86/build_g7221.sh                # G.722.1
bash scripts/std-t115/build_amrwbplus.sh           # AMR-WB+
bash scripts/std-t61/build_ambe2c.sh               # AMBE+, AMBE+2
```

On Windows, use the `.ps1` scripts of the same name.

### ADALM-PLUTO (`std-28`)

`std-28` uses an ADALM-PLUTO connected over USB. Build it with `-tags plutousb`; libusb and pkg-config are required.
The firmware is `nano-8bit` from k-iseri/pluto-fw-isdbt.

```sh
brew install libusb pkg-config                     # macOS
sudo apt install libusb-1.0-0-dev pkg-config       # Debian, Ubuntu
go build -tags plutousb -o std-28 ./cmd/std-28
./std-28 live -input pluto://usb,gain=60
```

Windows (MSYS2):

```powershell
winget install MSYS2.MSYS2
```

In the MSYS2 UCRT64 terminal (`pacman -Syu` closes the terminal once; reopen it and run it again):

```sh
pacman -Syu
pacman -S mingw-w64-ucrt-x86_64-gcc mingw-w64-ucrt-x86_64-libusb mingw-w64-ucrt-x86_64-pkgconf
```

In PowerShell:

```powershell
$env:PATH = "C:\msys64\ucrt64\bin;$env:PATH"; $env:CGO_ENABLED = '1'
go build -tags plutousb -o std-28.exe ./cmd/std-28
copy C:\msys64\ucrt64\bin\libusb-1.0.dll .
```

## Usage

```sh
./std-t86 live -input sdrsharp://127.0.0.1:5555
./std-t86 live -scan -input rtltcp://127.0.0.1:1234@60.05,gain=40
./std-t86 live -channels 60.025,60.075 -input rtltcp://127.0.0.1:1234@60.05
./std-t79 live -input rtltcp://127.0.0.1:1234@266.0 -input rtltcp://127.0.0.1:1235
./arib probe -input sdrsharp://127.0.0.1:5555
```

Channels are set with `-channels <MHz>,…`. Without `-channels` or `-scan`, the center of the input is received as one
channel. `-input` can be given more than once; additional SDRs widen the band. For STD-T79 the second input receives the
uplink band (9 MHz below the first if its center is omitted).

| Input | Syntax |
|---|---|
| SDR# (`sdrsharp-plugin/`) | `sdrsharp://127.0.0.1:5555` |
| rtl_tcp | `rtltcp://127.0.0.1:1234@<center MHz>,gain=<dB>` |
| ADALM-PLUTO | `pluto://usb@<center MHz>,gain=<dB>` |
| Raw I/Q over TCP | `tcp://127.0.0.1:5555@<center MHz>,fs=<Hz>,fmt=s16` |
| Recording (`.wav`, `.cu8`, `.cf32`) | `<file>@<center MHz>` |

The web monitor is at http://127.0.0.1:8000/ or similar (the port is shown by `-h`). Logs are kept under
`logs/<binary>/`. For all options, run `<binary> live -h`.

## License

MIT License (`LICENSE`). (c) 2026 symysak

Third-party material such as the ITU-T G.722.1 reference implementation in `third_party/` is not covered by the MIT
License and follows its own terms. `THIRD_PARTY_NOTICES.md` lists them, including the notices for Go and the WebSocket
library compiled into the binaries. The MIT License grants only the author's copyright; it grants no third-party rights,
such as those in the standards documents or patents on voice codecs.

## How this was made, and its limits

All code was generated with Claude Code. It is based only on information published on the internet and on signals
received over the air; parts not covered by the standards are inferred from real signals. Expect it to contain many
errors.

## References
- 市町村デジタル同報通信システムの規格等に関する調査検討報告書 (study report on standards for municipal digital broadcast systems)  
https://warp.ndl.go.jp/web/20090113093911/http://www.soumu.go.jp/s-news/2003/pdf/030425_2_03.pdf
- DIGITAL SIMULTANEOUS COMMUNICATION SYSTEMS FOR MUNICIPALITIES GOVERNMENT TYPE2  
https://www.arib.or.jp/english/html/overview/doc/5-STD-T115v2_7-E1.pdf
