# CMS / DOMjudge 記分板封存

管理並公開競程比賽記分板的網站。兼容 **CMS Ranking**（整包靜態 webview）與 **DOMjudge**（API snapshot + 自繪排名表）。

技術棧：Go + Gin + native SQL (`database/sql`) + PostgreSQL + Vite + Vue 3。

## 功能

- 公開瀏覽記分板總覽（依分類 / 年份），點進去看完整介面。
- 管理員：
  - 上傳 CMS dump（`ranking/` 整包 zip）。
  - 維護「來源連結」，後端非同步抓取入庫（CMS：Go dumper；DOMjudge：API snapshot）。
  - 為每場比賽命名、分類（自由文字）、編輯、刪除。
- 修掉原 `newRankingDump.py` 的 bug：`Config.js` 用目錄網址抓資料，在無 directory index 的靜態 server 會 404。dump 完自動 patch `Config.js`，伺服器端對目錄請求自動回傳 `index.json`。

## 目錄

```
backend/    Go API + 靜態檔服務 + dumper + worker
frontend/   Vue 3 SPA
data/       記分板檔案（執行時產生，gitignore）
```

## 開發

需要 Go 1.26+、Node 20+、PostgreSQL。

```sh
docker compose up -d postgres          # 本機 5433 -> 容器 5432

export DATABASE_URL="postgres://cmsrank:cmsrank@localhost:5433/cmsrank?sslmode=disable"
export JWT_SECRET="dev-secret" APP_SECRET_KEY="dev-app-key-please-rotate"
export ADMIN_USER=admin ADMIN_PASS=adminpass DEV=1
cd backend && go run .                  # :8088

cd frontend && npm install && npm run dev   # http://localhost:5173
```

## VPS 部署（直接跑 Go 執行檔 + systemd）

不用 Docker，在 VPS 上直接跑編譯好的 Go 執行檔，systemd 管理，前面放反向代理。

### 首次設定（VPS 上跑一次）

```sh
sudo bash setup-vps.sh
```

建立系統帳號 `cmsrank`、`/opt/cmsrank/{releases,data}`、`/etc/cmsrank.env`（自動產生密鑰，`ADMIN_PASS` 只顯示一次）、本地 PostgreSQL role/db、systemd unit 並 enable。

- 外部/代管 PostgreSQL：`SKIP_POSTGRES=1 sudo bash setup-vps.sh`，再改 `/etc/cmsrank.env` 的 `DATABASE_URL`。
- ARM VPS：deploy 時加 `GOARCH=arm64`。
- 8080 被占用：`APP_PORT=8400 sudo bash setup-vps.sh`。deploy 的 `deploy/config.sh` 與反向代理都要用同一個 port。

### 部署（開發機上，每次更新跑）

```sh
./deploy/deploy.sh user@vps.example.com          # 預設 linux/amd64
GOARCH=arm64 ./deploy/deploy.sh user@vps.example.com
```

或把目標寫進 `deploy/config.sh`（gitignore）省得每次帶。版號放 `/opt/cmsrank/releases/<時間>/`，`current` 指向最新版，保留最近 3 版（`KEEP=N`），`data/` 跨部署保留。VPS 本機直接 build 則 `LOCAL_INSTALL=1 ./deploy/deploy.sh`。

### 反向代理

service 只聽 `127.0.0.1:8080`，前面放 nginx/caddy 或 Cloudflare Tunnel 對外。Caddy：

```
rank.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

Cloudflare Tunnel 在現有 ingress 加一條即可（app 不需改動）：

```yaml
# /etc/cloudflared/config.yml  (catch-all 必須在最後)
ingress:
  - hostname: rank.example.com
    service: http://127.0.0.1:8080
  - service: http_status:404
```

```sh
sudo cloudflared tunnel route dns <tunnel> rank.example.com
sudo systemctl restart cloudflared
```

> Cloudflare 免費方案單次上傳 body 上限約 100MB；巨量 dump 走「來源連結抓取」（server 端出站，不走 tunnel，無此限制）。

日誌：`journalctl -u cmsrank -f`。

## Docker 部署

```sh
cp .env.example .env   # 改 JWT_SECRET / APP_SECRET_KEY / ADMIN_PASS / POSTGRES_PASSWORD
docker compose up -d --build
```

migrations 啟動時自動執行；第一個 admin 由 `ADMIN_USER` / `ADMIN_PASS` 在無任何 admin 時建立。

## 記分板來源

- **CMS**：base URL 指向 CMS Ranking 根目錄（結尾 `/`）。例如 `https://cms.example/ranking/`。
- **DOMjudge**：API base、contest id（短名如 `preliminary` 或數字 cid，dumper 自動解析）、API user / secret（HTTP Basic auth，公開場可留空）。需 contest 公開或 token 有存取權。

抓取為非同步，可在「任務」頁看 log。

## API 概覽

公開：`GET /api/scoreboards`、`GET /api/scoreboards/:slug`、`GET /api/scoreboards/:slug/scoreboard-data`（DOMjudge）、`GET /raw/:slug/*`（CMS 靜態檔）。

管理員（JWT cookie）：`/api/admin/*`（login、scoreboards CRUD、upload、sources CRUD、fetch、jobs）。