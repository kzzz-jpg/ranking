# CMS / DOMjudge 記分板封存 — 規格書

技術棧：Go + native SQL (`database/sql`) + Gin + PostgreSQL + Vite + Vue 3。

## 1. 目標

記分板封存與管理網站，兼容 **CMS Ranking** 與 **DOMjudge**：

1. **上傳 CMS dump**：管理員把 `ranking/` 整包 zip 上傳。
2. **從來源連結抓取**：管理員貼來源 URL，後端非同步抓取、入庫。
   - CMS：給 base URL，後端 Go dumper 抓整棵靜態 webview。
   - DOMjudge：給 API base + contest id + token，後端呼叫 DOMjudge API 抓 standings JSON，前端自繪排名表。
3. 管理員可為每場比賽命名與分類（自由文字），事後可改。
4. 公開瀏覽所有記分板，點進去看完整介面。
5. 修掉原 Python 腳本導致 `index.html` 抓不到資料的 bug（Go dumper 一併修掉）。

## 2. 腳本 bug 分析與修法（已實測）

### 現象
`newRankingDump.py` 產出的 `ranking/index.html` 在一般靜態 server / 本機開起來抓不到資料。

### 根因
- 前端 `Config.js` 抓 list 資料用目錄網址：`contests/`、`tasks/`、`teams/`、`users/`。
- 腳本存成 `<目錄>/index.json` 並寫 `.htaccess`（`DirectoryIndex index.json`），但 `.htaccess` 只有 Apache 認得。一般 server 目錄請求 404 → 前端 `init_contests` 失敗 → 整包沒資料。

### 修法（兩層）
1. **Go dumper 端**：dump 完直接 patch `Config.js`，把 `contests/` → `contests/index.json`（tasks/teams/users 同理）。dump 出來的資料夾在任何靜態 server 都能跑。
2. **Go 伺服器端**：服務 `/raw/:slug/*` 時，目錄請求自動回傳該目錄 `index.json`。即使上傳未 patch 的 dump 也能顯示。

## 3. 系統架構

```
瀏覽器 (Vue SPA)
   │
Go / Gin 後端
   ├─ /api/*                       JSON API（公開 + 管理員）
   ├─ /raw/:slug/*                 CMS 記分板靜態檔（目錄自動導 index.json）
   ├─ / (SPA fallback)             Vue 前端
   │
   ├── PostgreSQL                  metadata、來源、任務、管理員
   └─ 檔案系統 data/scoreboards/<slug>/   dump 樹 / DOMjudge JSON
```

- CMS 記分板本體是靜態 webview 樹 → 存檔案系統，由 `/raw/:slug/*` 服務，前端 iframe 嵌入。
- DOMjudge 記分板 → 存 API 抓回的 JSON，前端用 Vue 排名表元件渲染。
- metadata、來源、任務、帳號 → PostgreSQL + native SQL。

## 4. 目錄結構

```
cmsRankingStorage/
  backend/
    main.go
    go.mod
    config/config.go
    internal/
      auth/                # 登入、JWT、middleware
      store/               # database/sql + pgx，手寫 SQL；migrations/*.sql
      handler/             # Gin handlers（public / admin）
      scoreboard/          # 靜態檔服務 + directory index 改寫 + Config.js patch
      dump/                # cms dumper + domjudge dumper
  frontend/
    package.json
    vite.config.ts
    src/                   # Vue 3 + vue-router + pinia
  data/scoreboards/        # gitignore
  deploy/                  # setup-vps.sh / deploy.sh / systemd unit
  SPEC.md
```

## 5. 資料庫 schema（native SQL）

