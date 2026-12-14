'use client'

import { useEffect, useState } from 'react'
import Link from 'next/link'
import StatusBadge from '@/components/StatusBadge'
import { SkeletonTable } from '@/components/Skeleton'
import { useAuth } from '@/lib/auth-context'
import { api } from '@/lib/api'
import { formatCurrency, formatDate, relativeTime } from '@/lib/utils'
import type { InternetPackage, Subscription, Invoice, Payment, Router } from '@/lib/types'

interface PackagesResp { packages: InternetPackage[] }
interface SubscriptionsResp { subscriptions: Subscription[] }
interface InvoicesResp { invoices: Invoice[] }
interface PaymentsResp { payments: Payment[] }
interface RoutersResp { routers: Router[] }

interface RevenuePoint { date: string; total: number; count: number }
interface RevenueResp { summary: RevenuePoint[]; total: number; currency?: string }

function Sparkline({ data, color = 'var(--accent)' }: { data: number[]; color?: string }) {
  const w = 140
  const h = 40
  const clean = data.length > 1 ? data : [0, 0]
  const max = Math.max(...clean)
  const min = Math.min(...clean)
  const span = max - min || 1
  const points = clean
    .map((value, index) => {
      const x = (index / (clean.length - 1)) * w
      const y = h - ((value - min) / span) * (h - 6) - 3
      return `${x},${y}`
    })
    .join(' ')

  return (
    <svg viewBox={`0 0 ${w} ${h}`} className="w-full h-10" preserveAspectRatio="none" aria-hidden="true">
      <polyline
        points={points}
        fill="none"
        stroke={color}
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

function PackageGrid({ packages, loading }: { packages: InternetPackage[]; loading: boolean }) {
  if (loading) {
    return <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-3 gap-3">{[0, 1, 2].map((i) => <div key={i} className="skeleton h-32" />)}</div>
  }
  if (packages.length === 0) {
    return <div className="text-sm text-[var(--text-dim)] py-8 text-center">No packages yet. Packages created by an admin will appear here.</div>
  }
  return (
    <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-3 gap-3">
      {packages.map((p) => (
        <div key={p.id} className="rounded-xl border border-[var(--border)] bg-[var(--bg-elev-2)] p-4 surface-hover">
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0">
              <div className="font-semibold truncate">{p.name}</div>
              {p.description && <div className="text-xs text-[var(--text-dim)] mt-0.5 line-clamp-2">{p.description}</div>}
            </div>
            <StatusBadge status={p.is_active ? 'ACTIVE' : 'INACTIVE'} />
          </div>
          <div className="mt-3 flex items-end justify-between gap-2">
            <div>
              <div className="text-lg font-semibold text-[var(--accent)]">{formatCurrency(p.price, p.currency)}</div>
              <div className="text-[11px] text-[var(--text-mute)]">/ {p.duration_days} days</div>
            </div>
            <div className="text-right text-[11px] text-[var(--text-dim)]">
              <div>{p.download_mbps} Mbps down</div>
              <div>{p.upload_mbps} Mbps up</div>
            </div>
          </div>
          <div className="mt-3 pt-3 border-t border-[var(--border)] text-[11px] text-[var(--text-mute)]">
            {p.data_limit_gb ? `${p.data_limit_gb} GB data cap` : 'Unlimited data'}
          </div>
        </div>
      ))}
    </div>
  )
}

export default function DashboardPage() {
  const { user } = useAuth()
  const isCustomer = user?.role === 'CUSTOMER'
  const [loading, setLoading] = useState(true)
  const [packages, setPackages] = useState<InternetPackage[]>([])
  const [subs, setSubs] = useState<Subscription[]>([])
  const [invoices, setInvoices] = useState<Invoice[]>([])
  const [payments, setPayments] = useState<Payment[]>([])
  const [routers, setRouters] = useState<Router[]>([])
  const [revenue, setRevenue] = useState<RevenueResp | null>(null)

  useEffect(() => {
    let mounted = true
    const all = <T,>(p: Promise<T>) => p.then((v) => v as T | null).catch(() => null)

    if (isCustomer) {
      api
        .get<PackagesResp>('/api/v1/packages', { query: { active: 'true' } })
        .then((res) => mounted && setPackages(res.packages || []))
        .catch(() => {})
        .finally(() => mounted && setLoading(false))
      return () => { mounted = false }
    }

    Promise.all([
      all(api.get<PackagesResp>('/api/v1/packages', { query: { page_size: 100 } })),
      all(api.get<SubscriptionsResp>('/api/v1/subscriptions', { query: { page_size: 100 } })),
      all(api.get<InvoicesResp>('/api/v1/invoices', { query: { page_size: 100 } })),
      all(api.get<PaymentsResp>('/api/v1/payments', { query: { page_size: 100 } })),
      all(api.get<RoutersResp>('/api/v1/routers', { query: { page_size: 100 } })),
      all(api.get<RevenueResp>('/api/v1/reports/revenue', { query: { days: 30 } })),
    ]).then(([p, s, i, pay, r, rev]) => {
      if (!mounted) return
      setPackages(p?.packages || [])
      setSubs(s?.subscriptions || [])
      setInvoices(i?.invoices || [])
      setPayments(pay?.payments || [])
      setRouters(r?.routers || [])
      setRevenue(rev || null)
      setLoading(false)
    })
    return () => { mounted = false }
  }, [isCustomer])

  const activePackages = packages.filter((p) => p.is_active)
  const activeSubs = subs.filter((s) => s.status === 'ACTIVE')
  const pendingInvoices = invoices.filter((i) => i.status === 'PENDING' || i.status === 'OVERDUE')
  const onlineRouters = routers.filter((r) => r.status === 'ONLINE').length
  const completedPayments = payments.filter((p) => p.status === 'COMPLETED')

  const today = new Date().toDateString()
  const revenueToday = completedPayments
    .filter((p) => new Date(p.paid_at || p.created_at).toDateString() === today)
    .reduce((sum, p) => sum + (p.amount || 0), 0)

  const in24h = Date.now() + 24 * 60 * 60 * 1000
  const expiring24h = activeSubs.filter((s) => {
    const expiry = new Date(s.expiry_date).getTime()
    return expiry >= Date.now() && expiry <= in24h
  }).length

  const trend = (revenue?.summary || []).slice(-14).map((point) => point.total)
  const hour = new Date().getHours()
  const lateNight = hour >= 22 || hour < 6
  const shift = lateNight ? 'Late shift' : hour < 12 ? 'Morning shift' : hour < 18 ? 'Day shift' : 'Evening shift'
  const headline = lateNight
    ? `Burning the midnight oil, ${user?.username || 'team'}.`
    : `Good ${hour < 12 ? 'morning' : hour < 18 ? 'afternoon' : 'evening'}, ${user?.username || 'team'}.`
  const onlinePercent = routers.length > 0 ? Math.round((onlineRouters / routers.length) * 100) : 0
  const currency = invoices[0]?.currency || 'KES'

  if (isCustomer) {
    return (
      <div className="space-y-6">
        <section className="card p-6 sm:p-8 relative overflow-hidden">
          <div className="absolute -top-24 -right-16 h-64 w-64 rounded-full bg-[var(--accent)]/10 blur-3xl" />
          <div className="relative">
            <div className="text-[10px] uppercase tracking-[0.18em] text-[var(--text-mute)]">Afritech Online</div>
            <h1 className="mt-2 text-2xl sm:text-3xl font-semibold tracking-tight">Welcome, {user?.username}</h1>
            <p className="mt-2 text-sm text-[var(--text-dim)] max-w-xl">
              Browse the internet packages published by Afritech Online. Choose a plan and contact support to activate it.
            </p>
          </div>
        </section>

        <section className="card p-5">
          <div className="flex items-center justify-between mb-4">
            <div>
              <div className="text-sm font-semibold">Available packages</div>
              <div className="text-xs text-[var(--text-dim)]">Plans created by the admin team</div>
            </div>
            <span className="badge badge-info">{activePackages.length} active</span>
          </div>
          <PackageGrid packages={activePackages} loading={loading} />
        </section>
      </div>
    )
  }

  return (
    <div className="space-y-5">
      {/* 2026 in review banner */}
      <section className="card relative overflow-hidden p-5 sm:p-7">
        <div className="absolute inset-0 bg-[radial-gradient(600px_280px_at_85%_20%,rgba(210,255,42,0.12),transparent_70%),radial-gradient(500px_240px_at_10%_100%,rgba(88,166,255,0.12),transparent_70%)]" />
        <div className="relative flex flex-col sm:flex-row sm:items-end sm:justify-between gap-4">
          <div className="max-w-xl">
            <div className="text-[10px] uppercase tracking-[0.2em] text-[var(--accent)]">2026 in review</div>
            <h1 className="mt-1.5 text-2xl sm:text-3xl font-semibold tracking-tight">Your year on the Afritech network</h1>
            <p className="mt-2 text-sm text-[var(--text-dim)]">
              Customers served, packages sold, and the network that kept it all running.
            </p>
          </div>
          <Link href="/reports" className="btn btn-primary btn-sm shrink-0">
            Play the story
          </Link>
        </div>
        <div className="relative mt-5 flex items-center gap-2">
          {[52, 24, 36, 64, 80].map((h, i) => (
            <div
              key={i}
              className="rounded-md border border-[var(--border-strong)] bg-[var(--bg-elev)]"
              style={{ width: 54, height: h }}
            />
          ))}
          <div className="ml-2 text-[11px] text-[var(--text-mute)]">Internal rollup · updated just now</div>
        </div>
      </section>

      {/* Live status */}
      <section className="card p-5 sm:p-6">
        <div className="flex flex-col lg:flex-row lg:items-start gap-6">
          <div className="flex-1 min-w-0">
            <div className="flex flex-wrap items-center gap-2 text-[10px] uppercase tracking-[0.16em] text-[var(--text-mute)]">
              <span className="flex items-center gap-1.5 text-[var(--text-dim)]">
                <span className="dot dot-success" />
                Afritech Online
              </span>
              <span>·</span>
              <span className="text-[var(--success)]">{onlineRouters} online now</span>
              <span>·</span>
              <span>{shift}</span>
            </div>
            <h2 className="mt-2 text-xl sm:text-2xl font-semibold tracking-tight">{headline}</h2>
            <div className="mt-3 flex flex-wrap items-center gap-2 text-xs">
              <span className="badge badge-warning">{expiring24h} expiries due in 24h</span>
              <span className="badge badge-info">{pendingInvoices.length} invoices unpaid</span>
            </div>
            <p className="mt-3 text-xs text-[var(--text-mute)]">
              {lateNight ? 'Working late — don’t forget to rest.' : 'All systems are reporting in. Keep the network steady.'}
            </p>
          </div>
          <div className="w-full lg:w-64 shrink-0">
            <div className="text-[10px] uppercase tracking-wider text-[var(--text-mute)]">Revenue · last 14 days</div>
            <Sparkline data={trend} color="var(--info)" />
            <div className="text-[11px] text-[var(--text-dim)] flex justify-between">
              <span>{completedPayments.length} payments</span>
              <span>{formatCurrency(revenue?.total || 0, currency)}</span>
            </div>
          </div>
        </div>
      </section>

      {/* Metrics */}
      <section className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
        <div className="stat-card">
          <div className="text-[10px] uppercase tracking-wider text-[var(--text-mute)]">Revenue today</div>
          <div className="mt-1 text-2xl font-semibold">{formatCurrency(revenueToday, currency)}</div>
          <div className="mt-0.5 text-[11px] text-[var(--text-dim)]">{completedPayments.length} completed payments</div>
          <div className="mt-3"><Sparkline data={trend} color="var(--info)" /></div>
        </div>
        <div className="stat-card">
          <div className="text-[10px] uppercase tracking-wider text-[var(--text-mute)]">Active subscriptions</div>
          <div className="mt-1 text-2xl font-semibold">{activeSubs.length}</div>
          <div className="mt-0.5 text-[11px] text-[var(--text-dim)]">currently valid</div>
          <div className="mt-3"><Sparkline data={[activeSubs.length, subs.length, activeSubs.length, subs.length]} color="var(--success)" /></div>
        </div>
        <div className="stat-card">
          <div className="text-[10px] uppercase tracking-wider text-[var(--text-mute)]">Online routers</div>
          <div className="mt-1 text-2xl font-semibold">{onlinePercent}%</div>
          <div className="mt-0.5 text-[11px] text-[var(--text-dim)]">{onlineRouters} of {routers.length} routers online</div>
          <div className="mt-3"><Sparkline data={[onlinePercent, onlinePercent, onlinePercent]} color="var(--warning)" /></div>
        </div>
        <div className="stat-card">
          <div className="text-[10px] uppercase tracking-wider text-[var(--text-mute)]">Pending invoices</div>
          <div className="mt-1 text-2xl font-semibold">{pendingInvoices.length}</div>
          <div className="mt-0.5 text-[11px] text-[var(--text-dim)]">awaiting payment</div>
          <div className="mt-3"><Sparkline data={[pendingInvoices.length, Math.max(pendingInvoices.length - 1, 0), pendingInvoices.length]} color="var(--danger)" /></div>
        </div>
      </section>

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
        <div className="lg:col-span-2 card p-5">
          <div className="flex items-center justify-between mb-4">
            <div>
              <div className="text-sm font-semibold">Recent subscriptions</div>
              <div className="text-xs text-[var(--text-dim)]">Latest customer subscriptions</div>
            </div>
            <Link href="/subscriptions" className="text-xs text-[var(--accent)] hover:underline">View all</Link>
          </div>
          {loading ? (
            <SkeletonTable rows={4} />
          ) : subs.length === 0 ? (
            <div className="text-sm text-[var(--text-dim)] py-8 text-center">No subscriptions yet</div>
          ) : (
            <div className="overflow-x-auto">
              <table className="table">
                <thead>
                  <tr>
                    <th>ID</th>
                    <th>Customer</th>
                    <th>Package</th>
                    <th>Status</th>
                    <th>Expires</th>
                  </tr>
                </thead>
                <tbody>
                  {subs.slice(0, 6).map((s) => (
                    <tr key={s.id}>
                      <td className="font-mono text-[var(--text-dim)]">#{s.id}</td>
                      <td className="font-medium">#{s.customer_id}</td>
                      <td className="font-medium">#{s.package_id}</td>
                      <td><StatusBadge status={s.status} /></td>
                      <td className="text-[var(--text-dim)]">{formatDate(s.expiry_date)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>

        <div className="card p-5">
          <div className="flex items-center justify-between mb-4">
            <div>
              <div className="text-sm font-semibold">Live activity</div>
              <div className="text-xs text-[var(--text-dim)]">Recent payments</div>
            </div>
            <Link href="/payments" className="text-xs text-[var(--accent)] hover:underline">View all</Link>
          </div>
          {loading ? (
            <SkeletonTable rows={4} />
          ) : payments.length === 0 ? (
            <div className="text-sm text-[var(--text-dim)] py-8 text-center">No payments yet</div>
          ) : (
            <div className="space-y-2">
              {payments.slice(0, 6).map((p) => (
                <div key={p.id} className="flex items-center justify-between rounded-lg border border-[var(--border)] p-3">
                  <div className="min-w-0">
                    <div className="text-sm font-medium truncate">{formatCurrency(p.amount, p.currency)}</div>
                    <div className="text-[11px] text-[var(--text-mute)] truncate">
                      {p.method} · {p.reference || '—'}
                    </div>
                  </div>
                  <div className="text-right shrink-0 ml-3">
                    <StatusBadge status={p.status} />
                    <div className="mt-1 text-[11px] text-[var(--text-mute)]">{relativeTime(p.paid_at || p.created_at)}</div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <div className="card p-5">
          <div className="flex items-center justify-between mb-4">
            <div>
              <div className="text-sm font-semibold">Packages from admin</div>
              <div className="text-xs text-[var(--text-dim)]">Plans customers can see</div>
            </div>
            <Link href="/packages" className="text-xs text-[var(--accent)] hover:underline">Manage</Link>
          </div>
          <PackageGrid packages={activePackages.slice(0, 3)} loading={loading} />
        </div>

        <div className="card p-5">
          <div className="flex items-center justify-between mb-4">
            <div>
              <div className="text-sm font-semibold">Network status</div>
              <div className="text-xs text-[var(--text-dim)]">MikroTik routers</div>
            </div>
            <Link href="/routers" className="text-xs text-[var(--accent)] hover:underline">Manage</Link>
          </div>
          {loading ? (
            <SkeletonTable rows={3} />
          ) : routers.length === 0 ? (
            <div className="text-sm text-[var(--text-dim)] py-6 text-center">No routers registered</div>
          ) : (
            <div className="space-y-2">
              <div className="flex items-center justify-between rounded-lg border border-[var(--border)] p-3 bg-[var(--bg-elev-2)]">
                <div className="text-sm text-[var(--text-dim)]">Online routers</div>
                <div className="text-sm font-semibold">{onlineRouters} / {routers.length}</div>
              </div>
              {routers.slice(0, 4).map((r) => (
                <div key={r.id} className="flex items-center justify-between rounded-lg border border-[var(--border)] p-3">
                  <div className="min-w-0">
                    <div className="text-sm font-medium truncate">{r.name}</div>
                    <div className="text-[11px] text-[var(--text-mute)] truncate">{r.host}:{r.api_port}</div>
                  </div>
                  <StatusBadge status={r.status} />
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
