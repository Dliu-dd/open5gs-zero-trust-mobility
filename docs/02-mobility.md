# 02 Mobility and Handover

上一章的 UE 不會移動，AMF 只在建立連線時呼叫 SMF 兩次。但 UE 一旦開始移動，每換一座 gNB，AMF 就要再呼叫 SMF，修改資料該送往哪裡。本章說明兩種 Handover 流程的差異，並量測授權對 Handover 時間和資料連續性的影響。

## 2.1 什麼是 Handover

UE 離開一座 gNB 的覆蓋範圍、進入另一座時，網路必須把它的連線轉移過去，這個過程叫 **Handover**。對 5GC 來說，Handover 最關鍵的一步是：下行資料原本由 UPF 送往 source gNB，現在要改送 target gNB。這件事由 SMF 指揮 UPF 完成，而 SMF 是透過 AMF 呼叫「修改 SM Context」得知 Handover 的。

所以每次 Handover 都會觸發 AMF 呼叫 SMF，也就會經過我們的授權。以下比較同一個 AMF 底下的兩種 Handover 方式。

### N2 Handover：由 5GC 主導

兩座 gNB 之間沒有直接連線時，Handover 要經由 AMF 協調，所有訊息都走 N2 介面：

1. source gNB 判斷 UE 需要進行 Handover，向 AMF 送出 Handover Required。
2. AMF 呼叫 SMF 準備 Handover（**第 1 次修改 SM Context**）。
3. AMF 要求 target gNB 準備資源，target gNB 回覆確認。
4. AMF 把 target gNB 的資料通道資訊交給 SMF（**第 2 次修改**）。
5. AMF 通知 source gNB 下達 Handover 指令，UE 轉到 target gNB。
6. target gNB 向 AMF 送出 Handover Notify，表示 UE 已經到了。
7. AMF 通知 SMF Handover 完成，SMF 讓 UPF 把下行資料改送 target gNB（**第 3 次修改**）。

5GC 在 UE 移動**之前**就參與準備。如果準備階段失敗，Handover 會取消，UE 留在 source gNB，連線不受影響。

### Xn Handover：gNB 之間直接協調

兩座 gNB 之間有 Xn 介面時，可以直接協調 Handover，5GC 到最後才參與：

1. source gNB 透過 Xn 請 target gNB 準備資源。
2. UE 轉到 target gNB。
3. target gNB 向 AMF 送出 Path Switch Request，要求把資料路徑切過來。
4. AMF 呼叫 SMF，SMF 讓 UPF 把下行資料改送 target gNB（**唯一 1 次修改 SM Context**）。
5. AMF 回覆 target gNB，Handover 完成。

Xn Handover 只需要 1 次修改，對 5GC 的負擔比較小。但 5GC 參與時，UE**已經**在 target gNB 了。如果這時 Path Switch 失敗，UE 位於 target gNB，下行資料卻還送往 source gNB。第 03 章會看到這個情況真的發生。

