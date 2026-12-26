import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import type { Report } from './api'
import { money } from './money'

export default function Chart({report,history=false}:{report:Report;history?:boolean}){
  const series=history?[['contributions','Net contributions','#bddb83'],['savings_balance','Savings balance','#78aef1'],['investment_value','Investment value','#d8a6f2']]:[['income','Income','#bddb83'],['expenses','Expenses','#ed947e']]
  return <section className="panel"><div className="panel-head"><h2>{history?'Savings and investment history':'Income and expenses'}</h2></div>
    <div className="legend">{series.map(([key,name,color])=><span key={key}><i style={{background:color}}/>{name}</span>)}</div>
    <div className="chart"><ResponsiveContainer width="100%" height="100%" minWidth={1}><BarChart data={report.trend}>
      <CartesianGrid stroke="#30382f" vertical={false}/><XAxis dataKey="month" tickFormatter={value=>String(value).slice(5)} stroke="#a5afa2" fontSize={11}/>
      <YAxis stroke="#a5afa2" fontSize={11} tickFormatter={value=>String(Number(value)/100)} width={55}/><Tooltip formatter={value=>money(Number(value))} contentStyle={{background:'#242b24',border:'1px solid #394239'}}/>
      {series.map(([key,name,color])=><Bar key={key} dataKey={key} name={name} fill={color} radius={[3,3,0,0]} isAnimationActive={false}/>)}
    </BarChart></ResponsiveContainer></div>
  </section>
}
