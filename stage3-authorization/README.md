# CTF ด่าน 3: Authorization

โจทย์ Take-Grant access matrix + การสลับบทบาท + MLS โค้ดบังคับสิทธิ์ถูกต้อง แต่ตารางนโยบายรั่ว ผู้เล่นได้ธงโดยใช้คำขอที่ได้รับอนุญาตทั้งหมด

> เอกสารนี้และผลของ `cmd/analyze` มีเฉลย อย่าส่งให้ผู้เล่น

## โครงสร้าง

| ที่ | หน้าที่ |
|---|---|
| `backend/policy` | กติกาล้วน ๆ และตัววิเคราะห์ (ไม่มี DB/HTTP) |
| `backend/authz` | GORM + API + `Register` |
| `backend/authz/content.go` | ข้อความเนื้อเรื่องในแฟ้ม แก้ที่นี่ |
| `backend/cmd` | `devserver`, `analyze`, `gensecret` |
| `web/src/stage3` | `Stage3Page` (React) |

## รัน

```powershell
cd backend; go run ./cmd/gensecret; cd ..   # นำค่าที่ได้ไปใส่ .env
Copy-Item .env.example .env                 # แล้วแก้ค่า
docker compose up --build -d
```

เว็บ http://127.0.0.1:5183 · API http://127.0.0.1:8083/api/stage3 · PostgreSQL 127.0.0.1:55433

`devserver` ไม่มีระบบล็อกอิน (สุ่มผู้เล่นใส่คุกกี้ และถือว่าผ่านด่าน 2 แล้ว) ใช้พัฒนาและสาธิตเท่านั้น ต้องตั้ง `STAGE3_DEV=1` จึงจะรัน

## ทดสอบ

```powershell
cd backend
go vet ./...
# integration test ต้องมี PostgreSQL (สร้าง schema ชั่วคราวแล้วลบเอง)
$pw = ((Get-Content ..\.env | Select-String '^POSTGRES_PASSWORD=').Line -split '=',2)[1]
$env:TEST_DATABASE_URL = "postgres://stage3:$pw@127.0.0.1:55433/stage3?sslmode=disable"
go test -count=1 -v ./...
```

ถ้าไม่ตั้ง `TEST_DATABASE_URL` integration test จะถูกข้าม (คำว่า `SKIPPED` เห็นเมื่อใช้ `-v` เท่านั้น ถ้าไม่ใส่ `-v` Go จะแสดงแค่ `ok`)

`-race` ต้องใช้ cgo/gcc ถ้าเครื่องไม่มี ให้รันใน container:

```powershell
docker run --rm -v "${PWD}:/src" -w /src --network cpectf-stage3_default `
  -e "TEST_DATABASE_URL=postgres://stage3:$pw@db:5432/stage3?sslmode=disable" `
  golang:1.26.4 go test -race -count=1 ./...
```

เว็บ: `cd web; npm ci; npm run build` (โหมดพัฒนา `npm run dev` โดยมี API ที่ 8083)

## วิเคราะห์นโยบาย

```powershell
cd backend; go run ./cmd/analyze
```

พิมพ์ทางแก้โจทย์ที่สั้นที่สุด (10 ก้าว) แล้วทดลองลบสิทธิ์ทีละข้อว่าธงยังรั่วไหม ทั้งแบบกฎสองลายเซ็นตรวจบทบาท และแบบตรวจตัวบุคคล

## สำหรับเพื่อนร่วมทีม: ติดตั้งลงเว็บรวม

**ผู้ทำด่าน 2 / ระบบกันข้ามด่าน ต้องส่งให้:** ฟังก์ชัน `Identify` ที่คืน `ID` ของผู้เล่น (คงที่ ไม่ซ้ำ ไม่เกิน 128 ไบต์ มาจาก session ฝั่งเซิร์ฟเวอร์เท่านั้น) และ `Stage2Passed` จากฐานข้อมูลฝั่งเซิร์ฟเวอร์ ไม่ใช่จากค่าที่ client ส่งมา ถ้าไม่ login ให้คืน error (ได้ 401) ถ้ายังไม่ผ่านด่าน 2 คืน `false` (ได้ 403 `STAGE_LOCKED`)

**Backend** (`go.mod` ของเว็บรวม)

```
require cpectf/stage3 v0.0.0
replace cpectf/stage3 => ../stage3-authorization/backend
```

```go
import "cpectf/stage3/authz"

err := authz.Register(router.Group("/api/stage3"), authz.Deps{
    DB:         db,                  // *gorm.DB (PostgreSQL)
    FlagSecret: []byte(os.Getenv("FLAG_SECRET")), // อย่างน้อย 32 ไบต์
    FlagPrefix: "CPECTF",
    Identify: func(c *gin.Context) (authz.Player, error) {
        u, err := currentUser(c)     // ของเว็บรวม
        if err != nil {
            return authz.Player{}, err
        }
        return authz.Player{ID: u.ID, Stage2Passed: u.Stage2Passed}, nil
    },
    OnComplete: func(ctx context.Context, playerID string) error {
        return scoreboard.Complete(ctx, playerID, 3)
    },
})
if err != nil {
    log.Fatal(err) // ห้ามละเลย: ถ้าผิดพลาดจะไม่มี route ถูกติดตั้ง
}
```

- `Register` สร้างตาราง `stage3_*` ให้เอง
- `OnComplete` ถูกเรียกเมื่อส่งธงถูกครั้งแรก ถ้าคืน error การผ่านด่านจะถูกย้อนกลับ ให้ส่งใหม่ได้ (ควรทำให้เรียกซ้ำได้อย่างปลอดภัย เผื่อ commit ล้มเหลว)
- คำขอ POST ต้องเป็น `Content-Type: application/json` การป้องกัน CSRF และ rate limit ของทั้งเว็บยังเป็นหน้าที่ของเว็บรวม
- เปลี่ยน `FLAG_SECRET` แล้วธงของทุกคนจะเปลี่ยน

**Frontend**

ต้องมีแพ็กเกจ `react`, `axios`, `motion`, `tailwindcss` (v4) แนะนำให้คัดลอกโฟลเดอร์ `web/src/stage3` ไปไว้ใน `src` ของเว็บรวม (import ข้ามโปรเจกต์ตรง ๆ จะหา `node_modules` ไม่เจอ)

```css
/* CSS หลักของเว็บรวม */
@import 'tailwindcss';
@import './stage3/theme.css';
```

```tsx
import { Stage3Page } from './stage3/Stage3Page'

<Stage3Page apiBase="/api/stage3" onComplete={() => goToFinishPage()} />
```

`apiBase` ควรเป็น origin เดียวกับเว็บ (หรือเว็บรวมต้องตั้ง CORS แบบมี credentials เอง)
