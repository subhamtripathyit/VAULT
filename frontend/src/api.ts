import { createClient } from '@supabase/supabase-js'

const url = import.meta.env.VITE_SUPABASE_URL
const key = import.meta.env.VITE_SUPABASE_PUBLISHABLE_KEY
export const supabase = url && key ? createClient(url, key) : null
const base = (import.meta.env.VITE_API_URL || 'http://localhost:8080').replace(/\/$/, '')

export async function api<T>(token: string, path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers)
  headers.set('Authorization', 'Bearer ' + token)
  if (options.body) headers.set('Content-Type', 'application/json')
  const result = await fetch(base + '/api/v1/' + path, { ...options, headers, cache: 'no-store', signal: options.signal ?? AbortSignal.timeout(15000) })
  const data = await result.json()
  if (!result.ok) throw new Error(data.error?.message || 'Request failed')
  return data as T
}

export type Row = { id: string } & Record<string, string | number | boolean | null>
export type Snapshot = Record<string, Row[]>
export type Metric = { id: string; name: string; current: number; target: number; remaining: number; percent: string; status: string }
export type Report = {
  as_of: string; balances: Record<string, number>; goals: Metric[]; budgets: Metric[];
  holdings: { id: string; name: string; contributions: number; withdrawals: number; value: number; total_gain: number; unrealized: number | null }[];
  trend: { month: string; income: number; expenses: number; contributions: number; savings_balance: number; investment_value: number }[];
  categories: Group[]; merchants: Group[]; income_categories: Group[]; phase: Row | null;
  assets: number; spending: number; savings: number; emergency: number; investments: number; gain: number;
  income: number; expenses: number; net: number; contributions: number; savings_contributions: number;
  savings_withdrawals: number; investment_contributions: number; necessary: number; unnecessary: number;
  planned: number; planned_cumulative: number; actual_cumulative: number;
}
export type Group = { name: string; amount: number }
