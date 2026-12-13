# FEATURE-MAP — Otedama 機能地図

対象: `master` 基点コミット `7ec9791191afacab9137f28092dae855c5aacebc`。Otedama は GUI を持たない Go 製 CLI / 長時間稼働プロセスなので、この地図では「画面・ボタン」を「CLI サブコマンド、HTTP endpoint、公開/内部モジュール入口」に読み替える。

重要な境界: 現行 `v3.0.0-alpha.1-dev` で実際に動く採掘経路は CPU の SHA-256d 採掘である。GPU は Linux で検出されても SHA256d 採掘 dispatch が無く、AI 推論収益は `AkashProvider` による固定価格シミュレーションである。Lightning はノード運用や送受金ではなく、BIP-39 シードの暗号化保管と復旧確認だけである。詳細は `docs/KNOWN_LIMITATIONS.md` が正本。

## 1. 機能一覧

| 機能 | 到達方法 / 入口 | 操作対象の識別子 | 備考 |
|---|---|---|---|
| CLI 全体 dispatch / help | `otedama help`, `otedama <command> --help` | `run`, `printUsage`, `knownSubcommands`, `suggestSubcommand` | トップレベル命令は `run`, `version`, `config`, `service`, `doctor`, `wallet`, `completion`, `help`。未知コマンドには編集距離 2 までの候補提示。 |
| 採掘・裁定プロセス起動 | `otedama run --bitcoin-address <addr>` | `cmdRun`, `engine.Run`, `resolveRunConfig` | 最小起動は Bitcoin address 1 つ。`--dry-run` は設定検証だけして終了。 |
| CPU SHA-256d 採掘 worker | `run` 起動後に自動 | `miner.NewWorker`, `miner.DefaultWorkerConfig`, `startMinerWorkers` | `Threads` 既定は `runtime.NumCPU()`。SHA256d-capable device ごとに 1 worker。現行では CPU のみが実際に採掘する。 |
| ハードウェア検出 | `run` 起動後に自動 / `otedama doctor` | `detectDevices`, `hal.NewRegistry`, `hal.RegisterGPULinux` | CPU driver は内蔵。GPU 検出は Linux DRM sysfs のみ。GPU は検出されても `Capabilities.SHA256d` は false。 |
| プール接続（V1/V2） | `pools:` 設定または組込み既定プール | `poolproto.DialURL`, `runSessionV1`, `runSessionV2`, `runReconnectLoop` | 対応 scheme は `stratum+tcp://`, `stratum+tls://`, `stratum+v2://`, `stratum+v2tls://`。`datum://` は予約済み識別子だが Dialer 未実装。 |
| プール failover / 再接続 | `pools:` に複数 URL | `poolURLs`, `runReconnectLoop`, `yieldDegraded` | 接続失敗・セッション終了で次のプール。reconnect backoff は 1 秒開始、倍増、64 秒上限、±25% jitter。判定済み share が 32 以上で acceptance 90% 未満なら yield degraded とみなす。 |
| payout address failover | `bitcoin_addresses:` 設定 | `BitcoinAddresses`, `payoutAddresses`, `resolveAttempt` | 先頭 address がセッション確立できない場合だけ順に切り替える。動作中の address を一時的ネットワーク障害だけで捨てない設計。 |
| 収益裁定 | `run` 起動後に自動 | `runArbitrationLoop`, `arbitration.Decide`, `arbitration.Stream`, `arbitration.DeviceRef` | 30 秒ごとに device→stream 配分を再計算。実装方針は `PolicyMaximizeEarnings`。quote は 3 分で stale。 |
| 採掘 yield quote | `run` 起動後に自動 | `provider.NewMiningProvider`, `provider.MiningProvider`, `startProviders` | 30 秒ごと。live worker hashrate を優先し、未取得時は family 固定値へ fallback。network hashrate は live fetch 成功時だけ置き換わる。 |
| AI 推論 yield quote（シミュレーション） | `run` 起動後に自動 | `provider.NewAkashProvider`, `provider.AkashProvider`, `ai.akash` | 60 秒ごと。GPU かつ `GeneralCompute` のみ。表示名は `AI Inference (Akash Network, simulated)`。live Akash API・bid・実収益ではない。 |
| BTC/USD 価格 feed | `run` 起動後に自動 | `rates.NewFetcher`, `rates.Fetcher.Fetch`, `defaultSources` | Coinbase / Kraken / CoinGecko を並列取得し中央値。5 分間隔で background refresh。 |
| network hashrate feed | `run` 起動後に自動 | `rates.NewHashrateFetcher`, `rates.HashrateFetcher.Fetch`, `defaultHashrateSources` | mempool.space / blockchain.info の中央値。10 分間隔で background refresh。 |
| price curtailment | `curtail_below_btc_usd` 設定 | `curtailDecision`, `curtailGate`, `CurtailBelowBTCUSD` | fresh な価格が閾値未満なら全 worker を pause。0 は無効。stale/fallback 価格では状態を変えない。 |
| profitability floor / 電力費 floor | `min_yield_sats_per_sec`, `power_watts`, `electricity_price_per_kwh` | `MinYieldSatsPerSec`, `powerFloor`, `powerBreakevenFloor` | 静的 floor と電力 breakeven floor の大きい方を使う。0 は無効。 |
| 設定表示 | `otedama config show [--json] [--origin]` | `cmdConfigShow`, `config.ResolveWithOrigins`, `writeConfigJSON` | file/env/flag/default のどの層が値を設定したかを `--origin` で表示。 |
| 設定検証 | `otedama config validate --bitcoin-address <addr>` | `cmdConfigValidate`, `config.Config.Validate` | 成功時 `configuration is valid`、exit 0。不正時 exit 78。 |
| 診断 | `otedama doctor [--json]` | `cmdDoctor`, `doctor.DefaultChecks`, `doctor.Runner` | 内蔵 17 check。CLI 側の全体 timeout は 30 秒。exit は 0=pass, 1=warn, 2=fail。 |
| サービス化管理 | `otedama service` の install / uninstall / status | `cmdServiceInstall`, `cmdServiceUninstall`, `cmdServiceStatus`, `daemon.Manager` | OS service 登録・削除・状態表示。実 install はホスト OS を変更するためこの地図では未実行。 |
| Lightning wallet 作成/解除 | `otedama run ... --wallet-passphrase <pass>` | `lightning.NewWalletManager`, `wallet.dat`, `wallet.fingerprint` | BIP-39 シードを AES-256-GCM で暗号化保管。ノード・channel・送金機能は無い。 |
| 復旧句検証 | `otedama wallet verify` | `cmdWalletVerify`, `lightning.MnemonicToSeed`, `lightning.Fingerprint` | 復旧句は stdin から読み、公開 fingerprint を比較。秘密を argv に乗せない。 |
| wallet passphrase 変更 | `otedama wallet change-passphrase` | `cmdWalletChangePassphrase`, `WalletManager.ChangePassphrase` | 現在/新規 passphrase は `OTEDAMA_WALLET_PASSPHRASE` / `OTEDAMA_WALLET_NEW_PASSPHRASE`。 |
| HTTP health/metrics | `otedama run --http-addr 127.0.0.1:9090` | `httpserver.New`, `/healthz`, `/readyz`, `/metrics`, `/` | 既定は無効。`/readyz` は pool session 確立時だけ 200。`/metrics` は認証なしなので loopback 推奨。 |
| pprof | `--http-addr` と併用して `--pprof` | `/debug/pprof/`, `registerPprofHandlers` | 明示 flag 時だけ mount。非 loopback では警告。 |
| TUI dashboard | `otedama run`（terminal の場合） | `tui.NewDashboard`, `Dashboard.Start`, `--no-tui` | stdout が terminal でなければ自動的に plain log へ倒れる。`--no-tui` で明示無効化。 |
| 構造化 log / file log | `--log-level`, `--log-format`, `--log-file` | `buildLogger`, `maxLogFileBytes` | level は debug / info / warn / error、format は text / json。file は 32 MiB 超で `.old` へ rotate。 |
| i18n | `--language` / OS locale | `messages.NewBundle`, `messages.DetectLang`, `i18n.PriorityLanguages` | 10 言語: `en, ja, zh, ko, es, fr, de, pt, ru, ar`。未対応 tag は English fallback。 |
| version 表示 | `otedama version [--json]` | `cmdVersion`, `version.Get` | raw `go build` では commit/build_date が `unknown`。配布 binary は ldflags 注入。 |
| shell completion | `otedama completion` の bash / zsh / fish | `cmdCompletion`, `completionShells` | 静的 completion script を stdout へ出す。 |

