'use client'

import { useState, useCallback, useEffect, useRef } from 'react'
import { api } from './api'
import { ApiError } from './types'

interface UseApiOptions {
  onSuccess?: (data: any) => void
  onError?: (error: ApiError) => void
}

// Keep the latest options in a ref so that inline objects passed by callers
// do not change the callback identity and do not cause a refetch loop.
function useLatestRef<T>(value: T) {
  const ref = useRef(value)
  useEffect(() => {
    ref.current = value
  }, [value])
  return ref
}

export function useApi<T>(url: string, opts?: UseApiOptions) {
  const [data, setData] = useState<T | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<ApiError | null>(null)
  const optsRef = useLatestRef(opts)

  const fetch = useCallback(async () => {
    try {
      setLoading(true)
      setError(null)
      const result = await api.get<T>(url)
      setData(result)
      optsRef.current?.onSuccess?.(result)
    } catch (err) {
      const apiError = err instanceof ApiError ? err : new ApiError('Unknown error', 500)
      setError(apiError)
      optsRef.current?.onError?.(apiError)
    } finally {
      setLoading(false)
    }
  }, [url, optsRef])

  useEffect(() => {
    fetch()
  }, [fetch])

  return { data, loading, error, refetch: fetch }
}

export function useApiMutation<T>(opts?: UseApiOptions) {
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<ApiError | null>(null)
  const optsRef = useLatestRef(opts)

  const execute = useCallback(async (
    method: 'POST' | 'PUT' | 'PATCH' | 'DELETE',
    url: string,
    body?: unknown
  ): Promise<T | null> => {
    try {
      setLoading(true)
      setError(null)
      let result: T
      switch (method) {
        case 'POST':
          result = await api.post<T>(url, body)
          break
        case 'PUT':
          result = await api.put<T>(url, body)
          break
        case 'PATCH':
          result = await api.patch<T>(url, body)
          break
        case 'DELETE':
          result = await api.delete<T>(url)
          break
      }
      optsRef.current?.onSuccess?.(result)
      return result
    } catch (err) {
      const apiError = err instanceof ApiError ? err : new ApiError('Unknown error', 500)
      setError(apiError)
      optsRef.current?.onError?.(apiError)
      return null
    } finally {
      setLoading(false)
    }
  }, [optsRef])

  return { execute, loading, error }
}
