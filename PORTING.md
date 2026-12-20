# Перенос RawlineMobile на iOS

Источник: [RawlineMobile](https://github.com/ttrroyy/RawlineMobile) `dev` (1.2.6, e82ba94), ядро
[Rawline](https://github.com/ttrroyy/Rawline) `core/` на `b3c41af` (= `THRONE_AAR_REF` мобильной версии).
Пути Android ниже — от `app/src/main/java/io/nekohasekai/sagernet/`.

Статусы: ✅ работает на iOS · 🟡 частично / собирается, не проверено на устройстве · ⏳ запланировано ·
⛔ невозможно на iOS в текущем виде.

## 1. Архитектура

| | Android | iOS |
|---|---|---|
| UI | Kotlin, Activities/Fragments | SwiftUI (`App/`) |
| VPN | `VpnService` (`bg/VpnService.kt`), отдельный процесс `:bg` | `NEPacketTunnelProvider` (`Tunnel/`), отдельный процесс расширения |
| Ядро | `RawlineCore.aar` (gomobile, `core/mobile`) | `RawlineCore.xcframework` (gomobile, `core/mobile` + `go/rlios`) |
| Нативные транспорты | отдельные бинарники `lib*.so`, запуск как процессов (`bg/carrier/CarrierProcess.kt`), локальный SOCKS | **те же исходники, но как Go/Rust-библиотеки внутри расширения**, локальный SOCKS на loopback, реестр `go/rlios/carrier.go` |
| Конфиг sing-box | Kotlin (`outbound/config/ConfigGenerator.kt`) | Go (`go/rlios/config.go`), общий для приложения и расширения |
| Разбор ссылок | Kotlin (`outbound/types/*`, `outbound/link`) | Go (`go/rlios/links.go`) |
| Хранилище | Room/SQLite | JSON в App Group (`Shared/Models.swift`); SQLite не нужен: база Android-формата собирается только для `.rwlbackup` |
| IPC приложение ↔ VPN | AIDL (`aidl/`, `bg/SagerConnection.kt`) | файлы App Group + `NETunnelProviderSession.sendProviderMessage` (память, капча, вход OpenConnect) |

## 2. Ограничения iOS

1. **Нельзя запускать процессы.** В Network Extension нет `fork/exec/posix_spawn`. Всё, что Android запускает
   как `lib*.so`-бинарник, должно стать библиотекой с API «старт/стоп» и слушать SOCKS на `127.0.0.1` внутри
   процесса расширения. Go-транспорты линкуются в **тот же** gomobile-фреймворк (в процессе может быть только
   один Go runtime — два xcframework'а от gomobile конфликтуют символами `runtime.*`). Rust-транспорты
   с C ABI: AIVPN — `staticlib` (одна Rust-библиотека в бинаре расширения); CSQTT (три версии) и SlipStream —
   каждый **динамический framework** в `Rawline.app/Frameworks`, который расширение открывает `dlopen` только
   для своего профиля (несколько копий Rust std, ring и aws-lc в одном образе конфликтуют символами).
2. **Память расширения ~50 МБ** (jetsam убивает процесс без предупреждения) — см. §2.1.
3. **Нет per-app VPN** для обычного приложения (только MDM). Раздельное туннелирование — по доменам/IP/rule-set,
   а не по пакетам приложений (`TunApplicationPolicy.kt`, `AppManagerActivity.kt` не переносятся).
   **3.1. Per-app VPN через профиль управления.** Проверено по документации Apple и форуму разработчиков:
   payload `com.apple.vpn.managed.applayer` (AppLayerVPN) с `VPNUUID` и `VPNSubType` = bundle id расширения
   работает с нашим `NEPacketTunnelProvider` без изменений кода, но приложения привязываются к нему только
   как **управляемые** (установленные/взятые под управление MDM, ключ `VPNUUID` у приложения задаёт MDM).
   Поэтому вручную установленный `.mobileconfig` per-app не включает: Apple перечисляет для AppLayerVPN
   только способы User Enrollment, Device Enrollment и ADE. Остаются: свой MDM (например NanoMDM/MicroMDM,
   Jamf, Mosyle) с регистрацией своего же устройства — тогда per-app работает, в том числе через Safari
   domains / Associated domains; и `NETestAppMapping` — механизм Apple только для разработческих сборок.
   Shadowrocket, Stash, Loon, Surge на iOS per-app тоже не предлагают — у всех маршрутизация по доменам,
   IP и наборам правил, как здесь.
4. **Нет `protect(fd)`.** Сокеты расширения и так не попадают в собственный туннель; `UsePlatformAutoDetectInterfaceControl`
   = true и no-op. Дескриптор utun ищется перебором (`UTUN_OPT_IFNAME`), без приватного API.
5. **App Store.** Нужен Apple Developer Program, entitlement `packet-tunnel-provider`, App Group; VPN-приложение
   публикуется только от организации (не от физлица) — правило 5.4. Динамическая загрузка кода запрещена
   (2.5.2): транспорты нельзя докачивать, только линковать. Скачивание бинарников «ядер» (как дополнительные
   ядра на Android) — ⛔. WebView-капча VK — разрешена (WKWebView в приложении).
6. **Фон.** Приложение не живёт в фоне: обновление подписок по расписанию — `BGAppRefreshTask` (неточное
   время), уведомления о результатах — локальные. Всё, что должно работать постоянно (автоселектор,
   переподключения транспортов), живёт в расширении.
7. **Wi‑Fi SSID** — только с entitlement Access WiFi Information + разрешением геолокации.
8. **Сборка только на macOS** — CI `macos-26` (Xcode 26, все джобы: ядро, Rust-библиотеки и приложение); Windows-машина разработчика собирает лишь Go-часть.

### 2.1 Память: как не «отваливаться» на тяжёлых транспортах (xhttp и т.п.)

Сделано (этап 2a):
- **OOM-killer sing-box в режиме Network Extension.** На iOS `UnderNetworkExtension()` = true
  (`go/patches/patch_core_ios.py`), в каждом конфиге есть сервис `oom-killer`. sing-box подписан на
  `DISPATCH_MEMORYPRESSURE` и считает бюджет 50 МБ: под давлением закрывает соединения (и через мост — потоки
  Xray), туннель остаётся жив. Так же работает официальный sing-box для iOS.
- **Свой TCP/IP-стек sing-tun (sing-box 1.15)** вместо gVisor: по документации sing-box легче по памяти и CPU;
  `with_gvisor` в iOS-сборку не входит.
- **MTU 4064 по умолчанию** (выбор sing-box для NE): выше utun резко медленнее, а большие пакеты — большие буферы.
- **Xray только где без него нельзя** (xhttp, mKCP, XDRIVE, VLESS Encryption, finalmask, REALITY с ML-DSA). Обычный
  REALITY/ws/grpc идёт через sing-box. Xray запускается **лениво** (гейт RawlineCore): живёт, пока есть
  соединения, и выгружается через 5 мин простоя.
- **Политика Xray для iOS:** буфер 4 КБ на соединение (`policy.levels.0.bufferSize`), `connIdle` 120 с,
  `uplinkOnly/downlinkOnly` 1 с — мёртвые потоки быстро освобождают буферы; без access-лога; без geo-таблиц
  (маршрут AsIs только по входящему тегу).
- **Go runtime:** `debug.SetMemoryLimit(30 МБ)` и `GOGC=50` в `rlios.NewTunnel`, `FreeOSMemory` при sleep,
  тег `with_low_memory`.
- **Всё тяжёлое — в приложении:** проверка конфига, тест пинга (своя временная конфигурация в процессе
  приложения), импорт, позже деплой по SSH.
- **Видно на экране:** главная вкладка показывает footprint расширения против лимита 50 МБ (каждые 3 с).

Проверить на устройстве (этап 2b): пиковый footprint при загрузке через xhttp (packet-up / stream-up), при
десятках параллельных соединений и при Hysteria2/TUIC; при необходимости — ограничить `xmux.maxConcurrency`
и число одновременных соединений.

## 3. Матрица протоколов

### 3.1 Ядро sing-box / Xray (в `core`, без процессов)

| Протокол | Android | iOS: план | Статус |
|---|---|---|---|
| VLESS (TLS, REALITY, Vision; tcp/ws/grpc/h2/httpupgrade) | `outbound/types/Vless.kt` | `links.go` → sing-box `vless` | 🟡 |
| VLESS через Xray: xhttp, mKCP, VLESS Encryption, finalmask, REALITY+ML-DSA; Xray JSON | `XrayVless.kt`, `bg/CoreRuntime.kt` | `go/rlios/xray.go`: Xray in-process за SOCKS-мостом, ленивый старт, малые буферы | 🟡 |
| VMess | `Vmess.kt` | `links.go` (v2rayN base64 и URI) | 🟡 |
| Trojan | `Trojan.kt` | `links.go` | 🟡 |
| Shadowsocks (+obfs-local, v2ray-plugin, 2022) | `Shadowsocks.kt` | `links.go` | 🟡 (плагины — проверить: на Android это тоже in-core) |
| ShadowsocksR | `ShadowsocksR.kt` | `links_more.go` | 🟡 |
| SOCKS 4/4a/5, HTTP(S) | `Socks.kt`, `Http.kt` | `links.go` | 🟡 |
| SSH | `Ssh.kt` | `links_more.go` | 🟡 |
| Hysteria / Hysteria2 (port hopping, salamander) | `Hysteria.kt` | `links.go` | 🟡 |
| TUIC v5 | `Tuic.kt` | `links.go` | 🟡 |
| AnyTLS | `AnyTls.kt` | `links.go` | 🟡 |
| ShadowTLS | `ShadowTls.kt` | `links_more.go` | 🟡 |
| NaïveProxy | `Naive.kt` (cronet-go) | ядро с `with_naive_outbound` на статической библиотеке cronet-go для iOS (её системные фреймворки — в `project.yml`); ссылки `naive+https://`, `naive+quic://` (`links_naive.go`); память cronet в расширении — замер на устройстве | 🟡 |
| Mieru, Snell, Juicity | `Mieru.kt`, `Snell.kt`, `Juicity.kt` | `links_more.go` | 🟡 |
| MASQUE | `Masque.kt` | `masque://` → эндпоинт WARP MASQUE (`links_dns.go`) | 🟡 |
| TrustTunnel | `TrustTunnel.kt` + `scripts/patch_mobile_trusttunnel.py` | патч применяется; `tt://user:pass@host` разбирается, deep link `tt://?…` (TLV по DEEP_LINK.md: адрес, SNI, сертификаты, QUIC, анти-DPI) | 🟡 |
| WireGuard | `WireGuard.kt` | endpoint `wireguard` | 🟡 |
| AmneziaWG (jc/jmin/jmax/s1–s4/h1–h4/i1–i5) | `WireGuard.kt` | блок `amnezia_wg` форка | 🟡 |
| WG-обфускация: wg-obfuscator, Phobos, wgobfs | `scripts/patch_mobile_obfs.py`, `core-patches/obfs` | патч применяется в iOS-сборке; ссылки `phobos://`, WG-конфиг с секцией `[instance]` (`links_wgconf.go`) | 🟡 |
| OpenVPN | `OpenVpn.kt` | импорт `.ovpn` (`vpnfiles.go`): несколько remote, inline ca/cert/key/tls-auth/tls-crypt(-v2)/secret, логин/пароль; файлы по путям и PKCS#12 отклоняются | 🟡 |
| OpenConnect | `OpenConnect.kt`, `ui/OpenConnectAuthDialog.kt` | ядро `with_openconnect`; форма входа сервера (логин, пароль, OTP, выбор группы) — `OpenConnectAuthView` через `handleAppMessage`; вход через браузер (SSO) не поддержан — как и на Android (обёртка ядра Rawline отвечает только на формы) | 🟡 |
| IKEv2, L2TP/IPsec | `Ipsec.kt` (патч ядра `patch_mobile_obfs.py`) | патч применяется; форма в редакторе (сервер, логин, PSK, ID, CA) | 🟡 |
| WARP (регистрация, MASQUE) | `bg/WarpRegistration.kt`, `ui/warp`, `patch_mobile_warp.py` | «+» → Cloudflare WARP: WireGuard или MASQUE (`RliosRegisterWarp`, `warp.go`); режим AmneziaWG (I1–I5 из `GenQuicSignature` ядра); WARP после другого сервера — цепочкой «сервер → WARP» | 🟡 |
| DNSTT / VayDNS (in-core режим) | `Dnstt.kt` | `dnst://` обе формы, бэкенды socks/ssh/shadowsocks/custom, резолверы udp/tcp/tls/https/system; `slipnet://` — см. SlipStream; диапазоны резолверов (DNSTT ≤ 256 адресов раскрываются, MasterDNS ≤ 65536 текстом) | 🟡 |
| MasterDNS (in-core режим) | `MasterDns.kt` | `dnst://…/masterdns/…`; `masterdns://` во всех формах: TOML lucx-ui (`v1/`), yptun (`v1?`), JSON WhiteDNS/Hidden-Node; `stormdns://` | 🟡 |
| Custom outbound / полный конфиг sing-box и Xray | `Custom.kt`, `ui/json` | импорт outbound'ов из JSON; полный конфиг sing-box в редакторе — запускается как есть, без портов и файлов, со своим TUN и oom-killer (`fullconfig.go`) | 🟡 |
| Цепочки (chain / detour) | `Chain.kt` | `groups.go`: хоп за хопом через `detour`, Xray только первым хопом; «+» → «Цепочка или автовыбор» | 🟡 |
| Автовыбор (urltest) | `AutoSelector.kt` | `groups.go`: outbound `urltest`, проверка раз в 5 мин и только пока туннель используется (`idle_timeout`) | 🟡 |
| Автоселектор (urltest/свой) | `AutoSelector.kt`, `bg/autoselector/*`, `core/mobile/autoselector.go` | `groups.go` (см. строку выше) | 🟡 |

### 3.2 Нативные транспорты (на Android — отдельные процессы)

Для каждого: исходник закреплён в `transport-sources.lock.json` / `native-transports.lock.json` RawlineMobile и
`transport-sources.lock.json` Rawline; iOS-план — пакет Go (или Rust staticlib), регистрирующийся через
`rlios.RegisterCarrier`, слушающий SOCKS на loopback; сборка из тех же коммитов.

| Транспорт | Android | Язык / исходник | iOS: план | Этап |
|---|---|---|---|---|
| qWDTT | `Qwdtt.kt`, `libqwdtt.so`, `scripts/prepare_android_qwdtt.py`, `bg/carrier/*` | Go, Rawline `qwdtt/` | ✅ `qwdtt/` в процессе (`RawlineCore/carriers/qwdtt`, `go/patches/patch_qwdtt_ios.py`), ссылки `qwdtt://config`, капча VK в WebView; ждёт проверки на устройстве | 4 |
| MRTT (+MDTT) | `Mrtt.kt`, `libmrtt.so`, `scripts/build_mrtt.sh` | Go, ttrroyy/MRTT `go_client` и `mdtt` | ✅ `go_client` + Rawline `script/prepare_mrtt.py` в процессе; ссылки `mrtt://` (AES-GCM); серверная привязка по HTTPS и по MDTT (TURN поверх DNS: клиент MDTT тоже в процессе, вместо `exec` — вызов библиотеки, остановка строкой STOP), свой аккаунт VK (слоты), MAX, VK Teams | 4b |
| CSQTT (+compat, rebirth, CSQTTR) | `Csqtt.kt`, `libcsqtt_*.so`, `libcsqttr.so`, `bg/carrier/CsqttEpoch.kt` | Rust (rust-client с приватным IPC) | ✅ мост qWDTT в процессе вызывает Rust-клиент из `RlCsqtt`/`RlCsqttCompat`/`RlCsqttr.framework` (`scripts/build_rust_ios.sh`, `go/patches/rust_ios.py`: `process::exit`, выход clap и остановка логгера убраны, точка входа C) на своём потоке, дескрипторы 0–2 — каналы моста, тот же `STOP`; ссылки `csqtt://` (открытые, `connect?v=2`, зашифрованные), без вызовов — Auto JS через аккаунт VK; не больше 10 воркеров | 6 |
| WDTT Plus (TARVIS) | `WdttPlus.kt`, `libwdttplus.so`, `bg/carrier/WdttPlus*.kt` | Go, Ivan4537/WDTT-Plus + `core-patches/carrier-socks/wdttplus` | ✅ старые ссылки `wdtt://` — на движке qWDTT, как на Android по умолчанию; `wdtt://connect?v=1` — свой клиент TARVIS в процессе (флаги как `privateConfig`, `START_CONFIG|` в stdin; connect-ip-go с патчем под quic-go 0.63), ≤ 18 воркеров. Источник «аккаунт»: TURN привязанного аккаунта VK отдаёт помощник qWDTT по loopback (`qwdtt.ServeAccountTURN`, патч десктопа `prepare_wdttplus_account.py`), один звонок на девять воркеров — выбор в меню профиля «Звонки VK» | 4b |
| FreeTurn | `Freeturn.kt`, `libfreeturn.so`, `bg/carrier/FreeTurnRetry.kt` | Go, free-turn-proxy + Rawline `freeturn/` | ✅ в процессе (`go/patches/patch_freeturn_ios.py`); Direct и режим VK (токен привязанного аккаунта VK); в расширении `turn.n`, `streamsPerCred` ≤ 8. VK Teams (`teams: true`) | 4b |
| olcRTC | `OlcRtc.kt`, `libolcrtc.so`, `carriers/olcrtc` | Go (pion WebRTC) | ✅ в процессе (`go/patches/patch_upstream_ios.py`), ссылки `olcrtc://`, мост только TCP там, где транспорт без UDP; MAX и WB Stream DataChannel — профилем JSON с `token`, как на Android (в ссылке токена нет); память pion — замер на устройстве | 4b |
| OpenFlux / OpenFluxKey | `OpenFlux.kt`, `OpenFluxKey.kt`, `carriers/openflux*` | Go | ✅ оба в процессе, ссылки `openflux://v1/` и `openflux://import?data=`; проверка Яндекса — WebView с возвратом куки | 4b |
| DNS-туннели: DNSTT/VayDNS (процесс), MasterDNS/StormDNS, CottenDNS, Soar | `DnsTunnel.kt`, `libdnstun.so`, `libmasterdns.so`, `libcottendns.so`, `libsoar.so`, `carriers/dnstun` | Go | ✅ DNSTT/VayDNS/MasterDNS — исходящие ядра; `stormdns://` (WhiteDNS) → MasterDNS ядра; CottenDNS и Soar в процессе (`cottendns://`, `soar://`) | 4b |
| SlipStream | `DnsTunnel.kt` (`type=slipstream`), `libslipstream.so` | Rust (slipstream-rust, picoquic + OpenSSL на C) | ✅ `RlSlipstream.framework` (picoquic через cmake под iOS, OpenSSL vendored), запускается в процессе помощником dnstun RawlineMobile (VayDNS); слушает Unix-сокет во временной папке расширения; ссылки `slipnet://` и SlipStream в `dnst://` | 6 |
| SSTP | `Sstp.kt`, `libsstp.so`, `carriers/sstp` | Go (свой PPP/SSTP стек) | ✅ в процессе, ссылки `sstp://` | 4b |
| AIVPN | `Aivpn.kt`, `libaivpn.so` | Rust, infosave2007/aivpn | ✅ собственное iOS-ядро апстрима `aivpn-ios-core` (staticlib, `scripts/build_aivpn_ios.sh` → `AivpnCore.xcframework`, отдельный CI-джоб) в процессе: `aivpn_run_tunnel` на одном конце datagram-socketpair, на другом — userspace-стек gVisor (wireguard-go netstack) за SOCKS5-мостом с учёткой запуска (`go/rlios/carrier_aivpn_core.go`, `socks.go`), так что маршрутизация и цепочки работают; ключ устройства хранится в App Group. Мост только TCP; одна AIVPN-сессия на процесс | 6 |
| S3 Bypass | `S3Bypass.kt`, `libs3bypass.so` | Go, Xray-core-fedarisha | ✅ пакет `proxy/fedarisha` форка встроен в Xray ядра (`go/patches/patch_fedarisha_ios.py`, тот же коммит, что у Android), профиль — outbound Xray за SOCKS-мостом, как xhttp; импорт JSON `s3bypass` и Xray-конфига приложения S3 Bypass (`links_s3.go`) | 6 |
| VK call hash / ссылки звонков | `VkCallHash.kt` | Kotlin | ✅ `stripVKHash` в `rlios/links_native.go` | 4 |

Мосты MRTT, WDTT Plus и CSQTT в `qwdtt/` запускают отдельные бинарники (`exec.Command`): в расширении iOS
процессов нет, поэтому каждый транспорт перенесён в процесс сам (CSQTT — через `csqtt_child_ios.go`, который
патчер qWDTT кладёт вместо `exec`). Одновременно работает один клиент CSQTT и один SlipStream: у библиотеки
одни stdin/stdout и один сигнал остановки.

Объединение go.mod (`go/patches/merge_gomod.py`): общие модули остаются как в ядре, но MVS всё же поднял
несколько: brotli 1.2.3→1.2.7, gorilla/websocket 1.5.3→1.5.4-pre, reedsolomon 1.12.3→1.13.3, pion/dtls
3.1.5→3.1.9, zap 1.27.1→1.28.0; `pion/transport/v4` переписан на v5 (его требует pion/turn 5.1 у FreeTurn).
sing-box и Xray с ними собираются, CI проверяет конфиги ядром.

### 3.3 VK / VK Teams / MAX: учётные записи и TURN-креды

| Функция | Android | iOS: план | Этап |
|---|---|---|---|
| Аккаунты VK | `bg/carrier/VkRelayLogin.kt`, `VkRelayOAuth.kt`, `AccountLab.kt` | ✅ `App/VKAccount.swift` + `App/AccountTransfer.swift`: входа в приложении нет — аккаунты импортируются профилем аккаунтов (JSON, `docs/accounts-import.md`) только в «Лаборатории аккаунтов»; 9 слотов в Keychain; в меню профиля выбирается аккаунт (или VK Teams), без выбора — первый | 5 |
| Аккаунты MAX | `bg/carrier/MaxAccount.kt`, `AccountLab.kt` | ✅ `App/MAXAccount.swift`: тот же профиль аккаунтов (токен, группа, устройство, UA), 9 слотов в Keychain; аккаунт выбирается в меню профиля MRTT; MRTT на MAX → `turn_account` provider max | 5 |
| Капча VK (headless + ручная) | `HeadlessCaptcha.kt`, `CarrierCaptchaBridge.kt`, `ui/MobileCaptchaController.kt`, `CaptchaAutoScripts.kt` | ✅ ручная: WKWebView в приложении (VK: success_token, OpenFlux: куки), локальное уведомление из расширения, когда приложение в фоне; автопопытка (нажатие «Я не робот» с паузами оригинала) в окне капчи приложения, слайдер — пользователю. ⛔ скрытый WebView в процессе туннеля: WebKit не помещается в лимит памяти Network Extension | 4–5 |
| TURN-аккаунты, пул, ротация | `TurnAccountHelper.kt`, `CarrierPool.kt`, `NativeSessionPolicy.kt` | 🟡 VK Teams (гостевые звонки) для MRTT, qWDTT, WDTT Plus, FreeTurn — выбор в меню профиля «Звонки VK»; аккаунт VK по слотам. сессионная политика (`session_policy.go`, порт NativeSessionPolicy): фатальные отказы сервера останавливают транспорт с понятной причиной, при недоступном звонке qWDTT перезапускается со следующего хеша, тесты в приложении не трогают сервер, чью сессию держит туннель (процессы раздельны, поэтому вместо общего пула — пропуск); выбор аккаунта VK/MAX на профиль. Автоматической ротации аккаунтов на Android нет (ротируются только хеши — перенесено) | 5 |
| Account Lab | `bg/carrier/AccountLab.kt`, `ui/AccountLabFragment.kt` | ✅ девять слотов VK и девять MAX (Настройки → Лаборатория аккаунтов); аккаунты добавляются только импортом профиля аккаунтов там же (файл или буфер), есть экспорт; выбор аккаунта в меню профиля с отметкой текущего | 5 |
| Hash check / health | `CarrierHashCheck.kt`, `NativeTransportHealth.kt`, `NativeProbeStartupGate.kt` | 🟡 проверка хешей qWDTT/WDTT Plus/CSQTT (`-check-hashes` в процессе приложения, только вердикт) — `HashCheckView`. проверка CSQTT (`--validate-vk-hashes` клиента в процессе приложения). мониторинг транспортов (`health.go`, порт NativeTransportHealth): стадии, число потоков, сторож в расширении перезапускает потерявший связь транспорт на тех же портах и останавливает при неверном пароле; статус на главном экране | 5 |

### 3.4 Остальные функции

| Функция | Android | iOS: план | Статус |
|---|---|---|---|
| Импорт: буфер обмена, ввод ссылки | `ui/MainActivity.kt`, `outbound/import` | `ProfileStore.importText` | 🟡 |
| Импорт: QR (камера, фото), QR сервера | `ui/ScannerActivity.kt` | `QRScannerView` (AVFoundation); QR с фото (PhotosPicker + CIDetector); QR-код ссылки сервера в меню профиля | 🟡 |
| Импорт: файл, Clash YAML | `outbound/import/ClashYaml.kt` | `fileImporter` + `links_clash.go`: ss (obfs/v2ray-plugin), vmess, vless (+REALITY, xhttp), trojan, hysteria2, tuic, socks5/http, anytls, wireguard/AmneziaWG, ssr, snell, ssh; proxy-groups Clash пропускаются | 🟡 |
| Deep link `rawline://import?url=` | — | `onOpenURL` | 🟡 |
| Подписки: base64/строки | `group/SubscriptionFetch.kt` | `ProfileStore.update` + `ParseLinks`; UA Happ, по желанию заголовки HWID | 🟡 |
| Подписки: автообновление | `group/SubscriptionUpdater.kt` | при открытии приложения и в фоне (`BGAppRefreshTask`), по интервалу провайдера (по умолчанию 12 ч), отключается для подписки | 🟡 |
| Подписки: метаданные, фильтры, шифрование, маршруты провайдера, фоновое расписание | `group/Subscription*.kt`, `ProviderRoute*.kt` | ✅ `go/rlios/subscription*.go`: ссылки happ:// incy:// ssconnect.app (crypt1–5, проверены на 170 векторах RawlineMobile), ответы с Encrypt-Tag, subscription-userinfo/profile-title/announce/интервал, фильтры по имени, маршрутизация Happ → правила для серверов подписки; экран подписки `SubscriptionView` | 🟡 |
| Пинг (URL-тест) всех серверов | `bg/test/UrlTestRunner.kt`, `core/mobile/test.go` | `RliosURLTest`: одна проб-конфигурация в процессе приложения, кнопка «Пинг»; нативные транспорты стартуют в процессе приложения на время теста (один профиль каждого вида за проход, таймаут 15 с) | 🟡 |
| Редактор профиля (JSON outbound sing-box/Xray), ручное добавление | `ui/profile/*` | `ProfileEditorView`, проверка ядром перед сохранением; формы по типам (основное, TLS, транспорт) поверх JSON и шаблоны новых профилей (`App/ProfileForm.swift`) | 🟡 |
| IP-тест (выходной IP, страна) | `bg/test/IpTestRunner.kt` | `RliosIPTest`, меню сервера «Узнать IP и страну» | 🟡 |
| Тест скорости / тесты сервисов | `bg/test/*`, `servicetest.go` | `RliosSpeedTest`/`RliosServiceTest`, меню сервера «Скорость и сервисы» | 🟡 |
| Маршрутизация, rule-set, geo | `route/*`, `ui/route`, `MobileRoutingFragment.kt`, `ProviderRouting*` | «Российские сайты напрямую» (суффиксы .ru/.su/.рф + geoip-ru), свои remote rule-set (напрямую / прокси / блок), кэш в `cache.db`; маршруты провайдера подписки (Happ routing: geosite/geoip rule-set SagerNet, домены, IP) | 🟡 |
| DNS-настройки | `ui/settings`, `DnsServerSuggestions.kt` | `SettingsView` | 🟡 |
| Статистика, соединения, графики | `bg/LiveStats.kt`, `ui/CurrentConnectionsFragment.kt`, `LiveGraphsFragment.kt` | clash API на 127.0.0.1:19190 с секретом установки: трафик, соединения (закрытие), график — `App/Stats.swift` | 🟡 |
| Журнал | `ui/LogcatFragment.kt` | файл в App Group, `LogView` | 🟡 |
| Деплой сервера по SSH (MRTT, qWDTT, CSQTT, WDTT Plus, FreeTurn), управление клиентами, QR | `deploy/*` (~8,8 тыс. строк Kotlin, из них WDTT Plus Exit — 4,4 тыс.), `ui/Deploy*`, `*ClientsActivity.kt` | Go-SSH (`golang.org/x/crypto/ssh`) в фреймворке, экраны SwiftUI | 🟡 `go/rlios/deploy*.go` + `App/Deploy.swift`: установка и удаление qWDTT, CSQTT, MRTT, FreeTurn, olcRTC (ключ хоста до отправки пароля, sudo через stdin, установщики по SHA-256, автопорты, откат qWDTT), клиенты FreeTurn; серверы в Keychain. Админка qWDTT/MRTT (`deploy_admin.go`, пиннинг сертификата, MRTT через SSH): доступы, устройства, срок, ссылки; подписки MRTT на несколько узлов (общий срок, токен допуска, откат при сбое — `AdminCreateSubscription`, `App/MRTTSubscriptions.swift`). WDTT Plus: подключение установленного сервера (ключ хоста + проверка главного пароля) и админка (`deploy_wdttplus_admin.go`, `App/WdttPlusAdmin.swift`: доступы, ссылки, отвязка устройства, срок, хеши, настройки, резервные копии). QR ссылок. ⛔ установка/удаление WDTT Plus из iOS (слой сохранности данных WDTT Plus Exit, ~5,6 тыс. строк) — ставится с Android/компьютера | 7 |
| Бэкап/восстановление, WebDAV, формат `.rwl` | `database/backup/*` | 🟡 своя копия JSON (серверы, подписки, настройки) через Share Sheet; восстановление из `.rwlbackup`/`.thrbackup` десктопа/Android (контейнер — Go `ExtractBackupDatabase`, база — системный SQLite); WebDAV (Настройки → WebDAV): та же папка, что у десктопа и Android, загрузка своей копии, список и восстановление; пароль в Keychain. запись `.rwlbackup` (база в схеме десктопа + контейнер THRN из Go) | 5 |
| Виджет, Quick Settings tile, ярлыки | `appwidget`, `bg/TileService.kt`, `Quick*Shortcut.kt` | ✅ App Intents (Команды, Siri, кнопка действия); виджет WidgetKit (состояние, сервер, переключатель на iOS 17+); переключатель Пункта управления `ControlWidget` (iOS 18). Виджет и переключатель запускают туннель с последним собранным приложением конфигом | 5 |
| Per-app proxy | `TunApplicationPolicy.kt`, `AppListActivity.kt` | только через MDM (§2.3.1) | ⛔ из приложения |
| Дополнительные ядра / загрузка бинарников | `update/*` | — | ⛔ (App Store 2.5.2) |
| Обновления приложения | `update/*` | TestFlight / App Store | ⛔ своё обновление |
| Дашборд sing-box (clash API) | `bg/SingBoxDashboard.kt` | сервис `api` ядра на 127.0.0.1:19191 с sing-box-dashboard из бандла, WKWebView только на loopback | 🟡 |
| Диагностика | `bg/CoreDiagnostics.kt`, `core/mobile/diagnostics.go` | отчёт с маскировкой (ссылки, IP, ключи) через Share Sheet в журнале | 🟡 |
| Локализация | `res/values*` | ✅ String Catalog (`App/Localizable.xcstrings`, `Widget/…`): ru — исходный язык, en — перевод всех строк интерфейса; ошибки ядра и транспортов — на английском, как на Android | 🟡 |

## 4. Замеры (CI, этап 1)

| Что | Размер |
|---|---|
| `RawlineCore.xcframework`, срез ios-arm64 (статическая библиотека, этап 1, с gVisor) | 93 МБ |
| `RawlineTunnel.appex` после линковки (Release, `-s -w`) | 75 МБ на диске |
| `Rawline-unsigned.ipa` (приложение + расширение) | 50 МБ |

Размер на диске не равен потреблению памяти: код — чистые страницы файла и в лимит ~50 МБ (physical footprint)
не входит, считаются кучи Go и Swift, стеки горутин и буферы. Первый замер footprint на устройстве — этап 2.
Ядро линкуется и в приложение (разбор ссылок, проверка конфига, позже тесты пинга и деплой); если размер IPA
станет проблемой — вынести общий код во встроенный динамический фреймворк (один экземпляр на диске).

## 5. Этапы и что осталось

Этапы 1–7 (ядро и туннель, ссылки и редактор, VK-транспорты, остальные транспорты, аккаунты и бэкапы,
Rust-транспорты, деплой по SSH) выполнены: всё из таблиц §3 со статусом ✅/🟡 собирается в CI
(ядро, каждый транспорт под iOS и Linux, приложение). Подробности — в истории коммитов ветки `dev`.

**Осталось — полный список (19.12, после сверки всех экранов Android):**

A. Интерфейс 1:1 с Android (эталон — скриншоты workflow «RawlineMobile UI»):
1. ✅ Тема: палитры `MobilePalette` (OLED-чёрная, серая, пастельная; светлая/тёмная), шрифт Geologica, стеклянные карточки, иконки.
2. ✅ Главный экран (`MobileHomeFragment`): кнопки ⋯ и настроек, выбор группы и «+», кнопка-«орб» (`MobileOrbArtwork`, волна и свечение), статус, таймер, сервер, скорость, «Проверить текущее соединение», заголовок списка с пингом и ⋯, метка маршрутизации, карточки серверов (флаги, пинг, шеврон), свайпы.
3. ✅ Настройки — карточки с иконками и все подэкраны в том же стиле (общие, TUN и прокси, ядро, DNS, маршрутизация, подписки, лаборатория аккаунтов, деплой, оформление, бэкап, журнал, о программе).
4. ✅ Редакторы профиля и подписки, меню подписки, листы и диалоги (`MobileSheetDialog`, `MobileSelector`), анимации переходов.
5. ✅ Флаги стран (259 из assets Android).
6. ✅ Редактор раскладки главного экрана и обучение (`MobileLayoutEditor`, `MobileLayoutTutorial`).

B. Функции, которых ещё нет:
7. ✅ Профили маршрутизации: несколько профилей, редактор правил, импорт, быстрое переключение, выбор rule-set (`ui/route/*`).
8. ✅ Тестер маршрутов (`RouteTesterActivity`).
9. ✅ Раздача прокси в локальную сеть (`LanSharingSettings`).
10. ✅ Экран состояния автовыбора (`AutoSelectorStatusActivity`).
11. ✅ Значения по умолчанию для импорта ретрансляторов (`RelayImportDefaults`).

Как сделано (20.12): `App/Mobile/*` — палитры и стекло (`MobileTheme`), «орб» на Canvas (`OrbView`), главный экран
вместо вкладок (`MobileHome`), карточки настроек и подэкраны (`MobileSettings`), раскладка и обучение (`MobileLayout`);
все формы и списки — на палитре (`.mobileForm()`). Шрифт Geologica (OFL), флаги flag-icons (MIT) в `Resources/Flags`.
Маршрутизация: `App/RouteProfiles.swift` + `rlios.Settings.RouteProfile`, тестер `rlios.RouteTest` (удалённые rule-set
офлайн не оцениваются — так и показано). LAN: `rlios.Settings.LANShare` (mixed на 0.0.0.0:2080, логин по желанию).
Автовыбор: clash API `/proxies` и `/group/<tag>/delay` (нужна включённая статистика). Режимы по умолчанию:
`rlios.SetRelayImportDefaults` (VK Teams для CSQTT на iOS не подключён — у карьера нет такого входа).
Отличия от Android: нет переключателей режима VPN/прокси (на iOS только туннель), поэтому их нет и в раскладке.

Из vk-turn-proxy-ios (anton48, GPL-3.0; сверено 20.12): смена сети сбрасывает соединения ядра только при
настоящей смене (интерфейс или шлюз, возврат после потери), а не на каждое событие NWPathMonitor; после
сна или «заморозки» расширения сторож транспортов считает пороги заново и не перезапускает живые
TURN-сессии (лишний вход в VK и капча); `stopTunnel` отвечает не позже 3 с; рабочий каталог расширения —
App Group, иначе профиль капчи и файлы MRTT молча не сохранялись. Отпечаток браузера: окно ручной капчи
сохраняет то, что страница VK сама отправила о WebKit этого iPhone (`device` из componentDone, `browser_fp`
из check, UA), в `work/vk_profile_captured.json` — только после пройденной капчи. Автоматический решатель
qWDTT/MRTT/WDTT Plus (`go/patches/carrierpatch.py` captured_captcha) делает первую попытку от этого лица
целиком (TLS Safari iOS 26, тот UA, без Client Hints), следующие — со своей ротацией; после трёх неудач
подряд снятый отпечаток не используется, пока не снят новый. Эффект проверяется только на устройстве.

C. Проверка:
12. Зелёный CI на последнем коммите (идёт).
13. Проверка на iPhone и TestFlight — пользователь (нужны устройство и аккаунт Apple Developer).

D. Невозможно на iOS (⛔): установка/удаление WDTT Plus с iPhone (подключение и админка есть); скрытая капча в расширении; per-app VPN без MDM (`AppManagerActivity`); загрузка ядер и своё обновление; вход OpenConnect через SSO (нет и на Android).

## 6. Как добавить нативный транспорт

1. Закрепить исходник (коммит + sha256 бандла) как в RawlineMobile `transport-sources.lock.json`.
2. В `scripts/prepare_core_ios.sh` положить пакет в `RawlineCore/carriers/<name>` (образец —
   `go/patches/patch_qwdtt_ios.py`: `package main` → библиотека с `Run`, stdin/stdout → `io.Reader`/`io.Writer`)
   и слить его go.mod (`go/patches/merge_gomod.py`); файл `go/rlios/carrier_<name>_core.go` с
   `func init() { RegisterCarrier("<name>", ...) }`, а ссылка разбирается в `Profile.Carrier`.
3. `Carrier.Start` получает `CarrierSpec.PrivateConfig()` — тот же JSON, что `privateConfig()` на Android, с
   портами этого запуска; config builder уже поставил `socks`-outbound на `SOCKSPort`.
4. Строки протокола (`CAPTCHA_SOLVE|`…) идут в колбэк `log` Start; ответы — `Carrier.Send`.
5. Замерить пик памяти расширения в Instruments; бюджет на транспорт — ≤ 15 МБ сверх ядра.

### Раунд по тестам на iPad (0.1.0)

- Смахивание строк: кнопки видны только в открытой полосе, строка не уходит в сторону без действий.
- Пинг и тест скорости из приложения идут мимо туннеля: `go/rlios/probe_iface.go` привязывает пробный
  sing-box/Xray к физическому интерфейсу (`App/ProbeNetwork.swift` следит за ним через NWPathMonitor), поэтому
  активный профиль пингуется, а пинги не завышены прохождением через TUN.
- Вход VK и MAX внутри приложения убран (WebView-вход и его строки); аккаунты — только профилем аккаунтов.
- Под кнопкой: подписка, флаг и сервер, таймер и «Память туннеля» со значком процессора; кнопка сжимается
  только диском (0.92, как `pressAnimator`), кадры рисуются в одном слое (`drawingGroup`).
- Свайп «Поделиться» (сервер и подписка) открывает на месте кнопок маленькие плашки вариантов — URL, QR-код,
  JSON, у подписки ещё «Профили» — как `MobileSwipeTile.showShareChoices`, без большого окна; плашки не
  закрываются сами, пока не выбран вариант. Сервер: у автовыбора — кнопка состояния, закрепить/открепить,
  удаление сразу (как на Android).
- Подписки: свайп в выборе группы и в «Подписках» — поделиться и удалить (в «Подписках» ещё обновить);
  заголовок подписки на главном — свайп вбок к соседней подписке, долгое нажатие — её настройки; двойное нажатие — «Подписки», а при скрытом выборе подписки обычное нажатие — выбор группы.
- iPad во весь экран (в любой ориентации) — раскладка компьютерной версии: слева кнопки
  и кнопка подключения, справа список серверов во всю высоту (`MobileHome.wideBody`).
- Перетаскивание (как `MobileReorder`): удержать сервер или подписку и тащить — строки расступаются;
  закреплённые меняются местами только с закреплёнными; порядок сохраняется по отпусканию.
- Редактор раскладки — как `MobileLayoutEditorActivity`: миниатюра главного экрана в форме устройства, части
  дрожат в «дышащих» пунктирных рамках; удержать и тащить — над списком или под ним, по любую сторону от кнопки;
  щипок — размер верхних кнопок и кнопки подключения; двойное нажатие на верхние кнопки — их вид; кнопки на рамке —
  прокрутка вместе со списком (общая рамка со списком), вид плиток, убрать/вернуть выбор подписки; у плиток минус/плюс.
  Главный экран понимает все эти настройки (верхние кнопки внизу, порядок частей, плитки быстрого доступа).
  Переключателей VPN/прокси на iOS нет — их вариантов в редакторе тоже нет.
