# Open5GS v2.4.9 實驗環境

Go 版已量測，見 docs/00-overview.md。每次執行會重建獨立的 MongoDB 並載入實驗所需設定。註冊到 PDU Session 建立的時間包含多個 NF 的處理時間。Ping 只量測 UE 到 UPF 閘道的往返時間。

## 受保護的路徑

```mermaid
flowchart LR
  UE --> gNB --> AMF
  AMF -->|h2c，限 UID 61001| Bridge
  Bridge -->|HTTP/2 mTLS| PEP
  PEP -->|每次決策| PDP --> SQLite
  PEP -->|h2c，限 UID 61003| SCP
  SCP -->|h2c，限 UID 61002| SMF
  gNB -->|GTP-U| UPF
```

SMF 在實驗設定以 127.0.0.31 向 NRF 宣告服務。舊版 AMF 使用 h2c，因此由專用 Bridge 保管 amf-001 憑證，PEP 在 127.0.0.30 驗證 CA 和 URI SAN。PEP 重設 SCP 的目標標頭，固定送往 127.0.0.4。政策允許 POST 建立及修改數字編號的 SM Context，其他操作預設拒絕。線上查詢時撤銷對下一次授權生效，不會主動拆除既有連線。

實驗以 network namespace 及 iptables owner 限制入口。使用 AMF 的 UID 直接連 SMF 和 SCP 均受阻。Trust Boundary 包含主機管理者、root 程序及 Bridge。憑證代表代理保管的 AMF 身分。其他 NF 路徑、完整生命週期與端到端加密不在本次驗證範圍。

## 操作與回復

在遠端 ~/workspace 執行 README 的指令。lab.sh 需要 sudo、Linux netns、SCTP、TUN、iptables、mongo、mongod、OpenSSL 和 curl。每次印出的 /tmp/ztlab.* 目錄含 root 可讀的 ue.log、gnb.log、各 NF 的 .out，以及 Protected 的 pep.log 和 audit.sqlite3。這些是暫存檔。可用 sudo tail 查看指定檔案。實驗結束即停止子程序並釋放命名空間，原 systemd 和訂戶庫無須切換。請勿直接執行 lab/inside.sh。

獨立的 `scripts/smoke_test.sh` 使用模擬後端檢查 201、403、停權、復權和 PDP 離線時的 503。真實 revoked 組在 UE 啟動前呼叫管理 API，檢查 SQLite 原因和建立請求被拒，隨後結束。

## 重建工具

主機已有 Ubuntu 22.04.5、~/open5gs/install 和 ~/open5gs/misc/db/open5gs-dbctl，Open5GS commit ff5023e95b01ed2b01339d854e19829aedea6eef。腳本沿用該機 PLMN 001/01、TAC 1、SST 1 與既有設定格式。Go 1.27.5 位於 ~/tools/go/bin。Go 版依賴由 go.mod 與 go.sum 管理。若需重建專案相依項目，在新的專案副本執行以下指令。

```bash
export PATH="$HOME/tools/go/bin:$PATH"
go build -o bin/ ./cmd/...
git clone --depth 1 --branch v3.2.7 https://github.com/aligungr/UERANSIM.git
git -C UERANSIM rev-parse HEAD  # 1d1e154f869260b5e98f6905827b1bd9b8663afc
cmake -S UERANSIM -B UERANSIM/cmake-build
cmake --build UERANSIM/cmake-build -j2
```

# Remote study
- bash scripts/research.sh → fresh runs/study-*/csv/. Needs jq, sudo -n, UERANSIM/cmake-build, git. Pins PacketRusher v2.0.0 6fef144296d4b1595e690a3d8e55c2a25407077b. No concurrent perf runs.
- bash scripts/study.sh protected ng-handover offline .65 1 → requires built Go tools + bin/packetrusher. Isolated lab only. PDP restarts after attempt + pause, observe ~1s without retry. N3 OUTPUT counters .2=000008 .3=000009. CLI timeout 4s.
- Original 2026-12-14 batches in study-gD8YZizl → (cd results/csv && ../../bin/summary ../matrix ../../validation/results/confirm ../stationary). 41 matrix rows, 118 attempts, 39396 replies, 16 paired rows + revoked. Early pilot files outside these dirs excluded. /tmp/ztlab.* ephemeral.
- lab/inside.sh waits for modify log after TUN. Legacy early exit before modify invalidated pilot. Counts from second JSON pass cover all offline strategies.

# Remote layout (checked 2026-12-14, read-only)
- ~/open5gs-zero-trust (377M): legacy team code at top level (pdp/ Python, pep/, policies/, scripts/, tests/, docs/results.txt, .venv, macOS ._* files) + UERANSIM/ (202M) + study-gD8YZizl/ (current Go project).
- study-gD8YZizl: bin/ (bridge flow packetrusher pdp pep summary), PacketRusher/, UERANSIM → ../UERANSIM symlink, .sync-backups/, no runs/ (research.sh never run end-to-end).
- Raw logs: results/stationary (16+revoked), results/matrix (25), validation/results/confirm (16 json*). results/csv/*.csv md5 == local results/*.csv. results/done + baseline-N/protected-N/*recheck/load-check = early pilot, excluded.
- validation/ = older full copy of project used for confirm batch; only lab/inside.sh differs (lacks cleanup rm line); no research.sh.
- Source vs local identical except README.md (local newer) and scripts/sync.sh (excluded from sync).
- /tmp/ztlab.* ~86 root-owned dirs (some 15M with logs, audit.sqlite3), ephemeral leftovers. Host systemd Open5GS (incl. EPC mme/sgw/hss) running.
- ~/workspace = active remote project since 2026-12-14 (sync.sh, AGENTS.md, README, docs point here). Seeded with full local copy (incl. agent-notes, docs, results). UERANSIM → ~/open5gs-zero-trust/UERANSIM symlink. study-gD8YZizl kept as archive of original raw logs (results/, validation/results/confirm).
