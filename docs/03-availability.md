# 03 Availability and Revocation

第 02 章的結果建立在 PDP 一直正常回應的前提上。但加入 Zero Trust 之後，每次 Handover 都必須先拿到 PDP 的答案，PDP 就成了 Handover 的必要條件：它變慢，Handover 跟著變慢；它停止，Handover 就無法完成。本章測試三種應對策略，看它們在 PDP 變慢、停止和撤權時的表現。

## 3.1 三種策略

| 策略 | 運作方式 | 實驗中的名稱 |
|---|---|---|
| **Per-request** | 每個請求都問 Primary PDP。Primary PDP 無法回答時，PEP 回傳 503，請求失敗 | protected |
| **2 秒 Lease** | PEP 收到 PDP 的允許答案後保留 2 秒，期間內**完全相同**的修改請求直接放行，不再問 PDP | lease |
| **Standby PDP** | Primary PDP 無法回答時，PEP 改問另一個 PDP 程序。兩者共用同一個 SQLite 資料庫，所以政策和撤權狀態一致 | standby |

Per-request 就是前兩章使用的設計。另外兩種策略的細節如下：

**2 秒 Lease**

- 只暫存「修改 SM Context」的允許結果，建立請求和拒絕結果不暫存。收到拒絕時會清掉 Lease。
- 「完全相同」指呼叫方、目標、方法和路徑都一樣。同一個 PDU Session 的修改路徑固定是 `/sm-contexts/{編號}/modify`，所以同一個 UE 的連續 Handover 會命中同一筆 Lease。
- 2 秒從查詢 PDP 的時間點起算，命中不會延長期限。
- 沒有撤權通知機制：Lease 期間內撤權，PEP 不會知道。

這和 OAuth Access Token 的取捨類似：Token 在有效期內不必每次查詢，但撤權要等 Token 過期才生效。

**Standby PDP**

- 只有 Primary PDP 查詢**失敗**時才問 Standby PDP（例如連線被拒、逾時）。Primary PDP 正常回答「拒絕」時，不會改問 Standby PDP。
- PEP 向任一 PDP 查詢最多等 1.5 秒。
- 本實驗中兩個 PDP 跑在同一台主機、共用同一個資料庫檔案，這樣比較容易保證一致，但也有 shared failure point。

## 3.2 PDP Latency：每次決策多 50 ms

我們讓 PDP 每次決策前刻意等待 50 ms，模擬負載過高或網路延遲。每輪連續 Handover 6 次。

| Handover 類型 | 策略 | 成功 | Median Signaling Latency | 最大值 | Lease 命中 | Ping 遺失 |
|---|---|---:|---:|---:|---:|---:|
| N2 | Per-request | 6/6 | 124.5 ms | 132 ms | — | 0/1,067 |
| N2 | 2 秒 Lease | 6/6 | 2 ms | 3 ms | 16/18 | 0/946 |
| Xn | Per-request | 6/6 | 62.5 ms | 70 ms | — | 9/936 |
| Xn | 2 秒 Lease | 6/6 | 1 ms | 60 ms | 5/6 | 10/935 |

**Per-request 的延遲隨 PDP 線性放大。** 每次授權的耗時中位數從正常時的 8.4 ms 變成約 62 ms。N2 在關鍵路徑上有 2 次授權，所以多了約 2 × 62 ≈ 124 ms；Xn 有 1 次，多了約 62 ms。這和第 02 章的估算方式完全一致。

**Lease 讓大多數 Handover 不必等 PDP。** Handover 大約每 0.72 秒一次，2 秒的 Lease 可以涵蓋 2 到 3 次 Handover。命中時，Signaling Latency 幾乎回到 Baseline 的水準。

**中位數會掩蓋 Lease 到期的那一次。** Xn 第 4 次 Handover 時 Lease 剛好到期，PEP 必須重新查詢 PDP，那次 Handover 花了 60 ms，和 Per-request 差不多。如果只看中位數 1 ms，就會漏掉這次延遲。

N2 也有 2 次沒命中 Lease，但它們剛好都落在 Handover Notify 之後的第 3 次授權，不在 Signaling Latency 的量測區間內，所以最大值只有 3 ms。這是時間點上的巧合：如果到期時剛好遇到第 1 或第 2 次授權，那次 Handover 同樣會多約 60 ms。

Lease 也不是只在 PDP 變慢時有用。在 PDP 正常的情況下另外測了一次高頻 Handover，N2 和 Xn 各 8 次全部成功，Median Signaling Latency 分別是 2 ms 和 1.5 ms，比 Per-request 的 18.5 ms 和 10 ms 低得多。

## 3.3 PDP Outage：已建立的連線還能 Handover 嗎

