# AGENTS.md — panduan pengembangan `vexotun-app`

## Kebijakan Versi, Build & Rilis
- **Jangan ubah `versionCode` / `versionName`** di `app/build.gradle.kts` maupun membuat tag rilis `v*` baru untuk perbaikan rutin. Ubah versi **hanya pada update besar atau atas permintaan eksplisit pemilik repo**.
- APK rilis ditandatangani konsisten oleh GitHub Actions (`.github/workflows/build-apk.yml`) menggunakan GitHub Secrets keystore, sehingga `adb install -r` mempertahankan konfigurasi lokal pengguna.
- Jika unduhan artefak CI GitHub/Azure blob timeout dari jaringan lokal, gunakan relay sementara lewat `ssh rwb` lalu `scp`.

## Batasan UI & Perilaku Produk
- **SlowDNS selalu `auto`** (`vexdns` + `dnstt` compat). Jangan tampilkan menu pemilih protokol SlowDNS maupun fitur tes/scan resolver DNS; field `DNS Resolver` default `""` (kosong, tanpa teks `"opsional"`).
- **Editor Profil minimal:** Jangan tampilkan tombol `Tempel Akun SSH`, kolom `Private Key PEM`, `Flow`, `ALPN`, `Verify Cert Name (vcn)`, maupun `Pinned Cert SHA-256 (pcs)` di UI `ConfigEditorPage` (tetap pertahankan dukungan diam-diam di `LinkParser` / `XrayConfigBuilder` untuk link impor). `Port UDPGW` (`default 7300`) diatur global di `Settings` (`VexotunConfig.udpgwPort`).
- **Log konsol apa adanya:** Satu aliran konsol tanpa tab filter (`Semua | Info | Error`) dan tanpa tombol bug report; tetap tampilkan log `DEBUG` serta rincian awal perangkat & jaringan (kode HP, jaringan, versi Android).

## Invarian Teknis Go Core & VPN Service
- `Prepare()` di `core/core.go` memanggil `defer finishStart()` yang membatalkan `startCtx` saat selesai. Engine jangka panjang (`sshEngine`, `xrayPayloadBridge`) **wajib** memakai konteks turunan `context.Background()`, bukan `startCtx` (mencegah loop `core=false`).
- Operasi blocking saat handshake/probe (`vexdns/tunnel`, `vexdns/solver`) wajib memantau `ctx.Done()` untuk menutup socket seketika, dan `Core.stop()` harus berjalan di luar Main Thread agar tombol **Putuskan** saat status **Menghubungkan** merespons instan.
