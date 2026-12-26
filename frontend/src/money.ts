const formatter = new Intl.NumberFormat('en-IN', { style: 'currency', currency: 'INR' })
export const money = (paise: number) => formatter.format(paise / 100)
export const rupees = (paise: number) => (paise / 100).toFixed(2)
export function paise(value: string): number {
  if (!/^\d{1,11}(\.\d{1,2})?$/.test(value)) throw new Error('Enter rupees with up to two decimal places')
  const [whole, fraction = ''] = value.split('.')
  const result = Number(whole) * 100 + Number(fraction.padEnd(2, '0'))
  if (result > 1_000_000_000_000) throw new Error('Amount is too large')
  return result
}
export const indiaDate = () => new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Kolkata' }).format(new Date())
export const label = (value: string) => value.replaceAll('_', ' ').replace(/^./, part => part.toUpperCase())
