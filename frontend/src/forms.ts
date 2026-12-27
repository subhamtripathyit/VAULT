import type { Row, Snapshot } from './api'
import { indiaDate, label, paise, rupees } from './money'

type Option = [string, string]
export type Field = { key: string; label: string; type?: 'money' | 'date' | 'month' | 'check' | 'integer'; options?: Option[]; optional?: boolean; fallback?: string }
const options = (...values: string[]): Option[] => values.map(value => [value, label(value)])
const input = (key: string, title = label(key), optional = false): Field => ({ key, label: title, optional })
const amount = (key: string, title = label(key)): Field => ({ key, label: title + ' (₹)', type: 'money', fallback: '0' })
const date = (key: string, title = label(key), optional = false): Field => ({ key, label: title, type: 'date', optional, fallback: optional ? '' : indiaDate() })
const select = (key: string, title: string, choices: Option[], optional = false): Field => ({ key, label: title, options: choices, optional })
const check = (key: string, title: string, active = false): Field => ({ key, label: title, type: 'check', fallback: String(active) })
const kindField = (...kinds: string[]) => select('kind', 'Type', options(...kinds))
const classification = () => select('classification', 'Classification', options('necessary', 'unnecessary'))

export const resources: Record<string, string> = {
  transactions: 'Transactions', accounts: 'Accounts', investments: 'Holdings', valuations: 'Valuations',
  goals: 'Goals', budgets: 'Budgets', plans: 'Plans', phases: 'Roadmap phases',
  categories: 'Categories', 'recurring-transactions': 'Recurring templates',
}
export const deletable = new Set(['transactions', 'valuations', 'goals', 'budgets'])

export function fields(resource: string, draft: Record<string, string>, snapshot: Snapshot, current?: Row): Field[] {
  const kind = draft.kind || (resource === 'transactions' ? 'expense' : 'income')
  const references = (key: string, filter: (item: Row) => boolean = () => true): Option[] =>
    (snapshot[key] || []).filter(filter).map(item => [item.id, String(item.name)])
  const accounts = (key: string, title: string, filter: (item: Row) => boolean) =>
    select(key, title, references('accounts', item => filter(item) && (!item.archived || item.id === current?.[key])))
  const category = (type: string, optional = false) =>
    select('category_id', 'Category', references('categories', item => item.kind === type && (!item.archived || item.id === current?.category_id)), optional)
  const cash = (item: Row) => item.kind !== 'investment'
  const sourceAccount = () => {
    const field = accounts('source_account_id', 'From account', kind === 'transfer' ? () => true : cash)
    const eligible = field.options || []
    const preferred = snapshot.accounts?.find(account =>
      account.kind === 'spending' && !account.archived && eligible.some(([id]) => id === account.id))
    return { ...field, fallback: preferred?.id ?? eligible[0]?.[0] }
  }
  switch (resource) {
    case 'transactions':
      return [
        { ...kindField('expense', 'income', 'transfer'), fallback: 'expense' }, amount('amount', 'Amount'), date('date'),
        ...(kind !== 'income' ? [sourceAccount()] : []),
        ...(kind !== 'expense' ? [accounts('destination_account_id', 'To account', kind === 'transfer' ? () => true : cash)] : []),
        ...(kind !== 'transfer' ? [category(kind)] : []), ...(kind === 'expense' ? [classification(), input('merchant', 'Merchant', true)] : []),
        input('description', 'Description', true),
      ]
    case 'accounts': return [input('name'), kindField('spending','cash','savings','emergency','investment'), amount('opening_balance'), date('opening_date'), check('archived','Archived')]
    case 'categories': return [input('name'), kindField('income','expense'), check('archived','Archived')]
    case 'investments': return [input('name'), kindField('mutual_fund','stock','fixed_deposit','recurring_deposit','other'), accounts('account_id','Dedicated investment account', item => item.kind === 'investment'), input('notes','Notes',true)]
    case 'valuations': return [select('investment_id','Holding',references('investments')), amount('amount','Current value'), date('date')]
    case 'goals': return [input('name'), kindField('assets','monthly_contribution','emergency'), amount('target'), date('start_date'), date('deadline')]
    case 'budgets': return [input('name'), {key:'month',label:'Month',type:'month',fallback:indiaDate().slice(0,7)}, amount('amount'), category('expense',true), check('unnecessary_only','Unnecessary spending only'), {key:'warning_percent',label:'Warning level (%)',type:'integer',fallback:'80'}]
    case 'plans': return [input('name'), date('start_date'), date('end_date'), amount('annual_target'), amount('internship_conservative','Conservative internship estimate'), amount('internship_optimistic','Optimistic internship estimate')]
    case 'phases': return [select('plan_id','Plan',references('plans')), input('name'), date('start_date'), date('end_date'), amount('monthly_savings'), amount('monthly_investments')]
    case 'recurring-transactions': return [input('name'), kindField('income','expense'), amount('amount'), category(kind), accounts('account_id','Account',cash), ...(kind==='expense'?[classification()]:[]), select('frequency','Frequency',options('monthly','weekly','yearly')), date('start_date'), date('end_date','End date',true), date('next_due_date'), check('active','Active',true)]
    default: return []
  }
}
export function initial(resource: string, snapshot: Snapshot, row?: Row, preset?: Record<string,string>) {
  const result: Record<string,string> = { ...preset }
  if (row?.kind) result.kind = String(row.kind)
  for (const field of fields(resource, result, snapshot, row)) {
    const value = row?.[field.key]
    result[field.key] = value == null ? (result[field.key] ?? field.fallback ?? '') :
      field.type === 'money' ? rupees(Number(value)) : field.type === 'month' ? String(value).slice(0,7) : String(value)
  }
  return result
}
export function payload(resource: string, draft: Record<string,string>, snapshot: Snapshot, row?: Row) {
  const result: Record<string,string | number | boolean | null> = {}
  if (resource === 'transactions') Object.assign(result, { source_account_id:null, destination_account_id:null, category_id:null, classification:null, merchant:'' })
  if (resource === 'recurring-transactions') result.classification = null
  for (const field of fields(resource,draft,snapshot,row)) {
    const value = (draft[field.key] ?? field.fallback ?? '').trim()
    if (field.type === 'money') result[field.key] = paise(value)
    else if (field.type === 'integer') result[field.key] = Number(value)
    else if (field.type === 'check') result[field.key] = value === 'true'
    else if (field.type === 'month') result[field.key] = value + '-01'
    else if (field.optional && !value && (field.options || field.type === 'date')) result[field.key] = null
    else if (field.label === 'Type' && !value) throw new Error('Choose a type')
    else result[field.key] = value
  }
  return result
}