## 2. 核の流れ

### 2.1 実測した「最初の成功」— 設定が有効で起動可能と分かるまで

実測環境: Linux/amd64、Go `go1.26.11`、raw `go build`、外部プール未接続。checkout 済みの状態から数える。

| # | 操作 | 識別子 / 実測結果 |
|---:|---|---|
| 1 | `go build -o <tmp>/otedama ./cmd/otedama` | 成功。実行ファイル生成。 |
| 2 | `<tmp>/otedama run --bitcoin-address bc1qar0srrr7xfkvy5l643lydnw9re59gtzzwf5mdq --dry-run` | stdout `dry-run: configuration is valid; would start run`、exit 0。 |

操作数: **2 コマンド（実測）**。`--dry-run` は network connect・採掘・wallet 作成を行わない。別途 `<tmp>/otedama config validate --bitcoin-address bc1qar0srrr7xfkvy5l643lydnw9re59gtzzwf5mdq` も実測し、`configuration is valid` / exit 0 だった。

### 2.2 実採掘の「最初の成功」— pool session 確立から最初の accepted share まで

こちらは実ネットワーク・実プール・採掘時間が必要なため **未検証**。コード上の操作数は build 後 **1 コマンド**:

```sh
otedama run --bitcoin-address bc1q...
```

