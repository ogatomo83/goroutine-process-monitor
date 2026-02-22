# Go Process & Goroutine Visualizer

Go プロセスの OS レベル（プロセス・スレッド）とアプリケーションレベル（ゴルーチン）をリアルタイムに可視化する Web ダッシュボードです。

対象の Go プロセスを PID 指定で外部から監視し、pprof 経由でゴルーチン情報を、`ps -M` で OS スレッド情報を取得し、WebSocket でブラウザにリアルタイム配信します。

## アーキテクチャ

```
┌──────────────┐     ┌─────────────────────────┐     ┌──────────────┐
│  対象Goアプリ  │────→│  Visualizer (Go backend) │────→│ ブラウザ       │
│  (pprof有効)  │     │  - Collector (定期ポーリング)│     │  (WebSocket)  │
│  PID: xxxxx   │     │  - WebSocket Hub         │     │  Dashboard    │
└──────────────┘     │  - HTTP Server           │     └──────────────┘
                     └─────────────────────────┘
```

## ダッシュボード機能

- **プロセス統計**: PID, スレッド数, RSS, CPU%, MEM%, Active/Waiting ゴルーチン数
- **OS Threads テーブル**: 各スレッドの状態, CPU%, 優先度, ユーザー/システム時間
- **Goroutine States**: 状態ごとの集計バーチャート
- **Error Log**: 対象アプリの `/debug/errors` エンドポイントからエラーを取得・表示
- **Goroutines テーブル**: 全ゴルーチン一覧（フィルタ・ソート可能、クリックでスタックトレース表示）

## セットアップ

```bash
go mod download
```

## 使い方

### 1. 対象アプリを起動

付属のテスト用アプリを使う場合：

```bash
cd cmd/target && go run main.go
```

起動すると PID と pprof URL が表示されます：

```
Target app started
  PID:       12345
  pprof URL: http://localhost:6060
```

任意の Go アプリを監視する場合は、対象アプリに `net/http/pprof` をインポートしてください：

```go
import _ "net/http/pprof"

go func() {
    http.ListenAndServe(":6060", nil)
}()
```

### 2. Visualizer を起動

```bash
go run main.go -pid <PID> -pprof http://localhost:6060
```

オプション：

| フラグ | デフォルト | 説明 |
|--------|-----------|------|
| `-pid` | (必須) | 監視対象の PID |
| `-pprof` | `http://localhost:6060` | 対象の pprof ベース URL |
| `-addr` | `:8080` | ダッシュボードのリッスンアドレス |
| `-interval` | `2s` | ポーリング間隔 |

### 3. ダッシュボードを開く

ブラウザで http://localhost:8080 にアクセス。

## テスト

```bash
go test ./collector/...
```

## テスト用対象アプリについて

`cmd/target/main.go` は以下の種類のゴルーチンを動的に生成・破棄します（各ゴルーチンは 10〜100 秒のランダムな寿命）：

| 種類 | 数 | ゴルーチンの状態 |
|------|-----|----------------|
| CPU burn | 2 | running / runnable |
| Channel workers | 35 | chan receive |
| Tickers | 15 | select |
| Mutex contention | 10 | sync.Mutex.Lock |
| IO listeners | 10 | IO wait |
| Sleepers | 20 | sleep |
| Ping-pong | 10 対 | chan send / chan receive |
| Cond waiters | 10 | sync.Cond.Wait |

また、0.1% の確率でシミュレートされたエラーを発生させ、`/debug/errors` エンドポイントで公開します。

## 依存関係

- `github.com/gorilla/websocket`
- Go 標準ライブラリ

## 制限事項

- ゴルーチンと OS スレッドの直接マッピングは pprof debug=2 では取得不可
- `running` 状態のゴルーチンが「現在 OS スレッド上で実行中」という情報のみ
- 対象アプリに `net/http/pprof` のインポートが必要
- macOS 向け（`ps -M` を使用）