```sql
CREATE TABLE admins (
  id            BIGSERIAL PRIMARY KEY,
  username      TEXT UNIQUE NOT NULL,
  password_hash TEXT NOT NULL,           -- bcrypt
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE scoreboards (
  id            BIGSERIAL PRIMARY KEY,
  slug          TEXT UNIQUE NOT NULL,    -- URL 路徑
  title         TEXT NOT NULL,           -- 管理員命名（自由文字）
  category      TEXT,                    -- 管理員分類（自由文字）
  year          INT,
  type          TEXT NOT NULL DEFAULT 'cms',  -- 'cms' | 'domjudge'
  source_url    TEXT,                    -- CMS base URL（DOMjudge 為 API base；上傳者 NULL）
  storage_path  TEXT NOT NULL,           -- 相對 data root 的目錄
  external_url  TEXT,                    -- DOMjudge 活頁面 URL（iframe fallback 用，可空）
  status        TEXT NOT NULL DEFAULT 'published',  -- draft / published
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sources (
  id               BIGSERIAL PRIMARY KEY,
  type             TEXT NOT NULL,        -- 'cms' | 'domjudge'
  -- CMS
  url              TEXT,                 -- CMS Ranking base URL
  -- DOMjudge
  dj_api_base      TEXT,                 -- DOMjudge API base，如 https://domjudge.example
  dj_contest_id    TEXT,                 -- DOMjudge contest cid
  dj_api_user      TEXT,
  dj_api_secret    TEXT,                 -- DOMjudge API token（加密存放，見 §10）
  -- 共用
  default_title    TEXT,
  default_category TEXT,
  last_fetched_at  TIMESTAMPTZ,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE fetch_jobs (
  id            BIGSERIAL PRIMARY KEY,
  source_id     BIGINT REFERENCES sources(id) ON DELETE SET NULL,
  type          TEXT NOT NULL,           -- 'cms' | 'domjudge'
  source_url    TEXT NOT NULL,
  scoreboard_id BIGINT REFERENCES scoreboards(id) ON DELETE SET NULL,
  status        TEXT NOT NULL,           -- pending / running / succeeded / failed
  log           TEXT,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  finished_at   TIMESTAMPTZ
);
```

驅動：`jackc/pgx/v5/stdlib` 註冊進 `database/sql`，全部手寫 SQL，不用 ORM。
`dj_api_secret` 用 AES-GCM（key 由環境變數給）加密後存，不存明文。

## 6. 後端 API（Gin）

### 公開
| Method | Path | 說明 |
|---|---|---|
| GET | `/api/scoreboards` | 列表（可 filter category/year/type） |
| GET | `/api/scoreboards/:slug` | 單筆 metadata |
| GET | `/api/scoreboards/:slug/scoreboard-data` | DOMjudge：回傳聚合 standings JSON（cms 不用） |
| GET | `/raw/:slug/` | CMS 記分板 `index.html` |
| GET | `/raw/:slug/*path` | CMS 靜態檔，目錄自動導 `index.json` |

### 管理員（JWT middleware）
| Method | Path | 說明 |
|---|---|---|
| POST | `/api/admin/login` | 帳密 → JWT（http-only cookie） |
| GET | `/api/admin/me` | 目前登入者 |
| GET/POST | `/api/admin/scoreboards` | 列表 / 新建 metadata |
| PATCH/DELETE | `/api/admin/scoreboards/:id` | 改 title/category/year/status / 刪除（含檔案） |
| POST | `/api/admin/scoreboards/upload` | 上傳 CMS zip → 解壓、patch、入庫（帶 title/category） |
| GET/POST | `/api/admin/sources` | 來源列表 / 新增（cms 或 domjudge） |
| DELETE | `/api/admin/sources/:id` | 刪來源 |
| POST | `/api/admin/sources/:id/fetch` | 觸發抓取（建 fetch_job，可覆蓋 title/category） |
| GET | `/api/admin/jobs/:id` | 任務狀態與 log |

### CMS 靜態檔服務（核心修法）
- `/raw/:slug/contests/` → `.../contests/index.json`（`application/json`）。
- `/raw/:slug/scores` → `.../scores`。
- 其餘照實吐檔。入庫時就先 patch 好 `Config.js`（不每次請求 patch）。

## 7. 抓取流程（非同步）