設計上の内部順序は `engine.Run` で次の通り:

1. wallet setup（`--wallet-passphrase` がある場合だけ）
2. `detectDevices` — CPU/GPU detection
3. `startMinerWorkers` — SHA256d-capable device ごとの worker
4. price / network-hashrate feed 起動
5. `startProviders` — mining / Akash quote loop
6. `runArbitrationLoop` — 30 秒 tick の配分
7. TUI 起動（terminal かつ `--no-tui` なし）
8. `runReconnectLoop` — pool dial、session、job 適用、share submit

`--http-addr` を付けた場合、`/readyz` は pool session 確立で 200、切断で 503 に戻る。最初の accepted share までの時間は pool difficulty・CPU 性能・ネットワークに依存し、この地図では **未確認**。

## 3. 上限と定数

| 項目 | 実効値 | 識別子 / 根拠 | 備考 |
|---|---:|---|---|
| CLI exit code | `0`, `1`, `64`, `78` | `exitOK`, `exitRuntime`, `exitUsage`, `exitConfig` | doctor だけ `0/1/2`。 |
| 組込み既定プール | `stratum+tls://public-pool.io:4333` | `config.DefaultPoolURL` | 単一 fallback。curated multi-pool list ではない。 |
| 設定優先順位 | flag > env > file > default | `config.Resolve`, `ValueOrigin` | 4 層。 |
| arbitration 再計算間隔 | 30 秒 | `arbitrationInterval` | fresh quote だけでは即時再計算しない。 |
| stream stale timeout | 3 分 | `streamStaleTimeout` | 3 分 quote が無い stream は配分対象から落ちる。 |
| hysteresis 既定 / 範囲 | 0.05 / `[0.0, 1.0)` | `defaultHysteresisPct`, `ArbitrationHysteresisPct` | 競合 stream が 5% 以上良い場合だけ切替。 |
| provider quote 契約間隔 | 30 秒 | `provider.MinQuoteInterval` | healthy provider は少なくとも 30 秒ごとに quote する契約。配分対象としてはさらに 3 分の stale 猶予がある。 |
| mining quote 間隔 / channel cap | 30 秒 / 16 | `NewMiningProvider` | quote channel buffer 16。 |
| Akash quote 間隔 / channel cap | 60 秒 / 32 | `NewAkashProvider` | simulated fixed midpoint。 |
| Akash 価格レンジ | 0.30–0.60 USD/hour | `MinUSDPerHour`, `MaxUSDPerHour` | midpoint 0.45 USD/hour、20% fee 後を net に使う。 |
| share submit rate | 8/s、burst 32 | `submitRateInterval`, `submitBurst` | token bucket。超過 share は drop。 |
| log file 上限 | 32 MiB + `.old` 1 世代 | `maxLogFileBytes` | active file が上限を超える直前に rotate。 |
| reconnect backoff | 1 秒→64 秒、±25% | `reconnectBackoffInitial`, `reconnectBackoffMax`, `reconnectBackoffJitterPct` | 連続失敗で倍増。 |
| yield failover 判定 | 32 judged shares、acceptance 90% 未満 | `yieldFailoverMinJudged`, `yieldFailoverAcceptanceFloor` | 複数 pool 設定時の degraded-pool 回避。 |
| stats 出力間隔 | 10 秒 | `StatsInterval` default | `engine.Options.StatsInterval <= 0` の場合。 |
| BTC/USD cache / refresh | fresh 5 分 / 5 分間隔 | `rates.CacheDuration`, `rateFetcher.StartBackground` | 起動 fallback は 95,000 USD。 |
| BTC/USD source 数 | 3 | `defaultSources` | Coinbase, Kraken, CoinGecko。 |
| BTC/USD sanity band | 100–100,000,000 USD | `minPlausibleRateUSD`, `maxPlausibleRateUSD` | 範囲外は median 入力から除外。 |
| clock skew warning | 120 秒 | `clockSkewWarnThreshold` | rate source HTTP Date header との差。 |
| network hashrate cache / refresh | fresh 30 分 / 10 分間隔 | `HashrateCacheDuration`, `hashFetcher.StartBackground` | live 値が無い/stale なら compile-time fallback。 |
| network hashrate fallback | `1e21` H/s | `MiningProvider.publish` | 約 1000 EH/s。 |
| network hashrate plausibility | `1e18`–`1e23` H/s | `minPlausibleHashrate`, `maxPlausibleHashrate` | 2 source の median。 |
| mining yield 計算定数 | reward 3.125 BTC、600 秒/block | `blockRewardBTC`, `blockTimeSec` | 非 solo では 1% pool fee 相当を net から引く。 |
| family 固定 hashrate | CPU 10 MH/s, GPU 1.5 GH/s, ASIC 100 TH/s | `provider.DefaultHashrates` | live hashrate が無い時だけ。GPU の SHA256d path は現行到達不能。 |
| doctor check 数 | 17 | `doctor.DefaultChecks` | `cmdDoctor` の context timeout は 30 秒。 |
| doctor pool probe 上限 / timeout | 8 pool / 5 秒 | `maxReachabilityProbes`, `probePools` | network check の DNS dial timeout は 3 秒。 |
| HTTP server | 既定無効 | `HTTPAddr` | `--http-addr` または `http_addr` で有効化。 |
| engine metric 名 | 47 種 | `internal/engine/metrics.go` 内の `otedama_*` literal を grep 計数 | label 違いの series 数は別。一覧は `docs/SPECIFICATION.md` §6 とテストで同期。 |
| worker thread 数 | `runtime.NumCPU()` | `miner.DefaultWorkerConfig` | worker の share channel capacity は `Threads*4`。 |
| BIP-39 word list | 2048 words | `EnglishWords` | init 時に個数と SHA256 integrity を検査。 |
| wallet seed ciphertext | 64-byte seed、AES-256-GCM | `EncryptedSeed`, `wallet.dat` | nonce 12 bytes。Lightning node 機能ではない。 |
| 対応言語 | 10 | `i18n.PriorityLanguages` | `en, ja, zh, ko, es, fr, de, pt, ru, ar`。 |

