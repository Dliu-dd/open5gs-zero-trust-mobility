# 01 Zero Trust in the 5G Core

本章先說明 UE 如何透過 5G Core 上網，接著介紹 Zero Trust 的概念和我們的授權設計，最後用不移動的 UE 量測加入授權的代價，並檢查撤權是否有效。

## 1.1 UE 如何連上 5G

5G 網路可以分成兩半。靠近使用者的是 Radio Access Network（RAN），其中的 5G 基地台稱為 gNB；後面是 5G Core（5GC），負責身分驗證、連線管理和資料轉送。5GC 由多個 NF 組成，每個 NF 通常是一個獨立的程序。本專題會用到的 NF 有：

- **AMF**：UE 在 5GC 的控制入口，負責註冊、連線狀態和移動管理。
- **SMF**：管理 UE 的 PDU Session，決定資料由哪個 UPF 轉送、送往哪座 gNB。
- **UPF**：實際轉送使用者封包，是 UE 連到外部網路的閘道。

UE 開機到可以上網，大致經過兩個步驟：

1. **Registration**：UE 透過 gNB 向 AMF 報到。AMF 會找其他 NF 驗證使用者身分，通過後完成註冊。
2. **PDU Session Establishment**：UE 向網路提出連線請求。AMF 呼叫 SMF 建立一份連線狀態（SM Context），SMF 分配 IP 位址，並設定 UPF 與 gNB 之間的資料通道。完成後，UE 的封包經由「UE → gNB → UPF → 外部網路」的路徑傳送。

```text
Control Plane    UE ── gNB ── N2 ── AMF ── SBI ── SMF
                                                   │ N4
User Plane       UE ── gNB ────── N3 / GTP-U ───── UPF ── N6 ── DN
```

Control Plane 負責決定「要怎麼做」，User Plane 負責實際搬運封包。gNB 與 AMF 之間的 Control Plane 介面叫 N2；gNB 與 UPF 之間的資料通道叫 N3，封包在 N3 上以 GTP-U 協定封裝。

5G Core 採用**Service-Based Architecture**（SBA）：NF 之間用 HTTP/2 API 互相呼叫，這些 API 稱為**Service-Based Interface**（SBI）。例如 AMF 要建立 PDU Session 時，會向 SMF 送出 `POST /nsmf-pdusession/v1/sm-contexts`。NF 透過 NRF 查詢彼此的位址，也可以經由 SCP 代為轉送請求。

## 1.2 為什麼需要 Zero Trust

SBA 讓 NF 容易擴充和替換，但也代表 5GC 內部充滿 HTTP API。如果某個 NF 被入侵，或設定錯誤而送出不該送的請求，接收方能不能分辨並拒絕？

3GPP 的安全規範（TS 33.501）要求 SBI 使用 TLS 加密，並可透過 OAuth 2.0 授權：NF 先向 NRF 取得 Access Token，之後呼叫其他 NF 時出示 Token。Token 在到期前都有效，所以權限一旦發出，要撤回就得等 Token 過期，或另外建立撤銷機制。

