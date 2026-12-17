# Zero Trust in 5G Core Networks

**Balancing Security, Mobility and Availability**

清華大學「次世代行動網路」（IIS 501000）期末專題 · 2026 年 12 月

## 摘要

5G Core（5GC）由多個 Network Function（NF）組成，彼此用 HTTP API 互相呼叫。一般部署會預設 5GC 內部是可信的：請求只要能送到對方，對方大多照做。Zero Trust 採取相反的立場：不因為請求來自內部就信任它，每一次呼叫都要確認是誰發出的，以及它有沒有權限做這件事。

本專題以 Open5GS 實作 Zero Trust，對 AMF 送往 SMF 的 SM Context 建立與修改請求採用 Per-request Authorization，再依序回答三個問題：

1. **Security Overhead**：加入授權後，UE 建立連線會慢多少？撤銷某個 NF 的權限後，它是否真的無法再操作？
2. **Mobility**：UE 在兩個 gNB 之間進行 Handover 時，重新授權會增加多少延遲？是否可能導致 Handover 失敗？
3. **Availability**：授權服務本身變慢或停止時，網路還能運作嗎？如果用 Lease 或 Standby PDP 來補救，撤權還會即時生效嗎？

主要發現如下：

- **建立連線約慢 25 ms。** 從 UE 完成 Registration 到 PDU Session 建立完成，8 組配對實驗的增幅中位數是 25.5 ms，記憶體多用約 29 MiB。撤權後，該 AMF 無法再替 UE 建立 PDU Session。
- **Handover 延遲取決於授權次數。** N2 Handover 的 Signaling Latency 從 1 ms 增加到 18.5–19 ms，Xn Handover 則增加到 10–11 ms。每次授權約花 8.5 ms：N2 Handover 在量測區間內要授權 2 次，Xn 只要 1 次，兩者的差距就從這裡來。正常情況下 52 次 Handover 全部成功。
- **Primary PDP 離線時，Lease 和 Standby PDP 都能讓 Handover 完成，只有 Standby PDP 能即時拒絕已撤權的 AMF。** 每次都向授權服務查詢的設計在授權服務停止後，6 次 Handover 全部失敗。改用 2 秒 Lease 或 Standby PDP，各 6 次全部成功。但在 Revocation 測試中，Lease 兩次都放行了已撤權的 AMF，Standby PDP 則正確拒絕。
- **Ping 正常不代表 Handover 成功。** 有一次 Xn Handover 因為授權服務停止而失敗，期間 1,242 個 Ping 全部有回覆，但 5GC 送給 target gNB 的下行封包是 0 個。資料其實一直走 source gNB，因為模擬環境裡 source gNB 仍然可以送達 UE。

根據這些結果，我們的建議是：需要即時撤權的系統應採用可以讀到最新政策的 Standby PDP，而不是用 Lease 換取速度。驗證 Handover 時，也要直接檢查資料走的路徑，不能只看 Ping。

## 章節導覽

| 章節 | 內容 |
|---|---|
| [01 Zero Trust in the 5G Core](01-zero-trust.md) | 5G Core 的基本運作、Zero Trust 的概念、我們的授權設計，以及加入授權後的延遲、資源用量與撤權效果 |
| [02 Mobility and Handover](02-mobility.md) | N2 與 Xn 兩種 Handover 流程的差異、Handover 過程中會觸發幾次授權，以及授權對 Handover 時間的影響 |
| [03 Availability and Revocation](03-availability.md) | 授權服務變慢或停止時的三種應對策略，以及這些策略與即時撤權之間的衝突 |
| [04 結論、限制與重現](04-conclusions.md) | 三個問題的答案、設計建議、研究限制、後續方向，以及重現實驗與讀取資料的方法 |

各章可以單獨閱讀，但 02 和 03 會沿用前一章介紹的名詞與量測方法，依序閱讀會比較順。

## 實驗環境

所有實驗都在同一台 Linux 主機上進行，規格為 2 vCPU、約 3.8 GiB 記憶體、Ubuntu 22.04。

| 元件 | 版本 | 用途 |
|---|---|---|
| Open5GS | v2.4.9 | 5G Core（AMF、SMF、UPF 等） |
| UERANSIM | v3.2.7 | 模擬 UE 與 gNB，用於不移動的實驗（第 01 章） |
| PacketRusher | v2.0.0 | 模擬 UE 與兩座 gNB，用於 Handover 實驗（第 02、03 章）。UERANSIM 這個版本不支援 Handover |
| 授權元件 | 本專題以 Go 撰寫 | Bridge、PEP、PDP，說明見第 01 章 |

每一輪實驗都在獨立的 Linux network namespace 中重新啟動整套 5GC，並重建訂戶資料庫，結束後全部關閉，輪與輪之間不共用狀態。每輪只有 1 個 UE、1 個 PDU Session、1 個 AMF；Handover 實驗另有 2 座 gNB。

實驗共分三批：

| 批次 | 輪數 | 內容 | 章節 |
|---|---:|---|---|
| Stationary | 16 + 1 | 8 對有無授權的配對比較，外加 1 輪撤權檢查 | 01 |
| Handover and PDP Resilience | 25 | 正常 Handover、PDP 延遲或離線、撤銷 AMF 權限 | 02、03 |
| PDP Outage and Revocation Retests | 16 | 改用 JSON 錯誤格式，重做授權服務停止與撤權的案例 | 03 |