## 4. 確かめ方

この地図を再測定するときは、checkout 後に少なくとも次を実行する。`/tmp` が小さい環境では `TMPDIR`, `GOTMPDIR`, `GOCACHE` をホーム側へ向ける。

```sh
# build
GOCACHE=<home-backed-cache> GOTMPDIR=<home-backed-tmp> \
  go build -o /tmp/otedama ./cmd/otedama

# CLI 入口
/tmp/otedama help
/tmp/otedama run --help
/tmp/otedama version --json

# 最初の成功（2 コマンド目）
/tmp/otedama run --bitcoin-address bc1qar0srrr7xfkvy5l643lydnw9re59gtzzwf5mdq --dry-run
# 期待 stdout: dry-run: configuration is valid; would start run
# 期待 exit: 0

# config validate の再測
/tmp/otedama config validate --bitcoin-address bc1qar0srrr7xfkvy5l643lydnw9re59gtzzwf5mdq
# 期待 stdout: configuration is valid
```

識別子と定数の再確認:

```sh
# CLI dispatch
rg -n 'func cmdRun|func cmdVersion|func cmdConfig|func cmdService|func cmdDoctor|func cmdWallet|func cmdCompletion|knownSubcommands' cmd/otedama

# 主要定数
rg -n 'DefaultPoolURL|arbitrationInterval|streamStaleTimeout|submitRateInterval|submitBurst|maxLogFileBytes|reconnectBackoff|yieldFailover|clockSkewWarnThreshold|maxReachabilityProbes|MinUSDPerHour|MaxUSDPerHour' internal cmd

# metrics 名の数（現行 47）
rg -o 'otedama_[A-Za-z0-9_]+' internal/engine/metrics.go | sed 's/^.*otedama_/otedama_/' | sort -u | wc -l

# doctor の内蔵 check 数（現行 17）
sed -n '/func DefaultChecks/,/^}/p' internal/doctor/checks.go
```

全テスト:

```sh
go test -race -timeout 5m ./...
```

実採掘の未検証区間を再検証する場合は、実プールへ接続してよい環境で `--http-addr 127.0.0.1:9090` を付けて `otedama run --bitcoin-address <自分の address>` を起動し、`/readyz` が 200 になること、`otedama_shares_total{status="accepted"}` が増えることを確認する。この手順は本レーンでは実行していない。