Zero Trust 是一種更嚴格的安全模型，美國 NIST 在 [SP 800-207](https://csrc.nist.gov/pubs/sp/800/207/final) 中整理了它的原則，其中與本研究最相關的有三條：

1. 不因為請求來自內部網路就信任它。
2. 每一次存取都要驗證身分，並依照當下的政策授權。
3. 政策可以隨時變更，變更後立刻影響下一次存取。

NIST 把負責執行的元件稱為 **PEP**（Policy Enforcement Point），把負責判斷的元件稱為 **PDP**（Policy Decision Point）。PEP 擋在請求路徑上，每收到一個請求就去問 PDP，再依答案放行或拒絕。

本專題把這個模型套到 5G Core：AMF 每次呼叫 SMF，都要經過 PEP 向 PDP 即時取得授權。這樣撤權可以立刻生效，代價是每個請求多一段查詢時間，而且 5GC 從此多了一個依賴：PDP 停止時，請求就無法授權。這個取捨貫穿了後面三章。

## 1.3 我們的授權設計

### 請求路徑

```text
AMF ──h2c──> Bridge ──mTLS──> PEP ──h2c──> SCP ──h2c──> SMF
                               │
                               └──每次詢問──> PDP ──> SQLite（政策與稽核紀錄）
```

| 元件 | 角色 |
|---|---|
| Bridge | Open5GS v2.4.9 的 AMF 只會用不加密的 HTTP/2（h2c）呼叫 SMF，無法出示憑證。Bridge 代替 AMF 保管憑證，把 AMF 的請求轉成 mTLS 連線送給 PEP |
| PEP | 驗證對方憑證、取出 NF 身分，向 PDP 詢問授權。允許就轉交 SCP，拒絕就回傳 HTTP 403，PDP 無法回答則回傳 503 |
| PDP | 根據政策判斷請求能否放行，並把每次決策寫入稽核紀錄 |
| SQLite | 儲存政策、NF 狀態（是否撤權）和稽核紀錄 |
| SCP | Open5GS 原有的訊息代理，負責把請求送到 SMF |

為了讓 AMF 只能走這條路，實驗中的 SMF 向 NRF 登記的位址是 Bridge 的位址，所以 AMF 查到的「SMF」其實是 Bridge。我們再用 iptables 依程序的使用者 ID 限制連線：AMF 只能連 Bridge，只有 PEP 能連 SCP，只有 SCP 能連 SMF。實驗中也確認了 AMF 直接連 SMF 或 SCP 都會被擋下。

### 身分

PEP 從 mTLS 憑證辨識呼叫方。實驗 CA 簽發的 AMF 憑證帶有一個 URI 格式的身分：

```text
spiffe://open5gs.local/nf/AMF/amf-001
```

PEP 只接受恰好一個、格式正確的身分，從中取出 NF 類型 `AMF` 和實例 `amf-001`。這個格式參考了 SPIFFE 的工作負載身分慣例。

### 政策

PDP 收到的每個授權請求包含：呼叫方的類型與實例、目標 NF、服務名稱、HTTP 方法和路徑。本實驗的[政策](../lab/policies.json)只有兩條允許規則：

| 規則 | 方法與路徑 | 意義 |
|---|---|---|
| `amf-create-sm-context` | `POST /nsmf-pdusession/v1/sm-contexts` | AMF 可以建立 SM Context |
| `amf-modify-sm-context` | `POST /nsmf-pdusession/v1/sm-contexts/{ref}/modify` | AMF 可以修改 SM Context，`{ref}` 只接受數字編號 |

判斷順序是：

1. 呼叫方已被撤權，一律拒絕。
2. 有符合的拒絕規則，就拒絕。
3. 有符合的允許規則，就允許。
4. 都不符合，預設拒絕。

撤權透過 PDP 的管理 API 執行，例如 `POST /v1/nfs/AMF/amf-001/revoke`。因為 PEP 每次都詢問 PDP，撤權會在**下一個請求**生效，但不會主動中斷已經建立的連線。

### Trust Boundary

這是一個原型，有幾個前提要先說清楚：

- 主機管理者和 root 權限的程序是可信的。
- Bridge 保管 AMF 的私鑰，所以憑證證明的是「這個請求經過 Bridge」，而不是 AMF 本身持有憑證。若 AMF 原生支援 mTLS，就不需要 Bridge。
- 只有 AMF 到 SMF 的請求受保護，其他 NF 之間的呼叫維持原樣。

## 1.4 實驗一：加入授權要付出多少代價

### 方法

我們用 UERANSIM 模擬 1 個 UE 和 1 座 gNB，UE 不移動，比較兩組：

- **Baseline**：原始 Open5GS，AMF 直接經 SCP 呼叫 SMF。
- **Protected**：加入 Bridge、PEP、PDP 的完整授權路徑。

每一對實驗跑一次 Baseline 和一次 Protected，共 8 對。奇數對先跑 Baseline，偶數對先跑 Protected，避免先後順序造成系統性的偏差。每一輪都重建整套 5GC，量測以下項目：

| 指標 | 量法 |
|---|---|
| Registration → PDU Session Establishment | 從 UE 日誌記錄「註冊成功」到「PDU Session 建立成功」的時間。不包含註冊本身 |
| Ping RTT | 連線建立後送 5 個 Ping 到 UPF 閘道，取平均回覆時間 |
| TCP 速率 | 從 UE 往 UPF 閘道上傳約 2 秒的單一 TCP 連線，以接收端實際收到的位元組計算 |
| CPU 時間 | TCP 上傳前後，5GC 與授權程序累計 CPU 時間的差 |
| 記憶體（RSS） | TCP 上傳結束時，5GC 與授權程序的 RSS 總和。Baseline 計 11 個程序，Protected 多計 Bridge、PEP、PDP 共 14 個 |

我們用**配對差值**（同一對的 Protected 減 Baseline）的中位數來描述影響，因為配對可以抵銷不同時段主機忙碌程度的差異。

### 結果

| 指標 | Baseline 中位數 | Protected 中位數 | 配對差值中位數 | 8 對差值範圍 |
|---|---:|---:|---:|---:|
| Registration → PDU Session Establishment（ms） | 215.5 | 242 | **+25.5** | +20 至 +36 |
| Ping RTT（ms） | 0.407 | 0.416 | +0.007 | −0.068 至 +0.206 |
| TCP 速率（Mbps） | 443.98 | 439.63 | −1.19 | −68.08 至 +20.29 |
| CPU 時間（ms） | 475 | 465 | −5 | −90 至 +100 |
| 記憶體 RSS（MiB） | 219.87 | 249.23 | **+28.82** | +27.97 至 +32.03 |

原始數據見 [stationary.csv](../results/stationary.csv)。

**連線建立時間：8 對全部變慢，增加 20 到 36 ms。** 建立 PDU Session 的過程中，AMF 會呼叫 SMF 兩次：一次建立 SM Context，一次修改。兩次都要經過 Bridge、PEP、PDP。PEP 記錄了自己向 PDP 查詢的耗時，中位數在建立時是 22.77 ms，修改時是 7.81 ms。建立比較慢，因為它是整輪的第一個請求：PEP 到 PDP 的連線要在這時建立，也可能包含程式第一次執行時的暖機成本。之後的修改請求沿用同一條連線。

兩者相加約 30.6 ms，比實測的 25.5 ms 多。原因是修改請求可能在 UE 已經記錄「建立成功」之後才完成，不完全落在量測區間內。所以 25.5 ms 才是使用者實際多等的時間，不能直接把兩次授權時間相加。這 25.5 ms 也不全是 PDP 的判斷時間，還包括 Bridge 和 PEP 的轉送、mTLS 加解密、寫入稽核紀錄等整條路徑的成本。

**User Plane：看不出差異。** 使用者封包走 N3 和 UPF，不經過授權路徑，理論上不受影響。實測也是如此：Ping 兩組各 40 個全部收到，RTT 差異不到 0.01 ms。TCP 速率在 8 對中有 4 對上升、4 對下降，CPU 時間的差異方向也不一致。這代表這兩項的差異落在量測雜訊範圍內，2 秒的短測無法看出穩定的趨勢。

**記憶體：多約 29 MiB。** 8 對的增幅都在 28 到 32 MiB 之間，非常穩定。增加的部分幾乎全來自新加入的 3 個程序：Bridge、PEP、PDP 的 RSS 合計中位數是 29.1 MiB。需要注意的是，RSS 加總可能重複計算程序間共用的記憶體頁，而且不包含模擬器、流量產生器和 MongoDB，所以這個數字適合用來比較，不代表整台主機的實際用量。另外，CPU 是在 TCP 上傳期間取樣的，那時沒有授權請求，所以沒有量到授權當下的 CPU 尖峰。

### 授權是否真的有效

量到成本之後，還要確認授權確實發揮作用。我們做了三項檢查：

1. **正常放行**：Protected 8 輪都在 PEP 日誌中看到建立與修改各被允許一次，UE 也都成功上網。
2. **無法繞過**：以 AMF 的程序身分直接連 SMF 或 SCP，連線都被拒絕。
3. **Revocation 生效**：另跑一輪，在 UE 開機前撤銷 `amf-001` 的權限。結果 UE 仍然可以註冊，因為註冊不經過 AMF 到 SMF 的路徑；但建立 SM Context 時被 PEP 拒絕，UE 沒有拿到資料通道，PDP 的稽核紀錄寫著拒絕原因 `revoked`（[檢查結果](../results/checks.csv)）。

另外，[`scripts/smoke_test.sh`](../scripts/smoke_test.sh) 用一個模擬的後端服務，自動檢查五種情況：

| 情況 | 預期回應 |
|---|---|
| 合法請求 | 放行，後端回 201 |
| 不在政策內的請求 | 403 |
| 撤權後的請求 | 403 |
| 恢復權限後的請求 | 放行，後端回 201 |
| PDP 停止 | 503 |

這項測試只證明 PEP 和 PDP 的邏輯正確，沒有用真實 UE 驗證恢復權限後連線能否自動恢復。

## 1.5 小結

在 UE 不移動的情況下，Zero Trust 授權的代價集中在 Control Plane：建立 PDU Session 多約 25 ms，記憶體多約 29 MiB。User Plane 的延遲和速率看不出影響。授權本身如預期運作：合法請求放行，繞過路徑被擋，撤權的 AMF 無法建立連線。

不過，UE 建立連線通常只發生一次。真正頻繁觸發 AMF 呼叫 SMF 的是移動：每次 Handover 都要修改 SM Context。下一章就來看授權對 Handover 的影響。

---

上一章：[00 總覽](00-overview.md) · 下一章：[02 Mobility and Handover](02-mobility.md)
