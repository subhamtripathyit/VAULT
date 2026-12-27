import { expect, it } from 'vitest'
import { transactionsCsv } from './exportCsv'

it('exports exact rupees, labels and quoted fields while neutralizing spreadsheet formulas', () => {
  const data = transactionsCsv({
    accounts: [{ id:'cash', name:'Cash' }],
    categories: [{ id:'food', name:'Snacks' }],
    transactions: [{ id:'tx', amount:12550, date:'2027-01-01', kind:'expense', source_account_id:'cash',
      category_id:'food', merchant:' =SUM(1,2)', description:'He said "yes"\nThen left' }],
  })
  expect(data).toContain('"2027-01-01","expense","125.50","Cash","","Snacks"')
  expect(data).toContain('"\' =SUM(1,2)"')
  expect(data).toContain('"He said ""yes""\nThen left"')
})
