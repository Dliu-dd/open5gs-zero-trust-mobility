# 04 結論、限制與重現

## 4.1 研究問題的答案

本研究問的是：AMF 每次修改連線都必須即時取得授權時，5G Core 能否同時兼顧安全、移動和可用性？三個子問題的答案如下。

**加入授權的代價是什麼？撤權有沒有效？**
代價集中在 Control Plane。建立 PDU Session 多約 25 ms，記憶體多約 29 MiB，User Plane 的延遲和速率看不出影響。撤權有效：被撤權的 AMF 無法再建立 PDU Session，也無法完成 Handover。（第 01 章）

**使用者移動時，授權會不會拖慢或破壞 Handover？**
會拖慢，不會破壞。Handover 變慢的幅度等於關鍵路徑上的授權次數乘上每次授權的時間：N2 有 2 次，慢了約 18 ms；Xn 有 1 次，慢了約 9 ms。在 PDP 正常時，52 次 Handover 全部成功。（第 02 章）

**授權服務出問題時，能不能兼顧可用性和撤權？**
要看策略。Per-request 在 PDP 停止時 Handover 全部失敗。2 秒 Lease 能撐過短暫中斷，也大幅降低延遲，但撤權後仍會放行。Standby PDP 在本實驗中同時做到 Handover 成功和撤權即時生效。（第 03 章）

## 4.2 設計建議

**1. 把授權納入 Handover 的延遲預算。**
評估授權成本時，只量 PDP 的回應時間是不夠的，還要知道它在 Handover 流程中被呼叫幾次、有幾次落在關鍵路徑上。同一套政策用在 N2 和 Xn，成本就差了一倍。

**2. 需要即時撤權時，用 Standby PDP 而不是 Lease。**
Lease 的好處很明顯，但它在撤權後的空窗期內會放行已撤權的 NF，而且沒有失效通知。在需要即時撤權的情境下，應優先讓 Standby PDP 能讀到最新的政策；Primary PDP 和 Standby PDP 都無法回答時，寧可拒絕。本實驗的 Standby PDP 和 Primary PDP 在同一台主機、共用同一個資料庫，正式部署時需要考慮跨主機的資料同步，以及 Primary PDP 無回應時的逾時設定。

**3. 分開驗證訊令、UE 狀態和資料路徑。**
一次 Xn Handover 失敗時，1,242 個 Ping 全部有回覆，UE 也顯示在 target gNB，但 5GC 的資料全部送往 source gNB。測試或監控 Handover 時，應直接檢查資料實際送往哪裡，不能只看 Ping 或 gNB 編號。

**4. 特別注意 Xn Handover 的失敗模式。**
N2 Handover 在授權失敗時會取消，UE 留在原地，狀態一致。Xn Handover 在授權失敗時，UE 已經到了 target gNB，資料路徑卻沒切過去，而且 PDP 恢復後也不會自己修正。如果授權可能失敗，Xn Path Switch 需要重試或回復機制。

## 4.3 研究限制

以下限制會影響結論能推廣到什麼程度：

- **樣本小。** 每輪只有 1 個 UE、1 個 PDU Session、1 個 AMF。PDP Failure 實驗每種組合只有 1 到 3 輪，撤權實驗每種情境只有 1 輪。同一輪中的多次 Handover 彼此相關，不是獨立樣本。
- **Revocation 僅測試 N2 Handover。** Xn Handover 的撤權行為沒有測。
- **模擬環境。** Handover 由 PacketRusher 模擬，沒有真實無線訊號，也沒有完整的 gNB 間資料轉送。量到的是 5GC 的 Signaling Latency，不是 UE 實際斷訊的時間。「Xn Handover 失敗在真實網路會造成斷線」是根據流程的推論，沒有實測。
- **單一主機。** 所有元件跑在同一台 2 vCPU 的主機上，元件之間的網路延遲幾乎為零。真實部署中，NF 和 PDP 可能分散在不同主機，授權的成本會更高。
- **PDP Failure Scenarios 有限。** 只測了 PDP 程序直接停止和每次多 50 ms。PDP 無回應、database failure、網路分割等情況沒有測。
- **保護範圍有限。** 只保護 AMF 呼叫 SMF 的兩種請求。Bridge 代替 AMF 持有憑證，主機管理者和 root 程序在 Trust Boundary 內。
- **資源量測粗略。** 記憶體是程序 RSS 的加總，可能重複計算共用的記憶體頁。CPU 是在資料傳輸期間取樣的，沒有量到授權當下的尖峰。

## 4.4 後續方向

- **依 Handover 階段限制授權範圍，並加入撤權通知。** 例如只在 Handover 期間允許特定的修改請求，再搭配 PDP 主動通知 PEP 清除 Lease，看能否同時保住 Lease 的速度和撤權的即時性。
- **擴大實驗規模。** 多個 UE 同時 Handover、跨 AMF Handover，觀察 PDP 在高負載下的表現。
- **更多 Failure Scenarios。** PDP 無回應、跨主機 Standby PDP、database failure。
- **更真實的移動。** 加入無線鏈路中斷，量測使用者實際感受到的斷線時間。

## 4.5 重現實驗

### 執行

所有實驗只在 Linux 實驗主機上執行，本機只負責編輯和同步。主機需要預先安裝 Open5GS v2.4.9、UERANSIM v3.2.7、Go 和 jq，並允許執行 `sudo`。安裝細節見[部署筆記](../agent-notes/deployment.md)。

```bash
ssh dd@100.100.200.103
cd ~/workspace
bash scripts/research.sh
```