這兩種流程的完整定義見 [3GPP TS 23.502 §4.9.1](https://www.etsi.org/deliver/etsi_ts/123500_123599/123502/15.08.00_60/ts_123502v150800p.pdf#page=122)。

## 2.2 實驗方法

### 工具

上一章使用的 UERANSIM v3.2.7 不支援 Handover，所以本章改用 [PacketRusher v2.0.0](https://github.com/HewlettPackard/PacketRusher/tree/v2.0.0)。它可以模擬 1 個 UE 和 2 座 gNB（編號 000008 與 000009），並透過指令觸發 N2 或 Xn Handover。

PacketRusher 模擬的是 Handover 時 gNB 與 5GC 之間的訊令，沒有真實的無線訊號，也沒有完整模擬兩座 gNB 之間的資料轉送。所以這裡量到的是**5GC 處理 Handover 的時間**，不是 UE 實際斷訊的時間。

### 流程

每一輪先讓 UE 在 gNB 000008 完成註冊和 PDU Session 建立，然後在兩座 gNB 之間來回 Handover：

```text
000008 → 000009 → 000008 → 000009 → ...
```

每次 Handover 完成後，等待一段時間再查詢 UE 狀態，接著觸發下一次 Handover。我們用兩種等待時間代表不同的移動頻率：

| 設定 | 實測 Handover 間隔（中位數） | 每輪 Handover 次數 |
|---|---:|---:|
| 高頻 | 約 0.67 秒 | 8 次 |
| 低頻 | 約 1.62 秒 | 5 次 |

Handover 間隔只代表 Handover 事件有多密集，不能換算成車速。真實網路中，Handover 頻率取決於 gNB 密度、覆蓋範圍和移動路線。

### 成功的判定

一次 Handover 要同時滿足以下條件才算成功：

1. Handover 指令在 4 秒內正常結束。
2. PacketRusher 日誌有 Handover 開始和完成的紀錄。
3. UE 所在的 gNB 是指定的目標 gNB。
4. UE 狀態為 `ready`（可以傳資料）。
5. PDU Session 仍然存在。

### 量測項目

**HandoverSignaling Latency**：從 PacketRusher 日誌讀取 Handover 開始到完成的時間，解析度 1 ms。兩種 Handover 的終點不同：

- N2：從發起 Handover 到送出 Handover Notify（上面流程的第 1 到 6 步）。第 3 次修改發生在 Notify 之後，不在量測區間內。
- Xn：從發起 Handover 到模擬器記錄 Handover 完成（第 1 到 5 步）。

因為終點不同，N2 和 Xn 的時間不能直接比大小，只能各自比較 Baseline 和 Protected。

**資料連續性**：整輪期間，UE 每 5 ms 送一個 Ping 到 UPF 閘道，記錄遺失數量，以及兩個連續回覆之間的最長間隔。最長間隔包含 Ping 本身 5 ms 的週期和系統排程延遲，不等於斷線時間。

## 2.3 結果

Baseline 和 Protected 在兩種頻率下各跑一輪，共 8 輪、52 次 Handover。

| Handover 類型與頻率 | 成功次數（每組） | Median Signaling Latency Baseline → Protected | 每次 Handover 的授權次數 | Ping 遺失 Baseline → Protected | 最長回覆間隔 Baseline → Protected |
|---|---:|---:|---:|---:|---:|
| N2，高頻 | 8/8 | 1 → 18.5 ms | 3 | 0 → 0 | 7.10 → 9.05 ms |
| N2，低頻 | 5/5 | 1 → 19 ms | 3 | 0 → 0 | 8.79 → 7.67 ms |
| Xn，高頻 | 8/8 | 1 → 10 ms | 1 | 14/1,146 → 14/1,151 | 25.51 → 28.00 ms |
| Xn，低頻 | 5/5 | 1 → 11 ms | 1 | 0 → 0 | 6.04 → 6.04 ms |

原始數據：[matrix.csv](../results/matrix.csv)（每輪彙總）、[events.csv](../results/events.csv)（每次 Handover）、[decisions.csv](../results/decisions.csv)（每次授權）、[probes.csv](../results/probes.csv)（每個 Ping 回覆）。

## 2.4 解讀

### 授權次數決定 Handover 變慢多少

Baseline 的 HandoverSignaling Latency 只有約 1 ms，代表 Open5GS 處理 Handover 本身非常快。加入授權後，N2 慢了約 18 ms，Xn 慢了約 9 ms，差距大約是兩倍。

原因在於每次 Handover 落在量測區間內的授權次數不同。Protected 在正常情況下，每次授權的耗時中位數是 8.4 ms（範圍 6.8 到 22.1 ms）。

| Handover 類型 | 量測區間內的授權次數 | 預估增加 | 實測增加 |
|---|---:|---:|---:|
| N2 | 2（第 1、2 次修改） | 2 × 8.4 ≈ 17 ms | 17.5–18 ms |
| Xn | 1 | 1 × 8.4 ≈ 8 ms | 9–10 ms |

預估和實測相當接近。剩下不到 2 ms 的差距，可能來自 Bridge 和 PEP 轉送請求本身。所以授權的成本可以用一個簡單的方式估計：**每次 Handover 在關鍵路徑上要授權幾次，乘上每次授權的時間**。只量 PDP 的 API 回應時間是不夠的，還要知道它在 Handover 流程中被呼叫幾次。

N2 的第 3 次授權發生在 Handover Notify 之後，這時 UE 已經在 target gNB，不影響這裡量的 Signaling Latency。但它仍然影響下行資料何時改送 target gNB，也會增加 PDP 的負載。

### Handover 頻率沒有讓單次 Handover 變慢

高頻和低頻的 Signaling Latency 差不多，N2 是 18.5 和 19 ms，Xn 是 10 和 11 ms。Handover 越頻繁，單位時間內的授權請求越多，但在這個負載下，PDP 處理得過來，單次 Handover 並沒有變慢。

每輪最初一兩次 Handover 比較慢，例如 N2 高頻的前兩次是 27 和 26 ms，之後穩定在 17 到 19 ms。這和第 01 章看到的現象一樣：程式剛開始執行時有暖機成本。

### User Plane 沒有因為授權而中斷

正常情況下，52 次 Handover 全部成功。N2 Handover 期間 Ping 完全沒有遺失，最長回覆間隔只有 7 到 9 ms，接近 Ping 本身 5 ms 的週期。

高頻 Xn Handover 兩組都遺失了 14 個 Ping，最長間隔都約 25 到 28 ms。Baseline 沒有授權也出現相同的遺失，所以不能歸咎於授權，比較可能是模擬器在頻繁 Xn Handover 時的行為。低頻 Xn 則完全沒有遺失。

## 2.5 小結

在授權服務正常時，Zero Trust 授權讓 Handover 變慢，但沒有讓 Handover 失敗：

- 每次授權約 8.4 ms，Handover 變慢的幅度等於**關鍵路徑上的授權次數 × 每次授權時間**。N2 有 2 次在關鍵路徑上，Xn 只有 1 次。
- 52 次 Handover 全部成功，User Plane 沒有因為授權而中斷。
- Handover 頻率在本實驗範圍內不影響單次 Handover 時間。

這些結果建立在 PDP 一直正常回應的前提上。Handover 需要即時授權，PDP 也就成了 Handover 的必要條件。下一章就來看 PDP 變慢或停止時會發生什麼事。

---

上一章：[01 Zero Trust in the 5G Core](01-zero-trust.md) · 下一章：[03 Availability and Revocation](03-availability.md)
