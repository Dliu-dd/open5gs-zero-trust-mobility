# Zero Trust in 5G Core Networks

**Balancing Security, Mobility and Availability**

## Open5GS Zero Trust SBI 實驗

以下指令適用於已部署 Go 版的 Linux 實驗主機。每次執行會在獨立 network namespace 啟動一組實驗，完成後自動關閉。

```bash
ssh dd@100.100.200.103
cd ~/workspace
bash scripts/lab.sh baseline
bash scripts/lab.sh protected
bash scripts/lab.sh revoked
```

[部署與實驗限制](agent-notes/deployment.md) ｜ [授權規則](lab/policies.json) ｜ [原始討論](https://chatgpt.com/share/6b1d015e-71c0-83ee-a7b3-dd8b56c285f9)

Protected 使用現有 Open5GS v2.4.9 的二進位檔另外啟動 5GC。AMF Bridge 透過 mTLS 呼叫 Go PEP，PEP 每次詢問 Go PDP，再由 SCP 轉送到 SMF。僅涵蓋 AMF 建立與修改 SM Context。原主機常駐服務仍採用原始設定。

## 程式架構

- `cmd/pdp` 提供授權與管理 API，`internal/pdp` 處理 HTTP，`internal/pdp/sqlite` 管理資料庫。
- `cmd/pep` 執行授權決策，`cmd/bridge` 代理 AMF 的 h2c 請求。
- `internal/policy` 定義共用請求、回應與規則比對邏輯。
- `lab/` 集中實驗政策、隔離環境啟動程序、測試憑證產生器。
- `tests/` 集中 Go 測試與模擬後端。
- `scripts/` 提供同步、整合測試與 Open5GS 實驗的執行入口。

[開發設定與 API](agent-notes/development.md)

## 同步與整合測試

本機的 `scripts/sync.sh` 透過 SSH 和 rsync 同步專案。先預覽差異，再加上 `--apply` 寫入。覆寫前會備份到目的端的 `.sync-backups/`，不會刪除多餘的檔案或自動合併修改。

```bash
./scripts/sync.sh push          # 預覽上傳
./scripts/sync.sh push --apply  # 上傳至實驗主機
./scripts/sync.sh pull          # 預覽下載
```

## 遠端建置與測試

本機只編輯和同步檔案。上傳 Go 版後，在 Linux 實驗主機執行建置與測試。

```bash
ssh dd@100.100.200.103
cd ~/workspace
export PATH="$HOME/tools/go/bin:$PATH"
go build -o bin/ ./cmd/...
go test ./...
bash scripts/smoke_test.sh
```

## Final project

[研究報告](docs/00-overview.md) ｜ [Stationary Tests](results/stationary.csv) ｜ [Handover and PDP Resilience](results/matrix.csv) ｜ [Handover Events](results/events.csv)

在上述 Linux 實驗目錄執行 `bash scripts/research.sh`。需已安裝 Open5GS、UERANSIM、jq 與 [部署筆記](agent-notes/deployment.md) 所列工具。腳本準備 PacketRusher v2.0.0，建置、驗證、依序跑三批實驗並輸出到新的 `runs/study-*/csv/`。請勿並行跑效能測試。同步只包含原始碼、實驗設定及 README。研究報告及 agent 筆記保留在工作區。
