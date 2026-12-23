# サイドボタン連打マクロ (SideButtonAutoClicker)

Windows用のシンプルな自動連打ツールです。

マウスの**サイドボタン（戻る/進む）を押しながら左クリック**すると即座に自動連打を開始し、
**右クリック**を押すまで連打を続けます（Escキーでも停止できます）。
サイドボタンや左ボタンを離しても連打は続きます。

## ダウンロード

[Releases](../../releases) から `SideButtonAutoClicker.exe` をダウンロードして、
ダブルクリックで起動してください。インストールは不要です。

> 署名のない exe のため、初回起動時に Windows SmartScreen の警告が表示される場合があります。
> 「詳細情報」→「実行」で起動できます。

## 設定

小さな設定ウィンドウで以下を変更でき、設定は自動で保存されます
（exe と同じフォルダの `config.json`、書き込めない場合は
`%APPDATA%\SideButtonAutoClicker\config.json`）。

| 設定 | 初期値 |
| --- | --- |
| 有効/無効 | 有効 |
| 連打速度 | 50回/秒（1〜200） |
| 使用するサイドボタン | 両方（戻る・進む）／戻る(X1)／進む(X2) |
| サイドボタンの通常動作（戻る/進む）を無効化 | ON |
| 停止時の右クリックを無効化（メニューを開かない） | ON |
| 開始/停止時に音を鳴らす | ON |

最小化しても動作します。終了するにはウィンドウを閉じてください。

## 注意

- 管理者権限で動いているアプリ（ゲーム等）に対して使う場合は、
  このツールも右クリック→「管理者として実行」で起動してください。
- オンラインゲーム等ではマクロの使用が規約で禁止されている場合があります。
  使用は自己責任でお願いします。

## ビルド

[Go](https://go.dev/dl/) が必要です。

```bat
build.bat
```

または:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -s -w" -o SideButtonAutoClicker.exe main.go
```

タグ（例: `v1.0.0`）を push すると GitHub Actions が exe をビルドして
Release に添付します。

## ライセンス

[MIT License](LICENSE)
