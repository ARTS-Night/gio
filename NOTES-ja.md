# Gio の改造メモ（Linux のファイルドロップ）

本家 [gioui.org](https://gioui.org)（[GitHub](https://github.com/gioui/gio)）の main `e415f053` に、2つの変更を加えたものです。本家へは何も送っていません。
ライセンスは本家のまま（Unlicense または MIT）です。

差分は、このリポジトリの `main...linux-file-drop` の比較で見られます。

## 1. X11 / Wayland のファイルドロップ

**困ったこと:** `e415f053` の時点では、ファイルドロップは Windows と macOS だけで、Linux の `SetFileDropEnabled` は空の関数でした。

**方針:** アプリ側の書き方を変えないように、本家の既存の仕組みに合わせました。ドロップは `text/uri-list` の `DataEvent` として届き、中身はファイルの URI の一覧です。

- **X11**（`app/os_x11_drop.go`）: XDND バージョン5。`XdndAware` を付けて受け付けを知らせ、`XdndDrop` を受けたら `XConvertSelection` で一覧を取り出します。
- **Wayland**（`app/os_wayland.go`）: `wl_data_device` の enter / motion / drop を実装しました。一覧はパイプで受け取ります。送り側が遅くてもイベントループが止まらないように、別の goroutine で読み、10秒で打ち切ります。
- **共通**（`app/os_unix.go`）: 受け取る一覧は 1 MiB までです。

## 2. 再描画の要求が失われる不具合（`app/window.go`）

フレームの処理中に `Invalidate` を呼ぶと、要求が捨てられることがありました。プログラムが古い状態を描いた後だと、画面が更新されないままになります。要求を覚えておき、次に受け付けられる時点で出し直すようにしました。

## 確認したこと・していないこと

- 確認: Xvfb（X11）と、入れ子の sway（Wayland）で、実際のドラッグ＆ドロップが動くこと。
- 未確認: GNOME や KDE の実機。
- 未対応: X11 の `INCR`（大きなデータの分割転送）。

## 使い方

`go.mod` で `gioui.org` をこのソースに差し替えます。

```
replace gioui.org => ./third_party/gio
```

[CyberChefGO](https://github.com/ARTS-Night/CyberChefGO) の `third_party/gio` は、この内容を取り込んだものです。