這組實驗先讓 UE 正常建立 PDU Session，再停止 Primary PDP 程序，然後觸發 1 次 Handover。每種組合跑 3 輪（1 輪原始批次、2 輪複驗，差別見 3.5 節）。

| 策略 | N2 成功 | Xn 成功 | 成功時的 Signaling Latency（N2 / Xn） |
|---|---:|---:|---|
| Per-request | 0/3 | 0/3 | — |
| 2 秒 Lease | 3/3 | 3/3 | 2 ms / 1–2 ms |
| Standby PDP | 3/3 | 3/3 | 34–38 ms / 27–28 ms |

**Per-request：全部失敗。** Primary PDP 停止後，PEP 連不上它，立刻回傳 503，AMF 的修改請求失敗，Handover 指令在 4 秒後逾時。

**2 秒 Lease：全部成功，但有條件。** 這些 Handover 都發生在 Lease 的 2 秒期限內，PEP 還留著建立連線時的授權結果，所以根本不需要 PDP。我們另外做了一輪：停止 PDP 後**等 2 秒**才 Handover。這時 Lease 已經過期，Handover 就和 Per-request 一樣失敗。Lease 只能撐過短暫的中斷。

**Standby PDP：全部成功，代價是比較慢。** PEP 先嘗試 Primary PDP，失敗後改問 Standby PDP。每次授權約 16 到 26 ms，比 Primary PDP 正常時的 8.4 ms 慢，可能是因為要先經過一次失敗的連線，再建立到 Standby PDP 的新連線。N2 因為有 2 次授權在關鍵路徑上，Handover 時間變成 34 到 38 ms。另外一輪同時停止 Primary PDP 和 Standby PDP，Handover 就失敗了。

**不 Handover 的 UE 不受影響。** 我們也測了一支停在原地的 UE：停止 PDP 後它不需要修改 SM Context，631 個 Ping 全部回覆。PDP 停止只影響**新的**Control Plane 請求，已經建立好的資料路徑繼續運作。

本實驗的「停止」是直接結束 PDP 程序，PEP 會馬上收到連線被拒，在 1 毫秒內就能轉向 Standby PDP。如果 PDP 是當住、不回應，PEP 要等滿 1.5 秒逾時才會改問 Standby PDP，Handover 時間會長很多。這種情況本研究沒有測。

## 3.4 Ping 正常，Handover 卻失敗了

上一節 Per-request 的 6 次失敗裡，N2 和 Xn 失敗的樣子並不一樣，而且從 Ping 完全看不出來。

我們在複驗時加了一項量測：在 5GC 的出口計算送往兩座 gNB 的 GTP-U 封包數（UDP 2152 埠），藉此知道 UPF 實際把下行資料送到哪裡。Handover 失敗、指令逾時後，我們重新啟動 Primary PDP，等它通過健康檢查，再觀察約 1 秒，期間**不重送**Handover 指令。下表是這 1 秒內兩座 gNB 新增的下行封包數，取自其中一輪複驗：

| Xn Handover，策略 | UE 所在 gNB | UE ready | source gNB 000008 新增 | target gNB 000009 新增 |
|---|---|---|---:|---:|
| Per-request（失敗） | 000009 | false | 204 | 0 |
| 2 秒 Lease（成功） | 000009 | true | 0 | 205 |
| Standby PDP（成功） | 000009 | true | 0 | 204 |

![Primary PDP 復原後約 1 秒內，Per-request 組的下行封包全送到 source gNB](../results/handover.svg)

Per-request 的 Xn 這一輪，整輪 1,242 個 Ping 全部有回覆，但 target gNB 從頭到尾收到 0 個下行封包，所有資料都還在送往 source gNB。

這正是第 02 章提到的 Xn 特性。Xn Handover 時，UE 先轉到 target gNB，5GC 最後才切換資料路徑。Path Switch 的授權失敗後，SMF 從沒收到修改，UPF 就繼續把資料送往 source gNB。模擬器裡的 source gNB 仍然能把封包送給 UE，所以 Ping 一切正常。

真實網路中，UE 已經離開 source gNB 的覆蓋範圍，送到 source gNB 的資料很可能到不了 UE，使用者會看到斷線。這一點是根據流程推論，本實驗沒有真實無線環境可以驗證。

N2 的失敗比較安全。5GC 在 UE 移動之前就參與準備，授權失敗時 Handover 被取消，UE 留在 source gNB（000008，ready 為 true），資料也繼續送往 source gNB，狀態是一致的。

另外，**PDP 恢復後，錯誤的狀態不會自己修好。** 觀察期內，Xn 失敗那輪的 UE 一直維持 ready 為 false、資料送往 source gNB。要恢復正常，需要有人重新觸發 Path Switch。

