# Rawline for iOS

iOS-порт [RawlineMobile](https://github.com/ttrroyy/RawlineMobile): SwiftUI-приложение и Network Extension
(`NEPacketTunnelProvider`) на ядре [Rawline](https://github.com/ttrroyy/Rawline) (sing-box + Xray), собранном
через gomobile в `RawlineCore.xcframework`.

Статус переноса, ограничения iOS и план по этапам — в [PORTING.md](PORTING.md).

## Сборка

Всё собирает CI на macOS ([`.github/workflows/ios.yml`](.github/workflows/ios.yml)):

1. `core` — `scripts/build_core_ios.sh` берёт `core/` из Rawline на коммите из `core.properties`, добавляет
   darwin-хелперы (`go/patches`) и пакет `go/rlios`, собирает `RawlineCore.xcframework` (ios-arm64 + симулятор).
2. `app` — `xcodegen generate` по `project.yml`, `xcodebuild` без подписи, артефакт `Rawline-unsigned.ipa`.

Локально на Mac: `brew install xcodegen`, Go и gomobile (`github.com/sagernet/gomobile` той же версии),
`bash scripts/build_core_ios.sh <путь к Rawline>`, `xcodegen generate`, открыть `Rawline.xcodeproj`, указать
свою команду (Team) для обоих таргетов. Для Network Extension нужен платный Apple Developer аккаунт
(entitlement `packet-tunnel-provider` и App Group `group.app.rawline.ios`).

## Структура

| Путь | Что |
|---|---|
| `App/` | приложение SwiftUI: серверы, подписки, настройки, журнал |
| `Tunnel/` | `PacketTunnelProvider`: запускает ядро в расширении |
| `Shared/` | общее для обоих таргетов (App Group, модели) |
| `go/rlios/` | Go-слой: разбор ссылок/подписок, сборка конфига sing-box, мост к NE, реестр нативных транспортов |
| `go/patches/` | дополнения к `RawlineCore/mobile` для darwin (utun fd, dup) |

## Лицензия

GPL-3.0, как у RawlineMobile.