1. 管理員在 `/admin/sources` 新增來源（type=cms 給 base URL；type=domjudge 給 API base + cid + token）。
2. 點「抓取」→ 建 `fetch_jobs`（pending），回 job id。可現場覆蓋 title/category。
3. worker 執行對應 dumper，寫到暫存目錄：
   - **CMS dumper（Go 重寫）**：HTTP GET 一批相對 URL（`contests/`、`tasks/`、`teams/`、`users/`、`subchanges/`、`submissions/`、`history`、`scores`、`sublist/*`、`flags/*`、各 JS/CSS/圖），目錄存 `index.json`，`Ranking.html` 存成 `index.html`，最後 patch `Config.js`。
   - **DOMjudge dumper（Go）**：HTTP Basic auth 呼叫 `/api/v4/contests/:cid`、`/problems`、`/teams`、`/groups`、`/organizations`、`/scoreboard`，存成 `contest.json`、`problems.json`、`teams.json`、`groups.json`、`organizations.json`、`scoreboard.json`。
4. 成功 → 搬到 `data/scoreboards/<slug>/` → upsert `scoreboards` → job `succeeded`。失敗 → job `failed` + log。
5. 前端輪詢 `/api/admin/jobs/:id`。

> DOMjudge API 需該 contest 公開或 token 有權限；token 用 Basic auth（`dj_api_user:dj_api_secret`）。

## 8. 上傳流程（CMS zip）

1. 管理員把 `ranking/` 壓成 zip 上傳，連同 title/category。
2. 後端解壓到暫存，驗證含 `index.html` 與 `contests/index.json`。
3. patch `Config.js`。
4. 搬到 `data/scoreboards/<slug>/`，建 `scoreboards` 記錄（`type=cms`、`source_url` NULL）。

## 9. 前端（Vue 3 + Vite）

### 頁面
- `/`：公開總覽，依 category 分組、year 排序，純文字列表式。
- `/s/:slug`：記分板檢視頁。
  - `type=cms` → iframe 嵌 `/raw/:slug/`。
  - `type=domjudge` → 載入 `/api/scoreboards/:slug/scoreboard-data`，用 Vue 排名表元件渲染。
- `/admin/login`、`/admin`、`/admin/scoreboards`、`/admin/scoreboards/new`（上傳 zip / 從來源抓 兩個 tab）、`/admin/sources`、`/admin/jobs`。

### DOMjudge 排名表元件
欄位：排名、隊伍（含 affiliation）、解題數、總時間（含罰分）、每題 cell（嘗試數 / 是否 AC / 首過標示）。資料來自存的 JSON。靜態封存，不追 live。

### 技術
- Vue 3 `<script setup>` + vue-router + pinia；HTTP 包一層自動帶 cookie。
- 開發時 Vite proxy `/api`、`/raw` 到 Go。打包後 Go serve `dist` + SPA fallback。

### 設計風格（硬性要求）
- **不用表情符號 / emoji / icon 為主視覺**。需要圖示只用極少量單色線條 svg，能免則免。
- **不用漸層**（gradient）。色塊一律平塗。
- **不要「AI / 套版 SaaS」味道**：不出現 hero 漸層大字、rounded-2xl 卡海、glassmorphism、浮誇陰影、紫色藍色酷炫配色的著陸頁感。
- 走**克制的檔案館 / 競程成績站**氣質：近單色調 + 一個低飽和強調色、細邊框（1px hairline）、資訊密度高、字體用系統 sans + 等寬（數字 / 排名 / 時間用 tabular mono）、留白節制、圓角很小或無。
- 配色建議：底 `#fafafa` / 卡與表 `#fff` / 邊框 `#e4e4e4` / 主文字 `#1a1a1a` / 次文字 `#666` / 強調色一個（例如 `#0b6bcb` 或更沉的 `#1f4d8a`），AC 用低飽和綠、未 AC 用中性灰，不要花。
- 動效降到最低：只有狀態切換、載入、展開收合這種功能性過渡，不做裝飾性動畫。

## 10. 管理員認證與機敏資料

- 帳密 bcrypt；第一個 admin 由 CLI / 環境變數建立。
- 登入發 JWT（HS256，24h）放 http-only cookie；middleware 驗 `/api/admin/*`。公開 API 不需認證。
- `sources.dj_api_secret` 用 AES-GCM 加密存（key 由 `APP_SECRET_KEY` 環境變數提供）。