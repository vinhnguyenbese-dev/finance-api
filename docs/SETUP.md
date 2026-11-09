# Setup môi trường dev trên máy mới (Windows 11)

Checklist dựng lại môi trường `finance-api` trên một máy Windows 11 khác. Làm theo thứ tự; mỗi bước có lệnh kiểm tra **Xong khi**.

Cần: quyền Administrator, Internet, khoảng 1 giờ (Docker Desktop tải ~600MB) và **1 lần khởi động lại máy**.

| Công cụ | Version trên máy gốc | Ghi chú |
|---|---|---|
| Go | 1.27.1 | Phải ≥ version trong `go.mod` |
| Git | bản mới nhất | |
| VS Code + extension `golang.go` | | kèm `gopls` |
| WSL2 | 3.0.3 | Windows 11 Home không có Hyper-V → Docker **bắt buộc** chạy trên WSL2 |
| Docker Desktop | 4.98.0 (Engine 29.9.2, Compose v5.6.1) | |

---

## 1. Cài phần mềm bằng script

Mở **PowerShell (Administrator)**, chạy:

```powershell
Set-ExecutionPolicy -Scope Process Bypass -Force
irm https://raw.githubusercontent.com/vinhnguyenbese-dev/finance-api/main/scripts/setup-windows.ps1 -OutFile $env:TEMP\setup-windows.ps1
& $env:TEMP\setup-windows.ps1
```

> Repo đang **Private** nên link raw ở trên sẽ báo 404. Khi đó: mở file `scripts/setup-windows.ps1` trên GitHub (đã đăng nhập), bấm **Download raw file**, rồi chạy `& "$HOME\Downloads\setup-windows.ps1"`.

Script dùng `winget`, cài **Git, Go, VS Code, Docker Desktop** nếu chưa có (cái nào có rồi thì bỏ qua), cài extension `golang.go` và `gopls`, rồi in trạng thái từng bước. Script **không** cài WSL và **không** đăng nhập GitHub — hai việc đó bạn làm tay ở bước 2 và 4.

Khi winget hỏi đồng ý điều khoản của package, bạn tự đọc và gõ `Y`.

**Xong khi:** script in `[OK]` cho Git, Go, VS Code, Docker Desktop.

## 2. Cài WSL2 (cần restart)

Vẫn trong PowerShell (Administrator):

```powershell
wsl --install
```

Chạy xong → **khởi động lại máy**.

**Xong khi:** sau restart, `wsl --status` không báo lỗi.

## 3. Mở Docker Desktop lần đầu

1. Mở **Docker Desktop** từ Start menu.
2. Tự đọc và Accept *Docker Subscription Service Agreement* (dùng cá nhân miễn phí). Bước đăng nhập Docker Hub có thể Skip.
3. Chờ biểu tượng cá voi báo **Engine running**.

Mở **terminal mới** (terminal mở trước khi cài sẽ không thấy lệnh `docker`), chạy:

```powershell
docker version
docker compose version
docker run --rm hello-world
```

**Xong khi:** `docker version` có cả **Client** và **Server**, `hello-world` in ra *Hello from Docker!*.

## 4. Clone repo đúng tài khoản GitHub

Repo là **Private** của tài khoản `vinhnguyenbese-dev`. Luôn gắn username vào URL để Git Credential Manager không dùng nhầm tài khoản khác đã lưu trên máy:

```powershell
git clone https://vinhnguyenbese-dev@github.com/vinhnguyenbese-dev/finance-api.git D:\finance-api
cd D:\finance-api
```

Cửa sổ **Git Credential Manager** sẽ bật lên (có thể nằm sau cửa sổ khác — xem taskbar) → **Sign in with your browser** → đăng nhập bằng **vinhnguyenbese-dev**.

Đặt email commit cho riêng repo này (để commit được tính vào contribution graph):

```powershell
git config user.email "vinhnguyenbe.se@gmail.com"
git config user.name "VinhNguyen"
```

**Xong khi:** `git log --oneline -1` in ra commit mới nhất, `git config user.email` in ra `vinhnguyenbe.se@gmail.com`.

## 5. Tải dependency và build

```powershell
go mod download
go build ./...
go vet ./...
```

**Xong khi:** cả 3 lệnh chạy không báo lỗi. (Khi chưa có package nào chứa code, `go build ./...` có thể in `no packages to build` / `matched no packages` — vẫn là OK.)

## 6. Mở bằng VS Code

```powershell
code D:\finance-api
```

Nếu VS Code hiện thông báo *Install Go tools* → **Install All**.

**Xong khi:** mở một file `.go`, hover vào một hàm thấy tooltip, lưu file thì tự format.

---

## Lỗi đã gặp & cách sửa

| Lỗi | Nguyên nhân | Cách sửa |
|---|---|---|
| `fatal: detected dubious ownership in repository at 'D:/finance-api'` | Ổ D: là exFAT/FAT32, không lưu owner của file | `git config --global --add safe.directory D:/finance-api` (script đã kiểm tra filesystem và in lệnh này nếu cần) |
| `remote: Repository not found` khi push/clone | Windows Credential Manager đang lưu tài khoản GitHub **khác**, tài khoản đó không thấy repo private | Dùng URL có `vinhnguyenbese-dev@` như bước 4. Với repo đã clone: `git remote set-url origin https://vinhnguyenbese-dev@github.com/vinhnguyenbese-dev/finance-api.git` |
| `Cannot prompt because user interactivity has been disabled` | Chạy `git push` từ shell không tương tác (ví dụ shell của AI agent) | Chạy `git push` trong terminal bình thường để cửa sổ đăng nhập bật lên |
| `docker` / `docker-credential-desktop` not found | Terminal hoặc VS Code mở **trước** khi cài Docker, còn PATH cũ | Đóng hết terminal/VS Code, mở lại |
| Docker Desktop báo cần WSL / không start được Engine | Chưa cài WSL2 hoặc chưa restart sau `wsl --install` | Làm lại bước 2 và **restart** |
| `warning: LF will be replaced by CRLF` | Windows mặc định CRLF | Repo đã có `.gitattributes` (`eol=lf`), không cần làm gì |
| Gin hiện `// indirect` trong `go.mod` | Chưa có file `.go` nào import Gin | Bình thường; chạy `go mod tidy` sau khi viết code dùng Gin |

## Ghi chú

- Thư mục bài tập `learn/` không nằm trên GitHub (bỏ qua bằng `.git/info/exclude`, chỉ có tác dụng ở máy gốc). Nếu sau này tạo `learn/` ở máy này, thêm dòng `learn/` vào `.git/info/exclude` để không commit nhầm.
- Không copy file `.env` hay sao kê ngân hàng thật qua GitHub. Nếu cần `.env` ở máy mới, tạo lại từ `.env.example`.
