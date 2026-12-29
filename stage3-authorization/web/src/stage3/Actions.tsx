import { useState, type FormEvent } from 'react'
import type { GameState } from './api'
import { button, field } from './ui'

const rights = [
  { value: 'r', label: 'r (อ่าน)' },
  { value: 'd', label: 'd (ลดระดับ)' },
  { value: 't', label: 't (หยิบ)' },
  { value: 'g', label: 'g (มอบ)' },
]

type Option = { value: string; label: string }

function Select(props: { label: string; value: string; options: Option[]; onChange: (v: string) => void }) {
  return (
    <label className="block min-w-0 text-sm font-semibold">
      {props.label}
      <select className={field} value={props.value} onChange={(e) => props.onChange(e.target.value)}>
        <option value="">เลือก...</option>
        {props.options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    </label>
  )
}

type Props = { state: GameState; busy: boolean; send: (path: string, body: object) => void }

// Every role, right and object is always offered. Nothing is filtered by what
// would succeed: finding that out is the puzzle.
function TransferForm({ state, busy, send, kind }: Props & { kind: 'take' | 'grant' }) {
  const [role, setRole] = useState('')
  const [right, setRight] = useState('')
  const [object, setObject] = useState('')
  const roles = state.roles.map((r) => ({ value: r, label: r }))
  const objects = [...state.files.map((f) => ({ value: f.id, label: `${f.id} ${f.name}` })), ...roles]
  const take = kind === 'take'

  const submit = (event: FormEvent) => {
    event.preventDefault()
    send(`/${kind}`, { [take ? 'from' : 'to']: role, right, object })
  }

  return (
    <form onSubmit={submit} className="border-b border-s3-line pb-4">
      <fieldset>
        <legend className="mb-1 font-bold">{take ? 'take: หยิบสิทธิ์จากบทบาทอื่น' : 'grant: มอบสิทธิ์ให้บทบาทอื่น'}</legend>
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
          <Select label={take ? 'จากบทบาท' : 'ให้บทบาท'} value={role} options={roles} onChange={setRole} />
          <Select label="สิทธิ์" value={right} options={rights} onChange={setRight} />
          <Select label="บนเป้าหมาย" value={object} options={objects} onChange={setObject} />
        </div>
        <button type="submit" className={`${button} mt-2`} disabled={busy || !role || !right || !object}>
          {take ? 'หยิบสิทธิ์' : 'มอบสิทธิ์'}
        </button>
      </fieldset>
    </form>
  )
}

export function Actions(props: Props) {
  const [file, setFile] = useState('')
  return (
    <div className="space-y-4">
      <TransferForm {...props} kind="take" />
      <TransferForm {...props} kind="grant" />
      <form
        onSubmit={(e) => {
          e.preventDefault()
          props.send('/declassify', { file })
        }}
      >
        <fieldset>
          <legend className="mb-1 font-bold">declassify: ลดระดับแฟ้มหนึ่งขั้น</legend>
          <div className="flex flex-wrap items-end gap-2">
            <div className="min-w-0 grow">
              <Select
                label="แฟ้ม"
                value={file}
                options={props.state.files.map((f) => ({ value: f.id, label: `${f.id} ${f.name}` }))}
                onChange={setFile}
              />
            </div>
            <button type="submit" className={button} disabled={props.busy || !file}>
              ลดระดับ
            </button>
          </div>
        </fieldset>
      </form>
    </div>
  )
}
