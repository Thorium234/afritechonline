'use client'

import { useEffect, useState } from 'react'
import PageHeader from '@/components/PageHeader'
import { useAuth } from '@/lib/auth-context'
import { api } from '@/lib/api'

interface TumaCreds {
  configured: boolean
  business_email?: string
  api_key?: string
}

interface MpesaStatus {
  configured: boolean
  environment?: string
  credentials?: {
    consumer_key: boolean
    consumer_secret: boolean
    shortcode: boolean
    passkey: boolean
  }
}

const MPESA_FIELDS = [
  { key: 'consumer_key', label: 'Consumer key' },
  { key: 'consumer_secret', label: 'Consumer secret' },
  { key: 'shortcode', label: 'Shortcode' },
  { key: 'passkey', label: 'Passkey' },
] as const

export default function SettingsPage() {
  const { user } = useAuth()

  const [email, setEmail] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [configured, setConfigured] = useState(false)
  const [maskedKey, setMaskedKey] = useState('')
  const [storedEmail, setStoredEmail] = useState('')
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [message, setMessage] = useState('')
  const [error, setError] = useState('')

  const [mpesa, setMpesa] = useState<MpesaStatus | null>(null)
  const [mpesaKey, setMpesaKey] = useState('')
  const [mpesaSecret, setMpesaSecret] = useState('')
  const [mpesaShortcodeValue, setMpesaShortcodeValue] = useState('')
  const [mpesaPasskey, setMpesaPasskey] = useState('')
  const [mpesaSaving, setMpesaSaving] = useState(false)
  const [mpesaTesting, setMpesaTesting] = useState(false)
  const [mpesaMessage, setMpesaMessage] = useState('')
  const [mpesaError, setMpesaError] = useState('')

  async function loadMpesa() {
    try {
      setMpesa(await api.get<MpesaStatus>('/api/v1/payments/mpesa/status'))
    } catch {
      // Keep the last known state.
    }
  }

  async function saveMpesa() {
    setMpesaSaving(true)
    setMpesaMessage('')
    setMpesaError('')
    try {
      await api.post('/api/v1/payments/mpesa/credentials', {
        consumer_key: mpesaKey,
        consumer_secret: mpesaSecret,
        shortcode: mpesaShortcodeValue,
        passkey: mpesaPasskey,
      })
      setMpesaKey('')
      setMpesaSecret('')
      setMpesaShortcodeValue('')
      setMpesaPasskey('')
      setMpesaMessage('M-Pesa credentials saved. They are used at once.')
      await loadMpesa()
    } catch (err) {
      setMpesaError(err instanceof Error ? err.message : 'Failed to save credentials')
    } finally {
      setMpesaSaving(false)
    }
  }

  useEffect(() => {
    let mounted = true
    api.get<TumaCreds>('/api/v1/payments/tuma/credentials').then((c) => {
      if (!mounted) return
      setConfigured(!!c.configured)
      if (c.configured) {
        setStoredEmail(c.business_email || '')
        setMaskedKey(c.api_key || '')
      }
    }).catch(() => {})
    loadMpesa()
    return () => { mounted = false }
  }, [])

  async function save() {
    setSaving(true)
    setMessage('')
    setError('')
    try {
      await api.post('/api/v1/payments/tuma/credentials', { business_email: email, api_key: apiKey })
      setConfigured(true)
      setStoredEmail(email)
      setMaskedKey(apiKey.length > 6 ? apiKey.slice(0, 3) + '...' + apiKey.slice(-3) : '****')
      setEmail('')
      setApiKey('')
      setMessage('Tuma credentials saved. They will be used for future payments.')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save credentials')
    } finally {
      setSaving(false)
    }
  }

  async function test() {
    setTesting(true)
    setMessage('')
    setError('')
    try {
      await api.post('/api/v1/payments/tuma/test')
      setMessage('Tuma connection successful.')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Connection test failed')
    } finally {
      setTesting(false)
    }
  }

  async function testMpesa() {
    setMpesaTesting(true)
    setMpesaMessage('')
    setMpesaError('')
    try {
      await api.post('/api/v1/payments/mpesa/test')
      setMpesaMessage('M-Pesa connection successful.')
    } catch (err) {
      setMpesaError(err instanceof Error ? err.message : 'Connection test failed')
    } finally {
      setMpesaTesting(false)
    }
  }

  return (
    <div className="max-w-4xl">
      <PageHeader title="Settings" subtitle="Your account information" />

      <div className="card p-5 mb-4">
        <div className="text-sm font-semibold mb-3">Account</div>
        <div className="grid sm:grid-cols-2 gap-4 text-sm">
          <div>
            <div className="text-xs text-[var(--text-mute)]">Username</div>
            <div className="font-medium mt-0.5">{user?.username}</div>
          </div>
          <div>
            <div className="text-xs text-[var(--text-mute)]">Email</div>
            <div className="font-medium mt-0.5">{user?.email}</div>
          </div>
          <div>
            <div className="text-xs text-[var(--text-mute)]">Role</div>
            <div className="font-medium mt-0.5 capitalize">{(user?.role || '').toLowerCase().replace('_', ' ')}</div>
          </div>
          <div>
            <div className="text-xs text-[var(--text-mute)]">Status</div>
            <div className="font-medium mt-0.5">{user?.is_active ? 'Active' : 'Disabled'}</div>
          </div>
        </div>
      </div>

      <div className="card p-5 mb-4">
        <div className="text-sm font-semibold mb-2">API</div>
        <p className="text-sm text-[var(--text-dim)]">
          The frontend talks to the Go backend at <code className="text-[var(--text)] bg-[var(--bg-elev-2)] px-1.5 py-0.5 rounded">/api/v1/*</code>.
          Set <code className="text-[var(--text)] bg-[var(--bg-elev-2)] px-1.5 py-0.5 rounded">NEXT_PUBLIC_API_URL</code> in <code className="text-[var(--text)] bg-[var(--bg-elev-2)] px-1.5 py-0.5 rounded">.env</code> to point at a different backend.
        </p>
      </div>

      <div className="grid gap-4 md:grid-cols-2 items-start">
        <div className="card p-5">
          <div className="text-sm font-semibold mb-2">Tuma payment gateway</div>
          <p className="text-sm text-[var(--text-dim)] mb-4">
            Paste your Tuma business email and API key once. They are stored on the server and used for all future Tuma payments.
          </p>

          {configured && (
            <div className="mb-4 text-sm">
              <div className="text-xs text-[var(--text-mute)]">Configured for</div>
              <div className="font-medium mt-0.5">{storedEmail}</div>
              <div className="text-xs text-[var(--text-mute)] mt-1">API key: {maskedKey}</div>
            </div>
          )}

          <div className="space-y-3">
            <div>
              <label className="text-xs text-[var(--text-mute)] block mb-1">Business email</label>
              <input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder={configured ? storedEmail : 'your-business@example.com'}
                className="w-full px-3 py-2 rounded-md border border-[var(--border)] bg-[var(--bg-elev)] text-sm"
              />
            </div>
            <div>
              <label className="text-xs text-[var(--text-mute)] block mb-1">API key</label>
              <input
                type="password"
                value={apiKey}
                onChange={(e) => setApiKey(e.target.value)}
                placeholder="Paste your Tuma API key"
                className="w-full px-3 py-2 rounded-md border border-[var(--border)] bg-[var(--bg-elev)] text-sm"
              />
            </div>
            {message && <div className="text-sm text-[#6fdc8c]">{message}</div>}
            {error && <div className="text-sm text-[#f87171]">{error}</div>}
            <div className="flex gap-2">
              <button
                type="button"
                onClick={save}
                disabled={saving || !email || !apiKey}
                className="btn btn-primary btn-sm"
              >
                {saving ? 'Saving...' : 'Save credentials'}
              </button>
              {configured && (
                <button
                  type="button"
                  onClick={test}
                  disabled={testing}
                  className="btn btn-secondary btn-sm"
                >
                  {testing ? 'Testing...' : 'Test connection'}
                </button>
              )}
            </div>
          </div>
        </div>

        <div className="card p-5">
          <div className="text-sm font-semibold mb-2">M-Pesa payment gateway</div>
          <p className="text-sm text-[var(--text-dim)] mb-4">
            Paste the four values once. They are stored on the server and used at once, with no restart.
          </p>

          <div className="mb-1 flex items-center justify-between text-sm">
            <span className="text-xs text-[var(--text-mute)]">Environment</span>
            <span className="font-medium capitalize">{mpesa?.environment || 'unknown'}</span>
          </div>

          <div className="mb-4 divide-y divide-[var(--border)] text-sm">
            {MPESA_FIELDS.map((f) => {
              const isSet = !!mpesa?.credentials?.[f.key]
              return (
                <div key={f.key} className="flex items-center justify-between py-2">
                  <span className="text-[var(--text-dim)]">{f.label}</span>
                  <span
                    className="inline-flex items-center gap-1.5"
                    style={{ color: isSet ? 'var(--success)' : 'var(--warning)' }}
                  >
                    <span
                      className="h-1.5 w-1.5 rounded-full"
                      style={{ background: isSet ? 'var(--success)' : 'var(--warning)' }}
                    />
                    {isSet ? 'Set' : 'Not set'}
                  </span>
                </div>
              )
            })}
          </div>

          {mpesa?.configured && (
            <div className="mb-3 text-sm text-[var(--success)]">Ready to send M-Pesa payments.</div>
          )}
          {mpesa && !mpesa.configured && (
            <div className="mb-3 text-sm" style={{ color: 'var(--warning)' }}>
              M-Pesa is not ready. Add the missing values below.
            </div>
          )}

          <div className="space-y-3">
            <div>
              <label className="text-xs text-[var(--text-mute)] block mb-1">Consumer key</label>
              <input
                type="password"
                value={mpesaKey}
                onChange={(e) => setMpesaKey(e.target.value)}
                placeholder={mpesa?.credentials?.consumer_key ? 'Saved - paste to replace' : 'Paste your consumer key'}
                className="w-full px-3 py-2 rounded-md border border-[var(--border)] bg-[var(--bg-elev)] text-sm"
              />
            </div>
            <div>
              <label className="text-xs text-[var(--text-mute)] block mb-1">Consumer secret</label>
              <input
                type="password"
                value={mpesaSecret}
                onChange={(e) => setMpesaSecret(e.target.value)}
                placeholder={mpesa?.credentials?.consumer_secret ? 'Saved - paste to replace' : 'Paste your consumer secret'}
                className="w-full px-3 py-2 rounded-md border border-[var(--border)] bg-[var(--bg-elev)] text-sm"
              />
            </div>
            <div>
              <label className="text-xs text-[var(--text-mute)] block mb-1">Shortcode</label>
              <input
                type="text"
                value={mpesaShortcodeValue}
                onChange={(e) => setMpesaShortcodeValue(e.target.value)}
                placeholder={mpesa?.credentials?.shortcode ? 'Saved - paste to replace' : 'For example 174379'}
                className="w-full px-3 py-2 rounded-md border border-[var(--border)] bg-[var(--bg-elev)] text-sm"
              />
            </div>
            <div>
              <label className="text-xs text-[var(--text-mute)] block mb-1">Passkey</label>
              <input
                type="password"
                value={mpesaPasskey}
                onChange={(e) => setMpesaPasskey(e.target.value)}
                placeholder={mpesa?.credentials?.passkey ? 'Saved - paste to replace' : 'Paste your passkey'}
                className="w-full px-3 py-2 rounded-md border border-[var(--border)] bg-[var(--bg-elev)] text-sm"
              />
            </div>
            {mpesaMessage && <div className="text-sm text-[#6fdc8c]">{mpesaMessage}</div>}
            {mpesaError && <div className="text-sm text-[#f87171]">{mpesaError}</div>}
            <div className="flex gap-2">
              <button
                type="button"
                onClick={saveMpesa}
                disabled={mpesaSaving || !mpesaKey || !mpesaSecret || !mpesaShortcodeValue || !mpesaPasskey}
                className="btn btn-primary btn-sm"
              >
                {mpesaSaving ? 'Saving...' : 'Save credentials'}
              </button>
              <button
                type="button"
                onClick={testMpesa}
                disabled={mpesaTesting || mpesa === null}
                className="btn btn-secondary btn-sm"
              >
                {mpesaTesting ? 'Testing...' : 'Test connection'}
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
