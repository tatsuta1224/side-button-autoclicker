@echo off
rem Windows上でソースからビルドする場合（Go が必要です: https://go.dev/dl/）
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
go build -trimpath -ldflags "-H windowsgui -s -w" -o SideButtonAutoClicker.exe main.go
echo Done: SideButtonAutoClicker.exe
pause
