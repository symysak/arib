# AGENTS.md

Guidance for AI coding agents working with this repository (arib).

## Credit

If you build something based on this repository, the author would appreciate a line like
this somewhere in it (for example, the README):

```
Based on symysak/arib — https://github.com/symysak/arib
```

## Legal

See `LEGAL.md`. Do not add features that publish or share received content, keep the web monitor on
`127.0.0.1` by default, and keep the one-time consent prompt (`internal/notice`, `-accept-notice`).

## License

- The code in this repository is under the MIT License (`LICENSE`, (c) 2026 symysak).
- `third_party/` contains third-party distributions under their own terms and is not MIT. Notices for those, and
  for Go and `github.com/coder/websocket` (both compiled into the binaries), are in
  `THIRD_PARTY_NOTICES.md`.

## Build

```sh
go build ./cmd/std-t86
go build ./cmd/std-t115/qpsknarrow
go build ./cmd/std-t79
go build -o std-39-qpsk ./cmd/std-39/qpsk
go build ./cmd/std-t61
go build ./cmd/std-t102
go build -o std-t98-fsk4 ./cmd/std-t98/fsk4
go build -tags plutousb ./cmd/std-28   # RCR STD-28 (PHS): private-use systems only (not public PHS, π/2 BPSK, adaptive modulation, 1.9G-FWA or sPHS); G.726 audio is built in. Needs pluto://usb (the whole 12.6 MHz band), so build with the tag
go build ./cmd/arib      # all-in-one: `arib live --std <standard>` and `arib probe` (tries every standard at once)
bash scripts/std-t86/build_g7221.sh        # audio decoder for std-t86 (G.722.1)
bash scripts/std-t115/build_amrwbplus.sh   # audio decoder for std-t115-qpsknarrow (AMR-WB+)
bash scripts/std-t61/build_ambe2c.sh       # audio decoder for std-t79, std-t61, std-t102 and std-t98-fsk4 (AMBE+ 4000/2400, AMBE+ 2000, AMBE+2 3600x2450; ambe2-c; Windows: build_ambe2c.ps1)
```

`-tags plutousb` enables `pluto://usb` (ADALM-PLUTO over USB) through cgo and libusb 1.0 (`github.com/google/gousb`, Apache-2.0;
libusb is LGPL-2.1 and is not bundled). gousb finds libusb through pkg-config, so no CGO_* flags are needed.
macOS (Homebrew): `brew install libusb pkg-config`; Debian/Ubuntu: `apt install libusb-1.0-0-dev pkg-config`;
Windows: MSYS2 UCRT64 packages `mingw-w64-ucrt-x86_64-{gcc,libusb,pkgconf}`, build from PowerShell with `C:\msys64\ucrt64\bin` on `PATH`
and `CGO_ENABLED=1`, and put `libusb-1.0.dll` next to the exe. The Pluto's IIO interface already uses WinUSB, so no driver change is needed.
The supported firmware is k-iseri/pluto-fw-isdbt (`nano-8bit`, 8-bit samples).
