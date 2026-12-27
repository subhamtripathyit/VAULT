import type { Report, Snapshot } from './api'
import { rupees } from './money'

type Cell = string | number | null | undefined

function cell(value: Cell) {
  const text = String(value ?? '')
  // CSV quoting alone does not stop a spreadsheet from evaluating a formula.
  const safe = typeof value === 'string' && /^(?:[\t\r\n]|\s*[=+@-])/.test(text) &&
    !/^-\d+\.\d{2}$/.test(text) ? "'" + text : text
  return '"' + safe.replaceAll('"', '""') + '"'
}

function csv(rows: Cell[][]) {
  return rows.map(row => row.map(cell).join(',')).join('\r\n') + '\r\n'
}

export function transactionsCsv(snapshot: Snapshot) {
  const accounts = new Map((snapshot.accounts ?? []).map(row => [row.id, row.name]))
  const categories = new Map((snapshot.categories ?? []).map(row => [row.id, row.name]))
  return csv([
    ['Date', 'Type', 'Amount (INR)', 'From account', 'To account', 'Category', 'Classification', 'Merchant', 'Description', 'Transaction ID'],
    ...(snapshot.transactions ?? []).map(row => [
      String(row.date), String(row.kind), rupees(Number(row.amount)),
      String(accounts.get(String(row.source_account_id)) ?? ''),
      String(accounts.get(String(row.destination_account_id)) ?? ''),
      String(categories.get(String(row.category_id)) ?? ''),
      String(row.classification ?? ''), String(row.merchant ?? ''), String(row.description ?? ''), row.id,
    ]),
  ])
}

export function reportCsv(report: Report, period: string) {
  const totals: [string, number][] = [
    ['Income', report.income], ['Expenses', report.expenses], ['Net cash flow', report.net],
    ['Financial assets', report.assets], ['Available to spend', report.spending], ['Savings balance', report.savings],
    ['Emergency fund', report.emergency], ['Investment value', report.investments], ['Investment gain / loss to date', report.gain],
    ['Net qualifying contributions', report.contributions], ['Savings deposits', report.savings_contributions],
    ['Savings withdrawals', report.savings_withdrawals], ['Net investment contributions', report.investment_contributions],
    ['Necessary expenses', report.necessary], ['Discretionary expenses', report.unnecessary],
  ]
  return csv([
    ['Period', 'Section', 'Metric', 'Amount (INR)', 'Target (INR)', 'Percent', 'Status'],
    ...totals.map(([name, amount]) => [period, 'Totals', name, rupees(amount)]),
    ...report.categories.map(group => [period, 'Expense categories', group.name, rupees(group.amount)]),
    ...report.income_categories.map(group => [period, 'Income categories', group.name, rupees(group.amount)]),
    ...report.merchants.map(group => [period, 'Merchants', group.name, rupees(group.amount)]),
    ...report.goals.map(item => [period, 'Goals', item.name, rupees(item.current), rupees(item.target), Number(item.percent), item.status]),
    ...report.budgets.map(item => [period, 'Budgets', item.name, rupees(item.current), rupees(item.target), Number(item.percent), item.status]),
  ])
}

export function downloadCsv(filename: string, contents: string) {
  const url = URL.createObjectURL(new Blob(['\uFEFF', contents], { type: 'text/csv;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.append(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}
