<div align="center">

<img src="App/Assets.xcassets/AppIcon.appiconset/icon-1024.png" width="128" alt="Rawline">

# RawlineIOS

**iOS-клиент на ядрах sing-box и Xray**

![iOS](https://img.shields.io/badge/iOS-24292f?style=flat-square&logo=apple&logoColor=white)
![Swift](https://img.shields.io/badge/Swift-24292f?style=flat-square&logo=swift&logoColor=F05138)
![Go](https://img.shields.io/badge/Go-24292f?style=flat-square&logo=go&logoColor=00ADD8)
[![sing-box](https://img.shields.io/badge/sing--box-24292f?style=flat-square)](https://github.com/SagerNet/sing-box)
[![Xray](https://img.shields.io/badge/Xray-24292f?style=flat-square)](https://github.com/XTLS/Xray-core)

</div>

Порт [RawlineMobile](https://github.com/ttrroyy/RawlineMobile) на iPhone и iPad (iOS 16 и новее) с тем же интерфейсом. Помимо стандартных протоколов sing-box и Xray поддерживает MRTT, qWDTT, CSQTT, WDTT Plus, FreeTurn, olcRTC, OpenFlux, DNS-туннели, AIVPN, SSTP и обфускацию WireGuard - с подписками, тестом пинга и профилями маршрутизации.

## Скачать

Сборки раздаются через TestFlight. Публичных релизов пока нет.

## Особенности

**Новые протоколы.** Клиенты MRTT, qWDTT, CSQTT, WDTT Plus, FreeTurn, olcRTC, OpenFlux и DNS-туннелей встроены в само приложение: отдельные процессы на iOS запускать нельзя, поэтому они работают внутри VPN-расширения. В остальном это обычные профили: с маршрутизацией, цепочками и тестом пинга.

**Капча VK.** Открывается в окне приложения. Сначала приложение само нажимает «Я не робот», а если VK показывает слайдер, его проходит пользователь. Если приложение в фоне, приходит уведомление. Отпечаток браузера из пройденной вручную капчи используется в следующих, автоматических.

**Память.** VPN-расширению iOS дают около 50 МБ. Go-ядро держит свою память ниже 30 МБ, а при нехватке закрывает часть соединений, чтобы система не завершила туннель. Тяжёлые проверки и деплой выполняются в самом приложении, а не в расширении.

**Деплой сервера.** Сервер MRTT, qWDTT, CSQTT или FreeTurn можно развернуть на VPS по SSH прямо из приложения, управлять клиентами и сразу получить ссылку или QR-код профиля. К уже установленному серверу WDTT Plus можно подключиться и управлять им.

## Протоколы

| Тип | Протоколы |
|---|---|
| Стандартные | VLESS, VMess, Trojan, Shadowsocks, ShadowsocksR, SOCKS, HTTP(S), SSH |
| QUIC | Hysteria, Hysteria2, TUIC, MASQUE |
| VPN | WireGuard, AmneziaWG, OpenVPN, OpenConnect, SSTP, AIVPN |
| Другие прокси | ShadowTLS, NaïveProxy, AnyTLS, Mieru, Snell, Juicity, TrustTunnel |
| VK и WebRTC | MRTT, qWDTT, CSQTT, WDTT Plus, FreeTurn, olcRTC, OpenFlux |
| DNS-туннели | DNSTT, VayDNS, SlipStream, MasterDNS, CottenDNS, Soar |
| Обфускация WireGuard | wg-obfuscator, Phobos, wgobfs |

Также поддерживаются полные конфиги sing-box и Xray и цепочки прокси.

## Отличия от Android

- Работает только как VPN-туннель: отдельного режима прокси нет.
- Раздельного VPN по приложениям без MDM iOS не даёт. Вместо него в правилах маршрутизации можно выбрать приложения: их трафик узнаётся по адресам сервисов.
- Сервер WDTT Plus ставится с Android или компьютера; с iPhone к нему можно подключиться и управлять им.
- Дополнительных ядер и собственных обновлений нет: обновления идут через TestFlight и App Store.

Подробное сравнение с Android - в [PORTING.md](PORTING.md).

## Сборка

Собирает CI на macOS-раннерах: [`.github/workflows/ios.yml`](.github/workflows/ios.yml). Go-ядро (`RawlineCore.xcframework`) собирается через gomobile, Rust-клиенты - в отдельные фреймворки, проект Xcode генерируется из [`project.yml`](project.yml) через XcodeGen. Исходники сторонних протоколов скачиваются из закреплённых коммитов оригинальных репозиториев ([`scripts/prepare_core_ios.sh`](scripts/prepare_core_ios.sh)).

## Лицензия

[GPL-3.0](LICENSE). У клиентов сторонних протоколов свои лицензии.

## Благодарности

- Ядра: [SagerNet/sing-box](https://github.com/SagerNet/sing-box), [XTLS/Xray-core](https://github.com/XTLS/Xray-core), [RawlineCore](https://github.com/ttrroyy/Rawline)
- Основа клиента: [RawlineMobile](https://github.com/ttrroyy/RawlineMobile), [ThroneForAndroid](https://github.com/throneproj/ThroneForAndroid), [Throne](https://github.com/throneproj/Throne)
- VK и WebRTC: [MRTT](https://github.com/ttrroyy/mrtt), [amurcanov/csqtt](https://github.com/amurcanov/csqtt), [WDTT Plus](https://github.com/Ivan4537/WDTT-Plus), [free-turn-proxy](https://github.com/hackdiaz-dev/free-turn-proxy), [olcRTC](https://github.com/openlibrecommunity/olcrtc), [OpenFlux](https://github.com/p1neappleXpress/OpenFlux), [vk-turn-proxy-ios](https://github.com/anton48/vk-turn-proxy-ios)
- DNS-туннели: [dnstt](https://www.bamsoftware.com/software/dnstt/), [VayDNS](https://github.com/net2share/vaydns), [slipstream-rust](https://github.com/Mygod/slipstream-rust), [MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN), [CottenDNS](https://github.com/TaJirax/cottenDNS), [Soar](https://github.com/getlantern/soar)
- VPN: [AIVPN](https://github.com/infosave2007/aivpn), [SwiftSSTP](https://github.com/alichdrdzn/swiftsstp)
- Обфускация WireGuard: [wg-obfuscator](https://github.com/ClusterM/wg-obfuscator), [Phobos](https://github.com/Ground-Zerro/Phobos), [xt_wgobfs](https://github.com/infinet/xt_wgobfs)
- Прочее: [flag-icons](https://github.com/lipis/flag-icons), шрифт [Geologica](https://fonts.google.com/specimen/Geologica)
