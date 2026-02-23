# CLAUDE.md

このファイルはClaude Code (claude.ai/code) がこのリポジトリで作業する際のガイダンスを提供します。

## プロジェクト概要

オフラインOCRツール。読み込んだデータを外部へ送信しない（機密データ対応）。ライブラリのダウンロードはオンライン可。

## コマンド

```bash
# 依存パッケージのインストール
uv sync

# 開発サーバー起動 (http://127.0.0.1:5000)
uv run python app.py

# システム依存（必須）
sudo apt-get install tesseract-ocr
# 任意: 日本語言語パック
sudo apt-get install tesseract-ocr-jpn
```

テストスイート・リンター未設定。

## アーキテクチャ

2ファイル構成: Flaskバックエンド (`app.py`) + シングルページフロントエンド (`static/index.html`)。

**バックエンド (`app.py`):**
- `POST /ocr` — ファイル + JSON領域 `[{x,y,w,h}]` + ページ番号を受け取り、`{results: [{region, text}], error}` を返す。各領域をクロップし、余白を付加（`_pad_for_ocr`）、tesseractを `--psm 7` で実行。
- `POST /preview` — ファイル/PDFページを150 DPIでJPEGレンダリングしてcanvas表示用に返す。
- `POST /pdf-info` — PDFの総ページ数を返す。
- `_load_image()` — 統一ローダー: PDFはPyMuPDF (`fitz`) で指定DPIレンダリング、画像はPillowで開く。

**フロントエンド (`static/index.html`):**
- 単一HTMLファイルにCSS・JSをインライン記述。ビルドステップなし。
- 状態管理: `files[]`（読み込みファイル）、`selections[]`（画像ネイティブ座標での選択領域）、`activeIndex`、`lastOcrData`（JSONエクスポート用）。
- Canvas操作: ユーザーが矩形を描画 → `{x,y,w,h}` として元画像のピクセル座標で保存（canvas座標 ÷ `canvas._scale`）。
- DPIスケーリング: PDFプレビューは150 DPI、OCRは300 DPI → PDF時のみ `doOcr()` 内で領域を2倍に変換。
- ドロップイベント: `canvasWrap` が `stopPropagation` 付きでdropを処理し、`document.body` ハンドラとの二重発火を防止。

## 設計方針

- Pythonはuvを経由して実行する（`uv run`）。
- 依存性を極力減らす。フロントエンドにフレームワークを使わない。
- 全APIエンドポイントはエラー時もJSONを返す（クライアント側のパース失敗を防止）。