`research.sh` 會下載並建置 PacketRusher v2.0.0，建置授權元件，執行測試，再依序跑三批實驗。每次執行會產生新的 `runs/study-*/` 目錄，CSV 在其中的 `csv/`。效能實驗之間會互相干擾，請不要同時執行多個。

三批實驗也可以分開跑：

| 腳本 | 內容 | 對應章節 |
|---|---|---|
| [`scripts/stationary.sh`](../scripts/stationary.sh) | 8 對不移動的配對實驗，加 1 輪撤權檢查 | 01 |
| [`scripts/matrix.sh`](../scripts/matrix.sh) | 正常 Handover、PDP 變慢、停止、撤權（原始批次，純文字錯誤格式） | 02、03 |
| [`scripts/confirm.sh`](../scripts/confirm.sh) | PDP 停止與撤權的複驗（JSON 錯誤格式），加上 N3 封包計數 | 03 |

單一輪實驗可以用 [`scripts/study.sh`](../scripts/study.sh) 執行：

```bash
bash scripts/study.sh <strategy> <scenario> [condition] [wait_seconds] [handover_count] [json|text]
```

### 實驗名稱的讀法

CSV 中每一輪的名稱格式是 `<strategy>-<scenario>-<condition>-<wait_seconds>`。複驗批次以 `json1-`、`json2-` 開頭，且不帶等待秒數。例如 `json2-protected-xn-handover-offline` 是第 2 輪複驗、Per-request、Xn Handover、Primary PDP 停止。

| 欄位 | 值 | 意義 |
|---|---|---|
| 策略 | `baseline` | Baseline，沒有授權 |
| | `protected` | Per-request |
| | `lease` | 2 秒 Lease |
| | `standby` | Standby PDP |
| 情境 | `ng-handover` | N2 Handover |
| | `xn-handover` | Xn Handover |
| | `fixed` | UE 保持靜止 |
| Condition | `normal` | 正常運作 |
| | `slow` | PDP 每次決策多 50 ms |
| | `offline` | 停止 Primary PDP 後 Handover |
| | `expired` | 停止 Primary PDP，等 2 秒讓 Lease 過期後 Handover |
| | `both` | 同時停止 Primary PDP 和 Standby PDP 後 Handover |
| | `revoke` | 撤權後立刻 Handover |
| | `stale` | 撤權後等 2 秒再 Handover |
| | `revokeddown` | 撤權後停止 Primary PDP，再 Handover |

### 資料檔案

| 檔案 | 一列代表 | 讀法 |
|---|---|---|
| [stationary.csv](../results/stationary.csv) | 一輪 Stationary 實驗 | `registration_to_pdu_ms` 是完成 Registration 到 PDU Session 建立的時間；`zt_rss_mib` 是 Bridge、PEP、PDP 的 RSS 合計；`create_us`、`modify_us` 是 PEP 查詢 PDP 的耗時（微秒） |
| [checks.csv](../results/checks.csv) | 一項功能檢查 | 目前只有不移動情境下的撤權檢查 |
| [matrix.csv](../results/matrix.csv) | 一輪 Handover 實驗的彙總 | `events` 是 Handover 次數，`confirmed` 是成功次數；`median_signal_ms` 只計成功的 Handover；`tx`、`lost` 是 Ping 送出與遺失數；`hits` 是 Lease 命中次數；`standby` 是改問 Standby PDP 的次數；`post_restore_state` 是 PDP 恢復後的 UE 狀態（gNB / ready / PDU Session） |
| [events.csv](../results/events.csv) | 一次 Handover | `cli_exit` 為 0 表示指令正常結束；`gnb`、`ready`、`pdu` 是 Handover 後的 UE 狀態；`confirmed` 表示是否符合 2.2 節的成功條件；`relative_ms` 以該輪第一個 Handover 指令為時間零點 |
| [decisions.csv](../results/decisions.csv) | 一次授權 | 每輪前兩筆是建立連線時的建立和修改，統計 Handover 成本時要排除；`via` 是答案來源（`primary`、`lease`、`standby`）；`ok` 表示查詢是否成功，`allow` 才是政策結果；`us` 是耗時（微秒），`standby` 的耗時包含先嘗試 Primary PDP 的時間 |
| [probes.csv](../results/probes.csv) | 一個收到回覆的 Ping | 只記錄收到的回覆，遺失數要搭配 `matrix.csv` 的 `tx` 計算 |
| [n3.csv](../results/n3.csv) | 某個時間點送往某座 gNB 的累計封包數 | `192.0.2.2` 是 gNB 000008，`192.0.2.3` 是 gNB 000009；`initial`、`restored`、`end` 分別是注入測試條件前、PDP 恢復時、結束時。只有複驗批次有這項量測 |

CSV 中的空白欄位表示該輪沒有這項量測，不是 0。

### 資料處理說明

- 正式結果不含開發期間的試跑。早期的不移動實驗腳本在網路介面建立後就讀取授權紀錄，有時修改請求還沒完成；修正為等待修改請求的授權紀錄後，整批重新執行。
- Handover 指令的 4 秒是逾時上限。失敗的 Handover 不計入 Signaling Latency 的中位數。
- 原始日誌留在實驗主機上，結果中不含測試憑證、訂戶資料或資料庫。CSV 由 [`lab/summary`](../lab/summary/main.go) 從原始日誌產生。

---

上一章：[03 Availability and Revocation](03-availability.md) · 回到：[00 總覽](00-overview.md)