這個案例說明，判斷 Handover 是否成功要分開看三件事：

1. **訊令**：Handover 程序有沒有完成。
2. **UE 狀態**：UE 在哪座 gNB、能不能傳資料。
3. **資料路徑**：5GC 實際把資料送往哪裡。

只看 Ping 或只看 UE 連到哪座 gNB，都可能得出錯誤的結論。

## 3.5 排除錯誤格式的干擾

在第一批實驗中，PEP 回傳的 503 錯誤內容是純文字。Open5GS 的 AMF 預期收到 JSON 格式的錯誤（3GPP 的 ProblemDetails），所以在日誌記錄了[回應解析失敗](https://github.com/open5gs/open5gs/blob/v2.4.9/lib/sbi/message.c#L1486-L1506)。這帶出一個疑慮：Handover 失敗是因為沒有授權，還是因為 AMF 看不懂錯誤訊息？

我們把 PEP 的錯誤回應改成 JSON 格式，重做三種策略在 Primary PDP 停止時的 Handover，共 2 輪複驗（[複驗腳本](../scripts/confirm.sh)）。結果 AMF 不再出現解析錯誤，但 Per-request 的 Handover 仍然全部失敗。所以失敗的原因是缺少授權，不是錯誤格式。3.3 和 3.4 節的數字已包含複驗結果。

## 3.6 Revocation 對 Availability 的影響

前面的實驗都假設 AMF 的權限沒問題。如果 AMF 被撤權了呢？這時安全目標是：撤權之後的下一個修改請求就要被拒絕。Handover 被拒絕、因而失敗，是**符合政策的正確結果**。

以下都是 N2 Handover，每一格是一輪獨立實驗。

| 情境 | Per-request | 2 秒 Lease | Standby PDP |
|---|---|---|---|
| 撤權後立刻 Handover | 拒絕 | **放行** | 拒絕 |
| 撤權後等 2 秒再 Handover | 未測 | 拒絕 | 未測 |
| 撤權後停止 Primary PDP，再 Handover | 未測 | **放行** | 拒絕（Standby PDP 讀到撤權紀錄） |

**Lease 在兩個情境都放行了已撤權的 AMF。** 原因很直接：建立連線時已經授權過同一個修改請求，2 秒內的 Handover 都命中 Lease，PEP 根本沒有去問 PDP，也就不知道撤權了。等滿 2 秒後 Lease 到期，PEP 重新查詢，才得到拒絕。

**Standby PDP 守住了撤權。** 第一個情境中 Primary PDP 正常，直接回答了拒絕。第三個情境中 Primary PDP 已停止，PEP 改問 Standby PDP；Standby PDP 和 Primary PDP 共用資料庫，讀得到撤權紀錄，所以同樣拒絕。

這組結果證明 Lease 確實會留下一段撤權無效的時間，但沒有量出精確的長度。2 秒是從 Lease 建立的時間點起算，不是從撤權的時間點起算，所以撤權後實際還能被放行多久，取決於撤權發生時 Lease 還剩多少時間，最長接近 2 秒。

還有一點要注意：即使是 Per-request，撤權也只會拒絕**之後的**請求。已經建立的 PDU Session 和資料路徑不會因此被拆除。如果需要撤權後立刻切斷服務，需要另外的機制。

## 3.7 小結

| | Per-request | 2 秒 Lease | Standby PDP |
|---|---|---|---|
| PDP 正常時的 Handover 延遲 | N2 約 19 ms，Xn 約 10 ms | 大多在 1–3 ms | 與 Per-request 相同（只問 Primary PDP） |
| PDP 變慢 50 ms | 延遲隨授權次數放大 | 大多不受影響，Lease 到期時仍會變慢 | 本研究未測 |
| Primary PDP 停止 | Handover 全部失敗 | 2 秒內可 Handover，之後失敗 | Handover 成功，延遲稍增 |
| 撤權即時性 | 下一個請求即生效 | 最長約 2 秒內仍會放行 | 下一個請求即生效 |
| 主要風險 | PDP 是 Single Point of Failure | 撤權有空窗，沒有失效通知 | 本實驗兩個 PDP 同機、共用資料庫，仍有 shared failure point |

Lease 改善了延遲，也能撐過短暫的 PDP 中斷，但犧牲了撤權的即時性。Standby PDP 在本實驗中同時維持了可用性和撤權，代價是 Primary PDP 離線時延遲較高，而且需要另一個能讀到最新政策的決策服務。

---

上一章：[02 Mobility and Handover](02-mobility.md) · 下一章：[04 結論、限制與重現](04-conclusions.md)
