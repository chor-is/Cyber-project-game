import { motion, useReducedMotion } from 'motion/react'
import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Actions } from './Actions'
import { classify, createApi, type Failure, type GameState, type LogEntry, type OpenedFile, type Outcome } from './api'
import { Matrix } from './Matrix'
import { button, field, Panel, Stamp } from './ui'

export type Stage3PageProps = {
  /** Where Register mounted the routes, for example "/api/stage3". */
  apiBase: string
  onComplete?: () => void
}

type Blocked = Extract<Failure, { kind: 'locked' | 'unauthorized' }>

export function Stage3Page({ apiBase, onComplete }: Stage3PageProps) {
  const api = useMemo(() => createApi(apiBase), [apiBase])
  const still = useReducedMotion()
  const [state, setState] = useState<GameState | null>(null)
  const [logs, setLogs] = useState<LogEntry[]>([])
  const [blocked, setBlocked] = useState<Blocked | null>(null)
  const [loadError, setLoadError] = useState('')
  const [result, setResult] = useState<(Outcome & { seq: number }) | null>(null)
  const [opened, setOpened] = useState<OpenedFile | null>(null)
  const [flag, setFlag] = useState('')
  const [busy, setBusy] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const seq = useRef(0)

  const report = useCallback((outcome: Outcome) => {
    seq.current += 1
    setResult({ ...outcome, seq: seq.current })
  }, [])

  const refresh = useCallback(async () => {
    try {
      setState(await api.state())
      setLogs(await api.logs())
      setLoadError('')
    } catch (error) {
      const failure = classify(error)
      if (failure.kind === 'locked' || failure.kind === 'unauthorized') setBlocked(failure)
      else setLoadError(failure.kind === 'denied' ? failure.outcome.reason : failure.reason)
    }
  }, [api])

  useEffect(() => {
    void refresh()
  }, [refresh])

  // Runs one request, shows its outcome and reloads what the server says now.
  const act = useCallback(
    async (request: () => Promise<Outcome>) => {
      setBusy(true)
      try {
        report(await request())
      } catch (error) {
        const failure = classify(error)
        if (failure.kind === 'locked' || failure.kind === 'unauthorized') setBlocked(failure)
        else if (failure.kind === 'denied') report(failure.outcome)
        else report({ ok: false, code: 'ERROR', reason: failure.reason })
      }
      await refresh()
      setBusy(false)
    },
    [refresh, report],
  )

  const post = (path: string, body: object, after?: () => void) =>
    act(async () => {
      const data = await api.post(path, body)
      after?.()
      return { ok: true, ...data }
    })

  const open = (id: string) =>
    act(async () => {
      setOpened(null)
      const file = await api.file(id)
      setOpened(file)
      return { ok: true, code: file.code, reason: file.reason }
    })

  const submitFlag = (event: FormEvent) => {
    event.preventDefault()
    void post('/flag', { flag: flag.trim() }, () => onComplete?.())
  }

  if (blocked) {
    return (
      <Shell>
        <Panel title={blocked.kind === 'locked' ? 'ด่านยังถูกล็อก' : 'ยังไม่ได้เข้าสู่ระบบ'}>
          <p role="alert" className="text-s3-deny">
            {blocked.reason}
          </p>
        </Panel>
      </Shell>
    )
  }

  if (!state) {
    return (
      <Shell>
        {loadError ? (
          <Panel title="โหลดข้อมูลไม่สำเร็จ">
            <p role="alert" className="mb-3 text-s3-deny">
              {loadError}
            </p>
            <button type="button" className={button} onClick={() => void refresh()}>
              ลองอีกครั้ง
            </button>
          </Panel>
        ) : (
          <p role="status">กำลังเปิดสมุดทะเบียน...</p>
        )}
      </Shell>
    )
  }

  return (
    <Shell>
      {state.completed && (
        <p className="rounded-sm border-2 border-s3-allow bg-s3-card p-3 font-bold text-s3-allow">
          ผ่านด่านที่ 3 แล้ว ระบบบันทึกผลเรียบร้อย คุณยังเล่นซ้ำได้ด้วยปุ่มเริ่มใหม่
        </p>
      )}
      {loadError && (
        <p role="alert" className="rounded-sm border border-s3-deny p-3 text-s3-deny">
          ข้อมูลบนหน้าจออาจไม่เป็นปัจจุบัน: {loadError}
        </p>
      )}

      <Panel title="บัตรประจำตัว">
        <p className="mb-2">
          ระดับความไว้วางใจของคุณ: <strong>{state.clearanceLabel}</strong> (ระดับ {state.clearance}) · บทบาทที่ใช้งาน:{' '}
          <strong>{state.activeRole}</strong>
        </p>
        <div role="group" aria-label="เลือกบทบาทที่ใช้งาน" className="flex flex-wrap gap-2">
          {state.roles.map((role) => {
            const current = role === state.activeRole
            return (
              <button
                key={role}
                type="button"
                aria-pressed={current}
                disabled={busy}
                onClick={() => void post('/role', { role })}
                className={`${button} ${current ? 'bg-s3-ink text-s3-card' : ''}`}
              >
                {role}
                {!state.assignedRoles.includes(role) && <span className="block text-xs font-normal">ไม่ได้รับมอบหมาย</span>}
              </button>
            )
          })}
        </div>
      </Panel>

      {/* Stays on screen so the latest decision is visible wherever you clicked. */}
      <div role="status" aria-live="polite" className="sticky top-0 z-20">
        {result && (
          <motion.div
            key={result.seq}
            initial={still ? false : { opacity: 0, y: -6 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.2 }}
            className={`flex flex-wrap items-center gap-2 rounded-sm border-2 bg-s3-card p-3 ${
              result.ok ? 'border-s3-allow' : 'border-s3-deny'
            }`}
          >
            <Stamp ok={result.ok} />
            <code className="text-sm font-bold">{result.code}</code>
            <span className="min-w-0 break-words">{result.reason}</span>
          </motion.div>
        )}
      </div>

      <Panel title="ตารางสิทธิ์">
        <Matrix state={state} />
      </Panel>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <Panel title="แฟ้มเอกสาร">
          <ul className="divide-y divide-s3-line">
            {state.files.map((file) => (
              <li key={file.id} className="flex items-center gap-3 py-2">
                <span className="min-w-0 grow">
                  <span className="block font-semibold break-words">
                    {file.id} · {file.name}
                  </span>
                  <motion.span
                    key={file.level}
                    initial={still ? false : { opacity: 0.2 }}
                    animate={{ opacity: 1 }}
                    transition={{ duration: 0.4 }}
                    className="text-sm text-s3-muted"
                  >
                    ระดับ {file.level} {file.label}
                  </motion.span>
                </span>
                <button
                  type="button"
                  className={button}
                  disabled={busy}
                  aria-label={`เปิด ${file.name}`}
                  onClick={() => void open(file.id)}
                >
                  เปิด
                </button>
              </li>
            ))}
          </ul>
        </Panel>

        <Panel title="เอกสารที่เปิดอยู่">
          {opened ? (
            <article>
              <h3 className="mb-2 font-bold">{opened.name}</h3>
              <p className="break-words whitespace-pre-wrap">{opened.content}</p>
              {opened.flag && (
                <div className="mt-3 rounded-sm border-2 border-s3-ink p-3">
                  <code className="block break-all select-all">{opened.flag}</code>
                  <button type="button" className={`${button} mt-2`} onClick={() => setFlag(opened.flag ?? '')}>
                    ใส่ในช่องส่งธง
                  </button>
                </div>
              )}
            </article>
          ) : (
            <p className="text-s3-muted">ยังไม่ได้เปิดแฟ้ม กดปุ่มเปิดที่รายการแฟ้ม</p>
          )}
        </Panel>

        <Panel title="แบบคำขอ">
          <Actions state={state} busy={busy} send={(path, body) => void post(path, body)} />
        </Panel>

        <div className="min-w-0 space-y-4">
          <Panel title="ส่งธง">
            <form onSubmit={submitFlag} className="flex flex-wrap items-end gap-2">
              <label className="min-w-0 grow text-sm font-semibold">
                ธงของคุณ
                <input className={field} value={flag} maxLength={200} autoComplete="off" spellCheck={false} onChange={(e) => setFlag(e.target.value)} />
              </label>
              <button type="submit" className={button} disabled={busy || !flag.trim()}>
                ส่ง
              </button>
            </form>
          </Panel>

          <Panel title="เริ่มใหม่">
            <p className="mb-2 text-sm text-s3-muted">คืนตารางสิทธิ์ ระดับแฟ้ม และบทบาทเป็นค่าเริ่มต้น สมุดบันทึกไม่ถูกลบ</p>
            {confirming ? (
              <div role="group" aria-label="ยืนยันการเริ่มใหม่" className="flex flex-wrap gap-2">
                <button
                  type="button"
                  className={`${button} border-s3-deny text-s3-deny`}
                  disabled={busy}
                  onClick={() => {
                    setConfirming(false)
                    void post('/reset', {}, () => {
                      setOpened(null)
                      setFlag('')
                    })
                  }}
                >
                  ยืนยันเริ่มใหม่
                </button>
                <button type="button" className={button} autoFocus onClick={() => setConfirming(false)}>
                  ยกเลิก
                </button>
              </div>
            ) : (
              <button type="button" className={button} onClick={() => setConfirming(true)}>
                เริ่มใหม่
              </button>
            )}
          </Panel>
        </div>
      </div>

      <Panel title="สมุดบันทึก (50 รายการล่าสุด)">
        {logs.length === 0 ? (
          <p className="text-s3-muted">ยังไม่มีรายการ</p>
        ) : (
          <ol className="max-h-80 divide-y divide-s3-line overflow-y-auto text-sm" tabIndex={0} aria-label="รายการบันทึก">
            {logs.map((entry) => (
              <li key={entry.id} className="flex flex-wrap items-center gap-2 py-1.5">
                <Stamp ok={entry.allowed} />
                <time dateTime={entry.at} className="text-s3-muted">
                  {new Date(entry.at).toLocaleTimeString('th-TH')}
                </time>
                <span className="min-w-0 break-all">
                  [{entry.role}] {entry.action} {entry.detail}
                </span>
                <code>{entry.rule}</code>
              </li>
            ))}
          </ol>
        )}
      </Panel>
    </Shell>
  )
}

function Shell({ children }: { children: ReactNode }) {
  return (
    <div className="s3-root min-h-screen bg-s3-paper font-s3 text-s3-ink">
      <main className="mx-auto max-w-5xl space-y-4 p-3 sm:p-6">
        <header className="border-b-4 border-double border-s3-ink pb-2">
          <p className="text-sm text-s3-muted">ด่านที่ 3 · Authorization</p>
          <h1 className="text-2xl font-bold">สำนักทะเบียนแฟ้มลับ</h1>
        </header>
        {children}
      </main>
    </div>
  )
}
