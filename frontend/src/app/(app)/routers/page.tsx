'use client'

import { useEffect, useMemo, useState, type FormEvent } from 'react'
import PageHeader from '@/components/PageHeader'
import StatusBadge from '@/components/StatusBadge'
import { SkeletonTable } from '@/components/Skeleton'
import EmptyState from '@/components/EmptyState'
import { api } from '@/lib/api'
import { formatDateTime, relativeTime } from '@/lib/utils'
import type { Router } from '@/lib/types'

interface RoutersResp { routers: Router[] }
interface OnboardResp { router: Router; script: string }
interface SessionsResp { count: number; sessions?: string[]; error?: string }

type StatusFilter = 'ALL' | 'ONLINE' | 'OFFLINE'

export default function RoutersPage() {
  const [routers, setRouters] = useState<Router[]>([])
  const [loading, setLoading] = useState(true)
  const [sessions, setSessions] = useState<Record<number, number>>({})
  const [query, setQuery] = useState('')
  const [status, setStatus] = useState<StatusFilter>('ALL')
  const [menuId, setMenuId] = useState<number | null>(null)
  const [testing, setTesting] = useState<number | null>(null)

  const [addOpen, setAddOpen] = useState(false)
  const [form, setForm] = useState({ name: '', location: '' })
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [onboard, setOnboard] = useState<OnboardResp | null>(null)
  const [copied, setCopied] = useState(false)

  const load = () => {
    setLoading(true)
    api.get<RoutersResp>('/api/v1/routers', { query: { page_size: 100 } })
      .then((r) => setRouters(r.routers))
      .catch(() => {})
      .finally(() => setLoading(false))
  }

  useEffect(() => { load() }, [])

  // Session counts need a device connection, so load them after the table renders.
  useEffect(() => {
    if (loading) return
    const online = routers.filter((r) => r.status === 'ONLINE')
    if (online.length === 0) {
      setSessions({})
      return
    }
    let cancelled = false
    Promise.allSettled(
      online.map(async (r) => {
        const res = await api.get<SessionsResp>(`/api/v1/routers/${r.id}/sessions`)
        return [r.id, res?.count ?? 0] as const
      })
    ).then((items) => {
      if (cancelled) return
      const next: Record<number, number> = {}
      items.forEach((item) => {
        if (item.status === 'fulfilled') next[item.value[0]] = item.value[1]
      })
      setSessions(next)
    })
    return () => { cancelled = true }
  }, [loading, routers])

  const online = routers.filter((r) => r.status === 'ONLINE').length
  const offline = routers.filter((r) => r.status === 'OFFLINE').length
  const totalSessions = Object.values(sessions).reduce((sum, n) => sum + n, 0)

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    return routers.filter((r) => {
      if (status !== 'ALL' && r.status !== status) return false
      if (!q) return true
      return `${r.name} ${r.host} ${r.location}`.toLowerCase().includes(q)
    })
  }, [routers, query, status])

  const filterButton = (value: StatusFilter, label: string) => (
    <button
      key={value}
      onClick={() => setStatus(value)}
      className={`px-3 py-1.5 rounded-md text-xs font-medium border transition ${
        status === value
          ? 'bg-[var(--accent-soft)] text-[var(--accent)] border-[var(--accent)]/30'
          : 'bg-[var(--bg-elev)] text-[var(--text-dim)] border-[var(--border)] hover:text-[var(--text)]'
      }`}
    >{label}</button>
  )

  async function submitOnboard(e: FormEvent) {
    e.preventDefault()
    setError(null)
    setSaving(true)
    try {
      const res = await api.post<OnboardResp>('/api/v1/routers/onboard', {
        name: form.name.trim(),
        location: form.location.trim(),
      })
      setOnboard(res)
      setAddOpen(false)
      setForm({ name: '', location: '' })
      load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not create the router script')
    } finally {
      setSaving(false)
    }
  }

  async function copyScript() {
    if (!onboard) return
    try {
      await navigator.clipboard.writeText(onboard.script)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      setError('Copy failed. Select the script and copy it by hand.')
    }
  }

  async function test(id: number) {
    setTesting(id)
    try {
      await api.post(`/api/v1/routers/${id}/test`)
    } catch {
      // The table reload shows the new status.
    } finally {
      setTesting(null)
      load()
    }
  }

  async function remove(router: Router) {
    if (!window.confirm(`Delete ${router.name}?`)) return
    try {
      await api.delete(`/api/v1/routers/${router.id}`)
      setRouters((current) => current.filter((item) => item.id !== router.id))
    } catch (err) {
      window.alert(err instanceof Error ? err.message : 'Delete failed')
    }
  }

  return (
    <div>
      <PageHeader
        title="NAS & routers"
        subtitle="Link a router, paste the script, go live with PPPoE or Hotspot."
        actions={
          <button className="btn btn-primary btn-sm" onClick={() => { setError(null); setAddOpen(true) }}>
            + Add router
          </button>
        }
      />

      <div className="grid grid-cols-2 lg:grid-cols-4 gap-4 mb-4">
        <div className="card p-4">
          <div className="text-[10px] uppercase tracking-wider text-[var(--text-mute)]">Registered NAS</div>
          <div className="mt-1 text-2xl font-semibold">{routers.length}</div>
          <div className="text-[11px] text-[var(--text-dim)]">devices</div>
        </div>
        <div className="card p-4">
          <div className="text-[10px] uppercase tracking-wider text-[var(--text-mute)]">Online</div>
          <div className="mt-1 text-2xl font-semibold text-[var(--success)]">{online}</div>
          <div className="text-[11px] text-[var(--text-dim)]">reporting now</div>
        </div>
        <div className="card p-4">
          <div className="text-[10px] uppercase tracking-wider text-[var(--text-mute)]">Offline</div>
          <div className="mt-1 text-2xl font-semibold text-[var(--danger)]">{offline}</div>
          <div className="text-[11px] text-[var(--text-dim)]">not reachable</div>
        </div>
        <div className="card p-4">
          <div className="text-[10px] uppercase tracking-wider text-[var(--text-mute)]">Live sessions</div>
          <div className="mt-1 text-2xl font-semibold text-[var(--info)]">{totalSessions}</div>
          <div className="text-[11px] text-[var(--text-dim)]">currently open</div>
        </div>
      </div>

      <div className="mb-4 flex flex-col sm:flex-row sm:items-center gap-2">
        <input
          className="input sm:max-w-xs text-sm"
          placeholder="Filter by name, IP or location…"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
        />
        <div className="flex items-center gap-1.5">
          {filterButton('ALL', 'All')}
          {filterButton('ONLINE', 'Online')}
          {filterButton('OFFLINE', 'Offline')}
        </div>
      </div>

      {loading ? (
        <SkeletonTable rows={5} />
      ) : filtered.length === 0 ? (
        <EmptyState
          icon={
            <svg className="w-6 h-6 text-[var(--text-mute)]" fill="none" stroke="currentColor" viewBox="0 0 24 24" strokeWidth={1.6}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M8.111 16.404a5.5 5.5 0 017.778 0M12 20h.01M2 8.82a15 15 0 0120 0M5 12.859a10 10 0 0114 0" />
            </svg>
          }
          title={routers.length === 0 ? 'No routers registered' : 'No routers match the filter'}
          description={routers.length === 0 ? 'Add a router to generate its onboarding script.' : 'Change the filter or search text.'}
          action={routers.length === 0 ? <button className="btn btn-primary btn-sm" onClick={() => setAddOpen(true)}>+ Add router</button> : undefined}
        />
      ) : (
        <div className="card overflow-hidden">
          <div className="overflow-x-auto">
            <table className="table">
              <thead>
                <tr>
                  <th>Router</th>
                  <th>Status</th>
                  <th>Sessions</th>
                  <th>Winbox</th>
                  <th>Web</th>
                  <th>Last online</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {filtered.map((r) => (
                  <tr key={r.id}>
                    <td>
                      <div className="font-medium">{r.name}</div>
                      <div className="text-[11px] text-[var(--text-mute)]">
                        {r.host || 'waiting for script'}{r.location ? ` · ${r.location}` : ''}
                      </div>
                    </td>
                    <td><StatusBadge status={r.status} /></td>
                    <td className="text-[var(--text-dim)]">
                      {r.status === 'ONLINE' ? (r.id in sessions ? sessions[r.id] : '…') : '—'}
                    </td>
                    <td className="font-mono text-xs text-[var(--text-dim)]">:8291</td>
                    <td>
                      {r.host ? (
                        <a
                          href={`http://${r.host}`}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="text-xs text-[var(--accent)] hover:underline"
                        >
                          Open ↗
                        </a>
                      ) : (
                        <span className="text-xs text-[var(--text-mute)]">—</span>
                      )}
                    </td>
                    <td>
                      <div className="text-sm">{r.last_online_at ? relativeTime(r.last_online_at) : '—'}</div>
                      <div className="text-[11px] text-[var(--text-mute)]">{formatDateTime(r.last_online_at)}</div>
                    </td>
                    <td className="text-right">
                      <div className="relative inline-block">
                        <button
                          onClick={() => setMenuId(menuId === r.id ? null : r.id)}
                          className="btn btn-ghost btn-sm px-2"
                          aria-label={`Actions for ${r.name}`}
                        >
                          <svg className="w-4 h-4" fill="currentColor" viewBox="0 0 24 24">
                            <circle cx="5" cy="12" r="1.6" />
                            <circle cx="12" cy="12" r="1.6" />
                            <circle cx="19" cy="12" r="1.6" />
                          </svg>
                        </button>
                        {menuId === r.id && (
                          <>
                            <div className="fixed inset-0 z-30" onClick={() => setMenuId(null)} />
                            <div className="absolute right-0 z-40 mt-1 w-44 rounded-lg border border-[var(--border)] bg-[var(--bg-elev)] shadow-2xl py-1 text-left">
                              <button
                                className="w-full px-3 py-2 text-xs hover:bg-white/5"
                                disabled={testing === r.id}
                                onClick={() => { setMenuId(null); test(r.id) }}
                              >
                                {testing === r.id ? 'Testing…' : 'Test connection'}
                              </button>
                              <button
                                className="w-full px-3 py-2 text-xs hover:bg-white/5"
                                onClick={() => {
                                  setMenuId(null)
                                  if (r.host) navigator.clipboard.writeText(r.host).catch(() => {})
                                }}
                              >
                                Copy IP address
                              </button>
                              <button
                                className="w-full px-3 py-2 text-xs text-[var(--danger)] hover:bg-white/5"
                                onClick={() => { setMenuId(null); remove(r) }}
                              >
                                Delete router
                              </button>
                            </div>
                          </>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="px-4 py-3 border-t border-[var(--border)] text-xs text-[var(--text-mute)] flex justify-between">
            <span>{filtered.length} of {routers.length} routers</span>
            <span>{online} online · {offline} offline</span>
          </div>
        </div>
      )}

      {/* Add router modal */}
      {addOpen && (
        <div className="fixed inset-0 z-50 grid place-items-center p-4">
          <div className="fixed inset-0 bg-black/60 backdrop-blur-sm" onClick={() => setAddOpen(false)} />
          <form onSubmit={submitOnboard} className="relative card w-full max-w-md p-6 space-y-4 animate-fade-in">
            <div>
              <h2 className="text-lg font-semibold">Add router</h2>
              <p className="text-xs text-[var(--text-dim)] mt-1">
                Name the router. We will generate a script to paste into the MikroTik terminal.
              </p>
            </div>
            {error && <div className="alert alert-error text-xs">{error}</div>}
            <div>
              <label className="label">Router name</label>
              <input
                className="input"
                required
                value={form.name}
                onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                placeholder="afritechn"
              />
            </div>
            <div>
              <label className="label">Location (optional)</label>
              <input
                className="input"
                value={form.location}
                onChange={(e) => setForm((f) => ({ ...f, location: e.target.value }))}
                placeholder="Kona"
              />
            </div>
            <div className="flex items-center gap-2 pt-1">
              <button type="submit" className="btn btn-primary" disabled={saving}>
                {saving ? 'Generating…' : 'Generate script'}
              </button>
              <button type="button" className="btn btn-secondary" onClick={() => setAddOpen(false)}>Cancel</button>
            </div>
          </form>
        </div>
      )}

      {/* Onboarding script modal */}
      {onboard && (
        <div className="fixed inset-0 z-50 grid place-items-center p-4">
          <div className="fixed inset-0 bg-black/60 backdrop-blur-sm" onClick={() => setOnboard(null)} />
          <div className="relative card w-full max-w-2xl p-6 space-y-4 animate-fade-in">
            <div>
              <h2 className="text-lg font-semibold">Connect {onboard.router.name}</h2>
              <p className="text-xs text-[var(--text-dim)] mt-1">
                Paste this script into the MikroTik terminal (Winbox → New Terminal, or SSH). The router will link automatically.
              </p>
            </div>
            {error && <div className="alert alert-error text-xs">{error}</div>}
            <textarea
              readOnly
              value={onboard.script}
              rows={9}
              className="input font-mono text-[11px] leading-relaxed"
              onFocus={(e) => e.currentTarget.select()}
            />
            <div className="flex flex-wrap items-center gap-2">
              <button className="btn btn-primary btn-sm" onClick={copyScript}>
                {copied ? 'Copied' : 'Copy script'}
              </button>
              <button className="btn btn-secondary btn-sm" onClick={() => setOnboard(null)}>Close</button>
              <span className="text-[11px] text-[var(--text-mute)]">
                The router shows as online after it calls the dashboard.
              </span>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
