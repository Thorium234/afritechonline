'use client'

import { useEffect, useRef, useState } from 'react'
import Link from 'next/link'
import { useAuth } from '@/lib/auth-context'
import { api } from '@/lib/api'
import { formatCurrency, initials } from '@/lib/utils'
import type { Customer, InternetPackage, Invoice, Payment, Router, Subscription } from '@/lib/types'

interface TopbarProps {
  onMenu: () => void
  title?: string
}

interface SearchResult {
  key: string
  label: string
  sub: string
  href: string
  kind: string
}

interface Notice {
  key: string
  text: string
  href: string
  tone: 'warning' | 'danger' | 'info'
}

interface CustomersResp { customers: Customer[] }
interface PackagesResp { packages: InternetPackage[] }
interface InvoicesResp { invoices: Invoice[] }
interface PaymentsResp { payments: Payment[] }
interface RoutersResp { routers: Router[] }
interface SubscriptionsResp { subscriptions: Subscription[] }

export default function Topbar({ onMenu, title }: TopbarProps) {
  const { user, logout } = useAuth()
  const isCustomer = user?.role === 'CUSTOMER'

  const [menuOpen, setMenuOpen] = useState(false)
  const [searchOpen, setSearchOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [allResults, setAllResults] = useState<SearchResult[]>([])
  const [searchLoading, setSearchLoading] = useState(false)
  const searchLoaded = useRef(false)

  const [noticesOpen, setNoticesOpen] = useState(false)
  const [notices, setNotices] = useState<Notice[]>([])
  const [noticesLoading, setNoticesLoading] = useState(false)
  const noticesLoaded = useRef(false)

  useEffect(() => {
    searchLoaded.current = false
    noticesLoaded.current = false
    setAllResults([])
    setNotices([])
  }, [user?.id, isCustomer])

  // Load the notification count as soon as the bar appears.
  useEffect(() => {
    if (!user) return
    loadNotices()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [user?.id, isCustomer])

  async function loadSearch() {
    if (searchLoaded.current || !user) return
    searchLoaded.current = true
    setSearchLoading(true)
    try {
      if (isCustomer) {
        const res = await api.get<PackagesResp>('/api/v1/packages', { query: { active: 'true' } })
        setAllResults(
          (res.packages || []).map((p) => ({
            key: `package-${p.id}`,
            label: p.name,
            sub: `${p.download_mbps}/${p.upload_mbps} Mbps · ${formatCurrency(p.price, p.currency)}`,
            href: '/packages',
            kind: 'Package',
          }))
        )
      } else {
        const [c, p, i, pay, r] = await Promise.all([
          api.get<CustomersResp>('/api/v1/customers', { query: { page_size: 100 } }).catch(() => null),
          api.get<PackagesResp>('/api/v1/packages', { query: { page_size: 100 } }).catch(() => null),
          api.get<InvoicesResp>('/api/v1/invoices', { query: { page_size: 100 } }).catch(() => null),
          api.get<PaymentsResp>('/api/v1/payments', { query: { page_size: 100 } }).catch(() => null),
          api.get<RoutersResp>('/api/v1/routers', { query: { page_size: 100 } }).catch(() => null),
        ])
        const items: SearchResult[] = []
        ;(c?.customers || []).forEach((item) => items.push({
          key: `customer-${item.id}`,
          label: item.full_name,
          sub: `@${item.username} · ${item.phone}`,
          href: `/customers/${item.id}`,
          kind: 'Customer',
        }))
        ;(p?.packages || []).forEach((item) => items.push({
          key: `package-${item.id}`,
          label: item.name,
          sub: `${item.download_mbps}/${item.upload_mbps} Mbps · ${formatCurrency(item.price, item.currency)}`,
          href: `/packages/${item.id}`,
          kind: 'Package',
        }))
        ;(i?.invoices || []).forEach((item) => items.push({
          key: `invoice-${item.id}`,
          label: item.invoice_no,
          sub: `${formatCurrency(item.amount, item.currency)} · ${item.status}`,
          href: '/billing',
          kind: 'Invoice',
        }))
        ;(pay?.payments || []).forEach((item) => items.push({
          key: `payment-${item.id}`,
          label: item.reference || `Payment #${item.id}`,
          sub: `${formatCurrency(item.amount, item.currency)} · ${item.method}`,
          href: '/payments',
          kind: 'Payment',
        }))
        ;(r?.routers || []).forEach((item) => items.push({
          key: `router-${item.id}`,
          label: item.name,
          sub: `${item.host}:${item.api_port} · ${item.status}`,
          href: '/routers',
          kind: 'Router',
        }))
        setAllResults(items)
      }
    } finally {
      setSearchLoading(false)
    }
  }

  async function loadNotices() {
    if (noticesLoaded.current || !user) return
    noticesLoaded.current = true
    if (isCustomer) {
      setNotices([])
      return
    }
    setNoticesLoading(true)
    try {
      const [i, s, r] = await Promise.all([
        api.get<InvoicesResp>('/api/v1/invoices', { query: { page_size: 100 } }).catch(() => null),
        api.get<SubscriptionsResp>('/api/v1/subscriptions', { query: { page_size: 100 } }).catch(() => null),
        api.get<RoutersResp>('/api/v1/routers', { query: { page_size: 100 } }).catch(() => null),
      ])
      const list: Notice[] = []
      ;(i?.invoices || [])
        .filter((item) => item.status === 'PENDING' || item.status === 'OVERDUE')
        .slice(0, 3)
        .forEach((item) => list.push({
          key: `invoice-${item.id}`,
          text: `Invoice ${item.invoice_no} is unpaid (${formatCurrency(item.amount, item.currency)})`,
          href: '/billing',
          tone: 'warning',
        }))
      const soon = Date.now() + 24 * 60 * 60 * 1000
      ;(s?.subscriptions || [])
        .filter((item) => {
          const expiry = new Date(item.expiry_date).getTime()
          return item.status === 'ACTIVE' && expiry >= Date.now() && expiry <= soon
        })
        .slice(0, 3)
        .forEach((item) => list.push({
          key: `sub-${item.id}`,
          text: `Subscription #${item.id} expires in 24 hours`,
          href: '/subscriptions',
          tone: 'info',
        }))
      ;(r?.routers || [])
        .filter((item) => item.status === 'OFFLINE')
        .slice(0, 3)
        .forEach((item) => list.push({
          key: `router-${item.id}`,
          text: `Router ${item.name} is offline`,
          href: '/routers',
          tone: 'danger',
        }))
      setNotices(list)
    } finally {
      setNoticesLoading(false)
    }
  }

  const digits = query.trim().toLowerCase()
  const results = digits.length === 0
    ? allResults.slice(0, 8)
    : allResults.filter((item) => `${item.label} ${item.sub} ${item.kind}`.toLowerCase().includes(digits)).slice(0, 8)

  return (
    <header className="topbar">
      <div className="flex items-center gap-3 px-4 lg:px-8 py-3">
        <button
          onClick={onMenu}
          className="lg:hidden btn btn-ghost btn-sm"
          aria-label="Open menu"
        >
          <svg className="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24" strokeWidth={1.6}>
            <path strokeLinecap="round" strokeLinejoin="round" d="M4 6h16M4 12h16M4 18h16" />
          </svg>
        </button>
        {title && (
          <div className="hidden md:block text-sm text-[var(--text-dim)]">
            {title}
          </div>
        )}

        {/* Search */}
        <div className="relative hidden sm:block w-64 lg:w-80">
          <svg
            className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-[var(--text-mute)]"
            fill="none"
            stroke="currentColor"
            viewBox="0 0 24 24"
            strokeWidth={1.8}
          >
            <path strokeLinecap="round" strokeLinejoin="round" d="M21 21l-4.35-4.35M17 11a6 6 0 11-12 0 6 6 0 0112 0z" />
          </svg>
          <input
            className="input py-2 pl-9 text-sm"
            placeholder="Search subscribers, routers, payments…"
            value={query}
            onFocus={() => {
              setSearchOpen(true)
              loadSearch()
            }}
            onChange={(e) => {
              setQuery(e.target.value)
              setSearchOpen(true)
            }}
            aria-label="Search"
          />
          {searchOpen && (
            <>
              <div className="fixed inset-0 z-30" onClick={() => setSearchOpen(false)} />
              <div className="absolute left-0 z-40 mt-2 w-[22rem] max-w-[80vw] rounded-xl border border-[var(--border)] bg-[var(--bg-elev)] shadow-2xl overflow-hidden animate-fade-in">
                <div className="px-3 py-2 text-[10px] uppercase tracking-wider text-[var(--text-mute)] border-b border-[var(--border)]">
                  {searchLoading ? 'Searching…' : digits ? 'Results' : 'Quick find'}
                </div>
                {results.length === 0 ? (
                  <div className="px-3 py-4 text-xs text-[var(--text-dim)]">
                    {searchLoading ? 'Loading…' : 'No matches found.'}
                  </div>
                ) : (
                  <div className="max-h-80 overflow-y-auto py-1">
                    {results.map((item) => (
                      <Link
                        key={item.key}
                        href={item.href}
                        onClick={() => setSearchOpen(false)}
                        className="flex items-start justify-between gap-3 px-3 py-2 hover:bg-white/5"
                      >
                        <div className="min-w-0">
                          <div className="text-sm font-medium truncate">{item.label}</div>
                          <div className="text-[11px] text-[var(--text-mute)] truncate">{item.sub}</div>
                        </div>
                        <span className="badge badge-neutral shrink-0">{item.kind}</span>
                      </Link>
                    ))}
                  </div>
                )}
              </div>
            </>
          )}
        </div>

        <div className="ml-auto flex items-center gap-1.5">
          {/* Support */}
          <a
            href="mailto:support@afritechonline.co.ke"
            className="btn btn-ghost btn-sm"
            title="Contact support"
          >
            <svg className="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" strokeWidth={1.6}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M18.364 5.636a9 9 0 010 12.728M15.536 8.464a5 5 0 010 7.072M6 9a3 3 0 00-3 3v2a3 3 0 003 3h1l4 3V3L7 6H6z" />
            </svg>
            <span className="hidden lg:inline">Support</span>
          </a>

          {/* Notifications */}
          <div className="relative">
            <button
              onClick={() => {
                setNoticesOpen((v) => !v)
                setMenuOpen(false)
                loadNotices()
              }}
              className="btn btn-ghost btn-sm relative"
              aria-label="Notifications"
            >
              <svg className="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" strokeWidth={1.6}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M15 17h5l-1.4-1.4A2 2 0 0118 14.2V11a6 6 0 10-12 0v3.2c0 .5-.2 1-.6 1.4L4 17h5m6 0v1a3 3 0 11-6 0v-1m6 0H9" />
              </svg>
              {notices.length > 0 && (
                <span className="absolute -top-0.5 -right-0.5 min-w-[16px] h-4 px-1 rounded-full bg-[var(--danger)] text-white text-[10px] leading-4 font-semibold text-center">
                  {notices.length}
                </span>
              )}
            </button>
            {noticesOpen && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setNoticesOpen(false)} />
                <div className="absolute right-0 z-40 mt-2 w-80 max-w-[85vw] rounded-xl border border-[var(--border)] bg-[var(--bg-elev)] shadow-2xl overflow-hidden animate-fade-in">
                  <div className="px-3 py-2 border-b border-[var(--border)] flex items-center justify-between">
                    <span className="text-sm font-medium">Notifications</span>
                    <span className="text-[10px] text-[var(--text-mute)]">{notices.length} new</span>
                  </div>
                  {noticesLoading ? (
                    <div className="px-3 py-4 text-xs text-[var(--text-dim)]">Loading…</div>
                  ) : notices.length === 0 ? (
                    <div className="px-3 py-4 text-xs text-[var(--text-dim)]">No new notifications.</div>
                  ) : (
                    <div className="max-h-72 overflow-y-auto py-1">
                      {notices.map((notice) => (
                        <Link
                          key={notice.key}
                          href={notice.href}
                          onClick={() => setNoticesOpen(false)}
                          className="flex items-start gap-2 px-3 py-2 hover:bg-white/5"
                        >
                          <span
                            className={`mt-1.5 h-1.5 w-1.5 rounded-full shrink-0 ${
                              notice.tone === 'danger' ? 'bg-[var(--danger)]' : notice.tone === 'warning' ? 'bg-[var(--warning)]' : 'bg-[var(--info)]'
                            }`}
                          />
                          <span className="text-xs text-[var(--text-dim)]">{notice.text}</span>
                        </Link>
                      ))}
                    </div>
                  )}
                  <Link
                    href="/billing"
                    onClick={() => setNoticesOpen(false)}
                    className="block px-3 py-2 text-xs text-[var(--accent)] border-t border-[var(--border)] hover:underline"
                  >
                    View billing
                  </Link>
                </div>
              </>
            )}
          </div>

          {/* Avatar / account */}
          <div className="relative">
            <button
              onClick={() => {
                setMenuOpen((v) => !v)
                setNoticesOpen(false)
              }}
              className="flex items-center gap-3 rounded-lg border border-[var(--border)] bg-[var(--bg-elev)] px-2.5 py-1.5 hover:border-[var(--border-strong)] transition"
            >
              <div className="grid h-7 w-7 place-items-center rounded-md bg-[var(--accent-soft)] border border-[var(--accent)]/30 text-[var(--accent)] text-[11px] font-bold">
                {initials(user?.username || user?.email)}
              </div>
              <div className="hidden sm:block text-left leading-tight">
                <div className="text-[13px] font-medium text-[var(--text)]">
                  {user?.username || 'User'}
                </div>
                <div className="text-[11px] text-[var(--text-mute)] capitalize">
                  {(user?.role || '').toLowerCase().replace('_', ' ')}
                </div>
              </div>
              <svg className="w-4 h-4 text-[var(--text-mute)]" fill="none" stroke="currentColor" viewBox="0 0 24 24" strokeWidth={1.6}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M6 9l6 6 6-6" />
              </svg>
            </button>
            {menuOpen && (
              <>
                <div
                  className="fixed inset-0 z-30"
                  onClick={() => setMenuOpen(false)}
                />
                <div className="absolute right-0 z-40 mt-2 w-56 origin-top-right rounded-xl border border-[var(--border)] bg-[var(--bg-elev)] shadow-2xl py-1.5 animate-fade-in">
                  <div className="px-3 py-2 border-b border-[var(--border)]">
                    <div className="text-sm font-medium truncate">{user?.username}</div>
                    <div className="text-xs text-[var(--text-mute)] truncate">{user?.email}</div>
                  </div>
                  <button
                    onClick={() => {
                      setMenuOpen(false)
                      logout()
                    }}
                    className="w-full text-left px-3 py-2 text-sm hover:bg-white/5 flex items-center gap-2 text-[var(--danger)]"
                  >
                    <svg className="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" strokeWidth={1.6}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M17 16l4-4m0 0l-4-4m4 4H7m6 4v1a3 3 0 01-3 3H6a3 3 0 01-3-3V7a3 3 0 013-3h4a3 3 0 013 3v1" />
                    </svg>
                    Sign out
                  </button>
                </div>
              </>
            )}
          </div>
        </div>
      </div>
    </header>
  )
}
