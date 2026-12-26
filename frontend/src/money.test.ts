import { describe, expect, it } from 'vitest'
import { money, paise } from './money'
import { initial, payload } from './forms'

describe('ledger forms', () => {
  it('converts rupees without decimal float drift', () => {
    expect(paise('1000.01')).toBe(100001)
    expect(money(12345678)).toBe('₹1,23,456.78')
    expect(() => paise('-0.01')).toThrow()
    expect(() => paise('1.001')).toThrow()
  })
  it('clears expense fields when changing to a transfer', () => {
    const draft = initial('transactions', {})
    const record = payload('transactions', {
      ...draft, kind:'transfer', amount:'500.30', source_account_id:'a', destination_account_id:'b',
      category_id:'old', classification:'necessary', merchant:'Old'
    }, {})
    expect(record).toMatchObject({kind:'transfer',amount:50030,source_account_id:'a',
      destination_account_id:'b',category_id:null,classification:null,merchant:''})
  })
})