同一輪裡的多次 Handover 彼此相關，不能當成獨立樣本。所以本研究的數字適合用來比較不同設計，不適合拿來估計商用網路的可靠度。

## 研究範圍

本研究**有**涵蓋：

- AMF 呼叫 SMF 建立與修改 PDU Session 的請求（共兩種 API），每次都經過授權
- 以憑證辨識 NF 身分、預設拒絕、即時撤權
- 同一個 AMF 底下的兩種 Handover：N2 與 Xn
- 三種測試情境：PDP Latency（額外延遲）、PDP Outage（服務離線）、Revocation（撤銷 AMF 權限）

本研究**沒有**涵蓋：

- 其他 NF 之間的呼叫（例如 SMF 呼叫 AMF、AMF 呼叫 AUSF）
- 3GPP 標準中以 NRF 發放 OAuth 2.0 Access Token 的完整流程
- 針對個別使用者（UE）的授權
- 跨 AMF Handover、多個 UE、真實無線環境、跨主機的 Standby PDP

## 術語表

以下名詞會在各章第一次出現時再說明一次。

**5G 系統元件**

| 名詞 | 說明 |
|---|---|
| UE（User Equipment） | 使用者的終端裝置，例如手機 |
| gNB | 5G 基地台，負責無線接取 |
| 5GC（5G Core） | 5G 核心網路，由多個 NF 組成 |
| NF（Network Function） | 5GC 中的一個功能元件，通常是一個獨立程序 |
| AMF（Access and Mobility Management Function） | 管理 UE 的註冊、連線狀態與移動，是 UE 在 5GC 的控制入口 |
| SMF（Session Management Function） | 管理 PDU Session：分配 IP、決定資料走哪個 UPF、指揮 UPF 把封包送到哪個 gNB |
| UPF（User Plane Function） | 實際轉送使用者資料封包的元件，是 UE 對外連網的閘道 |
| NRF（Network Repository Function） | NF 的服務註冊與查詢中心，NF 透過它找到彼此的位址 |
| SCP（Service Communication Proxy） | NF 之間的訊息代理，可以代為路由請求 |

**介面與程序**

| 名詞 | 說明 |
|---|---|
| Control Plane / User Plane | Control Plane 傳遞「要怎麼做」的訊令，例如註冊、建立連線、Handover；User Plane 傳遞使用者的實際資料 |
| SBA / SBI | Service-Based Architecture。NF 之間以 HTTP/2 API 互相呼叫，這些 API 稱為 Service-Based Interface |
| N2 | gNB 與 AMF 之間的 Control Plane 介面 |
| N3 | gNB 與 UPF 之間的 User Plane 介面，封包以 GTP-U 通道傳送 |
| Xn | 兩座 gNB 之間的直接介面 |
| GTP-U | 在 5GC 與 gNB 之間封裝使用者資料的通道協定，使用 UDP 2152 埠 |
| Registration | UE 開機後向 5GC 報到、完成身分驗證的程序 |
| PDU Session | UE 與外部資料網路之間的邏輯連線，用來傳送使用者資料 |
| SM Context | SMF 為每個 PDU Session 保存的狀態。AMF 透過「建立」與「修改」SM Context 的 API 操作它 |
| Handover | UE 從一座 gNB 移到另一座時，把連線轉移過去的程序 |

**Zero Trust and Authorization**

| 名詞 | 說明 |
|---|---|
| Zero Trust | 不因為網路位置而預設信任任何請求，每次存取都要驗證身分、依政策授權的安全模型，參見 [NIST SP 800-207](https://csrc.nist.gov/pubs/sp/800/207/final) |
| PEP（Policy Enforcement Point） | 擋在請求路徑上，詢問 PDP 後決定放行或拒絕 |
| PDP（Policy Decision Point） | 根據政策回答「這個請求可不可以」 |
| mTLS（mutual TLS） | 連線雙方都出示憑證，互相驗證身分 |
| Revocation | 撤銷某個 NF 的權限，讓它之後的請求全部被拒絕 |
| Per-request Authorization | PEP 對每個受保護的請求都向 PDP 查詢一次 |
| Lease | PEP 保留最近一次允許修改 SM Context 的決策，2 秒內相同的修改請求可沿用該決策 |
| Standby PDP | 本研究的實驗策略之一：Primary PDP 無法回答時，PEP 改問另一個 PDP |

**量測與統計**

| 名詞 | 說明 |
|---|---|
| Baseline / Protected | Baseline 是原始 Open5GS；Protected 加入本專題的授權路徑 |
| 中位數 | 數值排序後位在中間的值。樣本少、偶有極端值時，比平均數穩定 |
| 配對差值 | 同一對實驗中，Protected 減去 Baseline 的差。可以抵銷不同時段之間主機狀態的差異 |
| RTT（Round-Trip Time） | 封包來回時間，這裡指 Ping 的回覆時間 |
| RSS（Resident Set Size） | 程序實際佔用的實體記憶體 |

---

下一章：[01 Zero Trust in the 5G Core](01-zero-trust.md)
