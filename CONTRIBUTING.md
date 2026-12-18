# Разработка WinDTT

Используйте Go 1.26. В репозитории три Go-модуля. Корневой модуль содержит приложение, `go_client/` содержит движок, а `server_src/` содержит сервер для Linux. У каждого модуля есть свои `go.mod` и `go.sum`.

## Linux

На Ubuntu 24.04 или 26.04 установите зависимости и запустите сборку из корня клона.

```bash
sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev libayatana-appindicator3-dev
bash patches/go-client/apply.sh
bash build-linux.sh
go test -mod=readonly -tags webkit2_41 ./...
go vet -mod=readonly -tags webkit2_41 ./...
```

Для проверки движка и сервера на Linux amd64 выполните отдельные команды.

```bash
go -C go_client test -mod=readonly -timeout 4m ./...
go -C go_client vet -mod=readonly ./...
go -C server_src test -mod=readonly ./...
go -C server_src vet -mod=readonly ./...
```

## Windows

Установите Git for Windows и Go. Установите Wails и убедитесь, что `git`, `go` и `wails` доступны в PowerShell.

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@v2.16.0
.\build.ps1
go test -mod=readonly ./...
go vet -mod=readonly ./...
```

## macOS

Используйте Go, Wails v2.16.0 и Xcode Command Line Tools. Сборка universal включает сайдкар для amd64 и arm64. Команды для обеих архитектур, подписи и упаковки находятся в задании macOS. [.github/workflows/build.yml](.github/workflows/build.yml)

## Изменения и выпуски

Делайте изменения в отдельной ветке. В PR опишите результат для пользователя и укажите, какие проверки запускали. Для сообщения об ошибке предпочитайте обезличенный экспорт лога. Персональные конфиги, ключи и результаты сборки хранятся вне исходников.

`go_client/`, `server_src/` и `assets/deploy.sh` синхронизируются из upstream. Если меняете реализацию в `go_client/`, обновите соответствующий патч и проверьте его повторное наложение. [Патч движка](patches/go-client/README.md)

Для релиза обновите `AppVersion` в `app.go` и `info.productVersion` в `wails.json`. После успешного CI отправьте в GitHub тег с тем же номером и префиксом `v`, например `v0.3.16`. GitHub Actions соберёт пакеты из коммита с тегом, приложит лицензию и контрольные суммы и опубликует GitHub Release.
