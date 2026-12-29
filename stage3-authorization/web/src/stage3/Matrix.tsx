import { motion, useReducedMotion } from 'motion/react'
import type { GameState } from './api'

export function Matrix({ state }: { state: GameState }) {
  const still = useReducedMotion()
  const columns = [...state.files.map((f) => ({ id: f.id, hint: f.name })), ...state.roles.map((r) => ({ id: r, hint: 'บทบาท' }))]
  const edge = 'border border-s3-line px-2 py-2'

  return (
    <>
      <p className="mb-2 text-sm text-s3-muted">
        แถวคือบทบาทผู้ถือสิทธิ์ คอลัมน์คือเป้าหมาย · r อ่าน · d ลดระดับ · t หยิบ · g มอบ ·{' '}
        <span className="rounded-sm border border-dashed border-s3-allow px-1 font-bold text-s3-allow">+r</span> คือสิทธิ์ที่ได้มาใหม่
      </p>
      <div className="relative max-w-full overflow-x-auto" tabIndex={0} role="region" aria-label="ตารางสิทธิ์ เลื่อนซ้ายขวาได้">
        <table className="w-full border-collapse text-center text-sm">
          <caption className="sr-only">ตารางสิทธิ์การเข้าถึงปัจจุบัน</caption>
          <thead>
            <tr>
              <th scope="col" className={`${edge} sticky left-0 z-10 bg-s3-paper text-left`}>
                บทบาท
              </th>
              {columns.map((c) => (
                <th key={c.id} scope="col" className={`${edge} bg-s3-paper`}>
                  {c.id}
                  <span className="block text-xs font-normal whitespace-nowrap text-s3-muted">{c.hint}</span>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {state.roles.map((role) => (
              <tr key={role}>
                <th scope="row" className={`${edge} sticky left-0 z-10 bg-s3-card text-left whitespace-nowrap`}>
                  {role}
                  {role === state.activeRole && <span className="block text-xs font-normal">(ใช้งานอยู่)</span>}
                </th>
                {columns.map((c) => {
                  const cells = (state.matrix[role] ?? []).filter((x) => x.object === c.id)
                  return (
                    <td key={c.id} className={edge}>
                      {cells.length === 0 ? (
                        <span className="text-s3-muted" aria-label="ไม่มีสิทธิ์">
                          ·
                        </span>
                      ) : (
                        <span className="flex justify-center gap-1">
                          {cells.map((x) =>
                            x.gained ? (
                              <motion.span
                                key={x.right}
                                initial={still ? false : { scale: 1.6, opacity: 0 }}
                                animate={{ scale: 1, opacity: 1 }}
                                transition={{ duration: 0.35 }}
                                className="rounded-sm border border-dashed border-s3-allow px-1 font-bold text-s3-allow"
                              >
                                +{x.right}
                                <span className="sr-only"> ได้มาใหม่</span>
                              </motion.span>
                            ) : (
                              <span key={x.right} className="px-1 font-semibold">
                                {x.right}
                              </span>
                            ),
                          )}
                        </span>
                      )}
                    </td>
                  )
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  )
}
