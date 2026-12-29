import { useId, type ReactNode } from 'react'

export const button =
  'min-h-11 cursor-pointer rounded-sm border border-s3-ink px-3 py-1.5 font-semibold ' +
  'hover:bg-s3-ink hover:text-s3-card disabled:cursor-not-allowed disabled:opacity-50'

export const field = 'min-h-11 w-full rounded-sm border border-s3-line bg-s3-card px-2 font-normal'

export function Panel({ title, children }: { title: string; children: ReactNode }) {
  const id = useId()
  return (
    <section aria-labelledby={id} className="min-w-0 rounded-sm border border-s3-line bg-s3-card p-4">
      <h2 id={id} className="mb-3 border-b-2 border-s3-ink pb-1 text-lg font-bold">
        {title}
      </h2>
      {children}
    </section>
  )
}

export function Stamp({ ok }: { ok: boolean }) {
  return (
    <span
      className={`inline-block shrink-0 rounded-sm border-2 px-2 text-sm font-bold ${
        ok ? 'border-s3-allow text-s3-allow' : 'border-s3-deny text-s3-deny'
      }`}
    >
      {ok ? 'อนุญาต' : 'ปฏิเสธ'}
    </span>
  )
}
