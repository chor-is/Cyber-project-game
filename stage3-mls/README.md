# ด่าน 3 (Authorization) ท่านอธิการเหมียว

backend ด้วย Go + Gin + GORM + PostgreSQL ไม่มีหน้าเว็บ หน้าที่คือตรวจสิทธิ์ฝั่ง server แล้วจึงปล่อยแฟลกและจบเกม

## กฎ

ผู้เล่นทุกคน: ระดับ 2 หมวด {อาหาร, นอน}

- อ่านแฟ้มได้เมื่อ ระดับแฟ้ม <= ระดับผู้เล่น และหมวดแฟ้มอยู่ในหมวดผู้เล่นทั้งหมด (ห้ามอ่านขึ้น)
- ส่งลงกล่องได้เมื่อ ระดับกล่อง >= ระดับผู้เล่น และกล่องมีหมวดของผู้เล่นครบ (ห้ามเขียนลง)
- ชนะเมื่อส่งคำตอบที่ถูกลงกล่องที่ส่งได้
- ตอบผิด 5 ครั้ง (ส่งผิดกล่องหรือคำตอบผิด) ล็อก 1 นาที

## ไฟล์

| ไฟล์ | หน้าที่ |
|---|---|
| `backend/stage3/policy.go` | ตารางสิทธิ์และกฎ (ที่เดียว) |
| `backend/stage3/stage3.go` | endpoint ต่าง ๆ และการปล่อยแฟลก |
| `backend/stage3/store.go` | ตารางในฐานข้อมูล |
| `backend/cmd/devserver` | server สำหรับลองบนเครื่องตัวเอง |
| `docs/` | เอกสารตารางสิทธิ์ |

## วิธีรัน

1. คัดลอก `.env.example` เป็น `.env` แล้วใส่ `POSTGRES_PASSWORD` และ `FLAG_SECRET` (สุ่มอย่างน้อย 32 ตัว) ห้าม commit `.env`
2. `docker compose up -d --build`
3. API อยู่ที่ `http://127.0.0.1:8084/api/stage3` ฐานข้อมูลอยู่ที่ `127.0.0.1:55434`
4. หยุด: `docker compose stop`

dev server ไม่มีล็อกอินจริง ใช้ header ปลอมแทน และรันได้เฉพาะเมื่อ `STAGE3_DEV=1` ห้ามใช้บน server จริง

```bash
curl -H "X-Dev-Player: me" -H "X-Dev-Stage2: 1" http://127.0.0.1:8084/api/stage3/state
curl -H "X-Dev-Player: me" -H "X-Dev-Stage2: 1" -H "Content-Type: application/json" \
     -d '{"box":"B1","answer":"test"}' http://127.0.0.1:8084/api/stage3/submit
```

## Endpoints

| Method | Path | ทำอะไร |
|---|---|---|
| GET | `/state` | สิทธิ์ของผู้เล่น รายการแฟ้มและกล่อง (ไม่มีเนื้อหา) |
| GET | `/files/:id` | อ่านแฟ้ม ไม่ผ่านกฎได้ 403 พร้อมรหัสเหตุผล |
| POST | `/submit` | `{"box":"B3","answer":"..."}` ผ่านแล้วได้แฟลกและจบเกม |
| GET | `/status` | จบหรือยัง เหลือกี่ครั้ง ต้องรอกี่วินาที (จบแล้วจะมีแฟลก) |

รหัสที่ตอบกลับ

| HTTP | code |
|---|---|
| 401 | `UNAUTHORIZED` |
| 403 | `STAGE_LOCKED` `READ_LEVEL_TOO_HIGH` `READ_MISSING_CATEGORY` `WRITE_LEVEL_TOO_LOW` `WRITE_MISSING_CATEGORY` `WRONG_ANSWER` |
| 429 | `LOCKED` (มี `retry_after_seconds`) |
| 400 / 404 / 415 | `INVALID_INPUT` / `NOT_FOUND` / ไม่ได้ส่งเป็น JSON (ไม่นับเป็นการตอบผิด) |

## ติดตั้งเข้าเว็บกลางของทีม

เว็บกลางต้องอยู่ใน Go module เดียวกัน (คัดลอกโฟลเดอร์ `stage3` ไปวาง แล้วแก้ import)

```go
err := stage3.Register(r.Group("/api/stage3"), stage3.Deps{
    DB:         db,                               // *gorm.DB ของเว็บกลาง
    FlagSecret: []byte(os.Getenv("FLAG_SECRET")), // อย่างน้อย 32 ไบต์
    FlagPrefix: "CPECTF",
    Identify: func(c *gin.Context) (string, bool) {
        // คืนรหัสผู้เล่นจาก session ของเว็บกลาง และผ่านด่าน 2 แล้วหรือยัง
        // ห้ามเชื่อค่าที่ client ส่งมาเอง
    },
    OnComplete: func(playerID string) { /* บันทึกว่าจบเกม */ },
})
```

- ฟังก์ชันจะสร้างตาราง `stage3_files`, `stage3_boxes`, `stage3_progress`, `stage3_audit` ให้เอง
- ถ้าเว็บกลางใช้ cookie ต้องป้องกัน CSRF ที่เว็บกลางด้วย
- `OnComplete` ถูกเรียกครั้งเดียวหลังบันทึกแล้ว ไม่มีการลองซ้ำถ้าฝั่งเว็บกลางทำงานพลาด ให้ตรวจจาก `/status` หรือตาราง `stage3_progress` ได้

## เทสต์

```bash
docker compose up -d db
docker compose exec db createdb -U stage3 stage3_test   # ครั้งแรกครั้งเดียว
cd backend
TEST_DATABASE_URL="postgres://stage3:<รหัสใน .env>@127.0.0.1:55434/stage3_test?sslmode=disable" go test -count=1 ./...
```

ถ้าไม่ตั้ง `TEST_DATABASE_URL` เทสต์ที่ใช้ฐานข้อมูลจะถูกข้าม
