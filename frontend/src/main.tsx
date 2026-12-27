import { StrictMode, Suspense, lazy, useEffect, useRef, useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import type { Session } from '@supabase/supabase-js'

import { api, supabase } from './api'
import type { Group, Metric, Report, Row, Snapshot } from './api'
import { fields, initial, payload, resources, deletable } from './forms'
import { indiaDate, label, money, paise } from './money'
import { downloadCsv, reportCsv, transactionsCsv } from './exportCsv'
import BackupPanel from './BackupPanel'
import './style.css'

const Chart = lazy(() => import('./Chart'))

const nav = [
  ['Overview','◈'],['Transactions','↔'],['Accounts','▤'],['Investments','↗'],
  ['Budgets','◉'],['Planning','◎'],['Reports','▥'],['Settings','⚙'],
] as const
type Section = typeof nav[number][0]
type Editor = { resource:string; row?:Row; preset?:Record<string,string> }
const errorText = (error: unknown) => error instanceof Error ? error.message : 'Something went wrong'

function App() {
  const [session,setSession] = useState<Session | null>(null)
  const [ready,setReady] = useState(!supabase)
  const [error,setError] = useState('')
  const [busy,setBusy] = useState(false)
  useEffect(() => {
    if (!supabase) return
    const {data:{subscription}} = supabase.auth.onAuthStateChange((_event,next) => {
      setSession(next); setReady(true)
    })
    return () => subscription.unsubscribe()
  },[])
  async function signIn(event:FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!supabase) return
    setBusy(true);setError('')
    const data = new FormData(event.currentTarget)
    try {
      const {error} = await supabase.auth.signInWithPassword({email:String(data.get('email')),password:String(data.get('password'))})
      if (error) throw error
    } catch(error) {setError(errorText(error))}
    finally {setBusy(false)}
  }
  if (!ready) return <main className="login"><p role="status">Restoring your session…</p></main>
  if (session) return <Workspace session={session} />
  return <main className="login"><div className="login-card panel">
    <Brand/><h1>Sign in to VAULT</h1><p className="muted">Your private finance workspace.</p>
    {supabase ? <form onSubmit={signIn}>
      <label>Email<input type="email" name="email" autoComplete="username" required /></label>
      <label>Password<input type="password" name="password" autoComplete="current-password" required /></label>
      <button className="primary" disabled={busy}>{busy?'Signing in…':'Sign in'}</button>
    </form> : <p role="status">Add the Supabase URL and publishable key to the frontend environment to enable sign-in.</p>}
    {error&&<p role="alert" className="error">{error}</p>}
  </div></main>
}

function Brand(){return <div className="brand"><span aria-hidden="true">V</span><strong>VAULT</strong></div>}

function Workspace({session}:{session:Session}) {
  const token=session.access_token
  const [section,setSection]=useState<Section>('Overview')
  const [month,setMonth]=useState(indiaDate().slice(0,7))
  const [period,setPeriod]=useState('month')
  const [snapshot,setSnapshot]=useState<Snapshot|null>(null)
  const [report,setReport]=useState<Report|null>(null)
  const [annual,setAnnual]=useState<Report|null>(null)
  const [editor,setEditor]=useState<Editor|null>(null)
  const [error,setError]=useState('')
  const [loading,setLoading]=useState(true)
  const [version,setVersion]=useState(0)
  const [pending,setPending]=useState('')
  const [confirmDelete,setConfirmDelete]=useState<{resource:string;row:Row}|null>(null)
  const deleteKey=useRef('')
  const reload=()=>setVersion(n=>n+1)
  useEffect(()=>{
    const controller=new AbortController()
    const request={signal:controller.signal}
    setLoading(true);setError('')
    Promise.all([
      api<Snapshot>(token,'snapshot',request),
      api<Report>(token,'dashboard?month='+encodeURIComponent(month),request),
    ]).then(([data,overview])=>{
      if(!controller.signal.aborted){setSnapshot(data);setReport(overview)}
    }).catch(error=>{if(!controller.signal.aborted)setError(errorText(error))})
      .finally(()=>{if(!controller.signal.aborted)setLoading(false)})
    return ()=>controller.abort()
  },[token,month,version])

  const showAnnual=section==='Reports'&&period==='year'
  useEffect(()=>{
    if(!showAnnual)return
    const controller=new AbortController()
    setAnnual(null)
    api<Report>(token,'reports?period=year&month='+encodeURIComponent(month),{signal:controller.signal})
      .then(data=>{if(!controller.signal.aborted)setAnnual(data)})
      .catch(error=>{if(!controller.signal.aborted)setError(errorText(error))})
    return ()=>controller.abort()
  },[token,month,showAnnual,version])

  const create=(resource:string,preset?:Record<string,string>)=>setEditor({resource,preset})
  const edit=(resource:string,row:Row)=>setEditor({resource,row})
  const rows=(resource:string)=>snapshot?.[resource==='recurring-transactions'?'recurring_transactions':resource]||[]
  async function confirmOccurrence(row:Row) {
    setPending(row.id);setError('')
    try {
      await api(token,'recurring-transactions/'+row.id+'/confirm',{method:'POST',body:JSON.stringify({date:row.next_due_date})})
      reload()
    } catch(error) {setError(errorText(error))}
    finally {setPending('')}
  }
  async function remove() {
    if(!confirmDelete)return
    const {resource,row}=confirmDelete
    setPending(row.id);setError('')
    try {
      await api(token,resource+'/'+row.id,{method:'DELETE',headers:{'Idempotency-Key':deleteKey.current}})
      setConfirmDelete(null);reload()
    } catch(error) {setError(errorText(error))}
    finally {setPending('')}
  }
  const list=(resource:string,render:(row:Row)=>ReactNode)=>{
    const items=rows(resource)
    return <Panel title={resources[resource]} action={<button onClick={()=>create(resource)}>+ Add</button>}>
      {items.length?items.map(row=><div className="record" key={row.id}>
        <div>{render(row)}</div>
        <div className="actions"><button onClick={()=>edit(resource,row)}>Edit</button>
        {deletable.has(resource)&&<button className="danger" onClick={()=>{deleteKey.current=crypto.randomUUID();setConfirmDelete({resource,row})}}>Delete</button>}</div>
      </div>):<Empty text="Nothing recorded yet."/>}
    </Panel>
  }
  const metricList=(metrics:Metric[],empty:string)=> metrics.length ? metrics.map(metric=><Progress key={metric.id} metric={metric}/>):<Empty text={empty}/>
  const dates=(row:Row)=> <small>{row.start_date} → {row.end_date ?? row.deadline}</small>
  const named=(row:Row,detail:ReactNode)=> <><strong>{row.name}</strong><small>{detail}</small></>
  const visibleReport=section==='Reports'&&period==='year'?annual:report
  return <div className="workspace">
    <aside><Brand/><nav className="desktop-nav" aria-label="Main navigation">{nav.map(([item,icon])=>
      <button key={item} aria-current={section===item?'page':undefined} onClick={()=>setSection(item)}><span aria-hidden="true">{icon}</span>{item}</button>)}</nav>
      <nav className="mobile-nav" aria-label="Mobile navigation">
        {nav.slice(0,4).map(([item,icon])=><button key={item} aria-current={section===item?'page':undefined} onClick={()=>setSection(item)}><span aria-hidden="true">{icon}</span>{item}</button>)}
        <details><summary>More</summary><div>{nav.slice(4).map(([item])=><button key={item} aria-current={section===item?'page':undefined} onClick={event=>{setSection(item);event.currentTarget.closest('details')?.removeAttribute('open')}}>{item}</button>)}</div></details>
      </nav>
      <button className="signout" onClick={()=>void supabase?.auth.signOut().then(({error})=>{if(error)setError(error.message)})}>Sign out</button>
    </aside>
    <main id="workspace">
      <header className="page-head"><div><p className="eyebrow">PERSONAL FINANCE</p><h1>{section}</h1></div>
        <div className="actions"><label className="period"><span className="sr-only">Reporting month</span><input aria-label="Reporting month" type="month" value={month} onChange={event=>{if(event.target.value)setMonth(event.target.value)}}/></label>
        <button className="primary" disabled={!snapshot} onClick={()=>create('transactions')}>+ Transaction</button></div>
      </header>
      {error&&<div className="error notice" role="alert">{error} <button onClick={reload}>Retry</button></div>}
      {loading&&<p role="status" className="muted">Loading financial records…</p>}
      {section==='Settings'&&snapshot&&<BackupPanel token={token} owner={session.user.id} onRestored={reload}/>}
      {!loading&&snapshot&&report&&<>
        {section==='Overview'&&<>
          <div className="summary"><div className="panel hero"><span>Total financial assets</span><strong>{money(report.assets)}</strong><small>Balance as of {report.as_of}</small></div>
            <Stat title="Available to spend" value={report.spending}/><Stat title="Savings" value={report.savings}/><Stat title="Investments" value={report.investments}/><Stat title="Emergency fund" value={report.emergency}/></div>
          <div className="stats"><Stat title="Monthly income" value={report.income}/><Stat title="Monthly expenses" value={report.expenses}/><Stat title="Monthly net cash flow" value={report.net}/><Stat title="Investment gain / loss" value={report.gain}/></div>
          <div className="grid2"><Suspense fallback={<p role="status">Loading chart…</p>}><Chart report={report}/></Suspense><Panel title="Goals">{metricList(report.goals,'Create a goal in Planning.')}</Panel>
            <Panel title="Spending this month"><Groups entries={[{name:'Necessary',amount:report.necessary},{name:'Unnecessary',amount:report.unnecessary}]}/>{metricList(report.budgets,'No budgets for this month.')}</Panel>
            <Panel title="Financial roadmap">{report.phase?<><strong>{report.phase.name}</strong><p>{money(report.contributions)} of {money(report.planned)} contributed this month</p></>:<Empty text="No phase is scheduled for this month."/>}</Panel></div>
          <Panel title="Recent transactions"><TransactionList rows={rows('transactions').slice(0,5)} snapshot={snapshot} edit={row=>edit('transactions',row)}/></Panel>
        </>}
        {section==='Transactions'&&<><div className="actions transfer"><button onClick={()=>downloadCsv('vault-transactions.csv',transactionsCsv(snapshot))}>Export all transactions</button></div><TransactionPanel rows={rows('transactions')} snapshot={snapshot} edit={row=>edit('transactions',row)} remove={row=>{deleteKey.current=crypto.randomUUID();setConfirmDelete({resource:'transactions',row})}}/></>}
        {section==='Accounts'&&<>
          <div className="stats"><Stat title="Savings balance" value={report.savings}/><Stat title="Emergency fund" value={report.emergency}/><Stat title="Monthly savings deposits" value={report.savings_contributions}/><Stat title="Monthly savings withdrawals" value={report.savings_withdrawals}/></div>
          <div className="actions transfer"><button onClick={()=>create('transactions',{kind:'transfer'})}>Transfer funds</button></div>
          {list('accounts',row=>named(row,<>{label(String(row.kind))} · {row.archived?'Archived · ':''}{row.kind==='investment'?'Net ledger balance ':''}{money(report.balances[row.id]||0)}</>))}
          <Panel title="Savings and emergency activity"><TransactionList rows={rows('transactions').filter(row=>rows('accounts').some(a=>['savings','emergency'].includes(String(a.kind))&&(a.id===row.source_account_id||a.id===row.destination_account_id))).slice(0,20)} snapshot={snapshot} edit={row=>edit('transactions',row)}/></Panel>
        </>}
        {section==='Investments'&&<>
          <div className="stats"><Stat title="Current value" value={report.investments}/><Stat title="Total gain / loss" value={report.gain}/><Stat title="Monthly net contributions" value={report.investment_contributions}/></div>
          <div className="actions transfer"><button onClick={()=>create('accounts',{kind:'investment'})}>+ Investment account</button><button onClick={()=>create('transactions',{kind:'transfer'})}>Record contribution or withdrawal</button></div>
          {list('investments',row=>{
            const h=report.holdings.find(item=>item.id===row.id)
            return named(row,<>{label(String(row.kind))} · {money(h?.value||0)} current · {money(h?.contributions||0)} contributed · {money(h?.withdrawals||0)} withdrawn · {h?.unrealized==null?'Cost basis unavailable':money(h.unrealized)+' unrealized'}</>)
          })}
          {list('valuations',row=>named({...row,name:rows('investments').find(item=>item.id===row.investment_id)?.name||'Holding'},<>{row.date} · {money(Number(row.amount))}</>))}
          <Panel title="Investment transfers"><TransactionList rows={rows('transactions').filter(row=>rows('accounts').some(a=>a.kind==='investment'&&(a.id===row.source_account_id||a.id===row.destination_account_id))).slice(0,20)} snapshot={snapshot} edit={row=>edit('transactions',row)}/></Panel>
          <Projection token={token}/>
        </>}
        {section==='Budgets'&&<><Panel title="Monthly utilization">{metricList(report.budgets,'No budgets for this month.')}</Panel>{list('budgets',row=>named(row,<>{row.month} · {money(Number(row.amount))} · Warn at {row.warning_percent}%</>))}</>}
        {section==='Planning'&&<>
          <Panel title="Goal progress">{metricList(report.goals,'No goals yet.')}</Panel>
          {list('goals',row=>named(row,<>{money(Number(row.target))} · {dates(row)}</>))}
          <div className="stats"><Stat title="Planned through selected month" value={report.planned_cumulative}/><Stat title="Contributed through selected month" value={report.actual_cumulative}/></div>
          {list('plans',row=>named(row,<>{money(Number(row.annual_target))} asset target · {dates(row)} · Internship scenarios {money(Number(row.internship_conservative))}–{money(Number(row.internship_optimistic))}</>))}
          {list('phases',row=>named(row,<>{dates(row)} · {money(Number(row.monthly_savings))} savings and {money(Number(row.monthly_investments))} investing per month</>))}
          <Panel title="Internship scenarios"><p className="muted">These planning estimates are editable in each plan and excluded from your balances.</p></Panel>
        </>}
        {section==='Reports'&&<>
          <div className="actions transfer"><label>Report period<select value={period} onChange={event=>setPeriod(event.target.value)}><option value="month">Selected month</option><option value="year">Selected year</option></select></label></div>
          {!visibleReport&&<p role="status" className="muted">Loading annual report…</p>}{visibleReport&&<><div className="actions transfer"><button onClick={()=>{
            const selectedPeriod=period==='year'?month.slice(0,4):month
            downloadCsv('vault-report-'+selectedPeriod+'.csv',reportCsv(visibleReport,selectedPeriod))
          }}>Export report CSV</button></div><div className="stats"><Stat title="Income" value={visibleReport.income}/><Stat title="Expenses" value={visibleReport.expenses}/><Stat title="Net cash flow" value={visibleReport.net}/><Stat title="Investment gain / loss to date" value={visibleReport.gain}/><Stat title="Net savings contributions" value={visibleReport.savings_contributions-visibleReport.savings_withdrawals}/><Stat title="Net investment contributions" value={visibleReport.investment_contributions}/></div>
          <div className="grid2"><Suspense fallback={<p role="status">Loading charts…</p>}><Chart report={visibleReport}/><Chart report={visibleReport} history/></Suspense>
            <Panel title="Expense categories"><Groups entries={visibleReport.categories}/></Panel><Panel title="Income sources"><Groups entries={visibleReport.income_categories}/></Panel>
            <Panel title="Merchant spending"><Groups entries={visibleReport.merchants}/></Panel><Panel title="Spending classification"><Groups entries={[{name:'Necessary',amount:visibleReport.necessary},{name:'Unnecessary',amount:visibleReport.unnecessary}]}/></Panel>
            <Panel title="Budget performance">{metricList(visibleReport.budgets,'No budgets for this period.')}</Panel><Panel title="Goal progress">{metricList(visibleReport.goals,'No goals yet.')}</Panel></div></>}
        </>}
        {section==='Settings'&&<>
          <Panel title="Due recurring transactions">{rows('recurring-transactions').filter(row=>row.active&&String(row.next_due_date)<=indiaDate()&&(!row.end_date||String(row.next_due_date)<=String(row.end_date))).map(row=><div className="record" key={row.id}>
            <div>{named(row,<>{row.next_due_date} · {money(Number(row.amount))}</>)}</div><button disabled={!!pending} onClick={()=>void confirmOccurrence(row)}>Confirm</button>
          </div>)}{!rows('recurring-transactions').some(row=>row.active&&String(row.next_due_date)<=indiaDate()&&(!row.end_date||String(row.next_due_date)<=String(row.end_date)))&&<Empty text="No recurring transactions are due."/>}</Panel>
          {list('recurring-transactions',row=>named(row,<>{label(String(row.frequency))} · {row.active?'Active':'Paused'} · next {row.next_due_date}</>))}
          {list('categories',row=>named(row,<>{label(String(row.kind))}{row.archived?' · Archived':''}</>))}
          <Panel title="Session"><p>{session.user.email}</p><button onClick={()=>void supabase?.auth.signOut().then(({error})=>{if(error)setError(error.message)})}>Sign out</button></Panel>
        </>}
      </>}
    </main>
    {editor&&snapshot&&<RecordEditor editor={editor} snapshot={snapshot} token={token} close={()=>setEditor(null)} saved={()=>{setEditor(null);reload()}}/>}
    {confirmDelete&&<Modal title="Delete this record?" close={()=>!pending&&setConfirmDelete(null)}><p>This updates any affected balances and reports.</p>{error&&<p className="error" role="alert">{error}</p>}<div className="actions"><button disabled={!!pending} onClick={()=>setConfirmDelete(null)}>Cancel</button><button disabled={!!pending} className="danger" onClick={()=>void remove()}>Delete record</button></div></Modal>}
  </div>
}

function Panel({title,children,action}:{title:string;children:ReactNode;action?:ReactNode}){
  return <section className="panel"><div className="panel-head"><h2>{title}</h2>{action}</div>{children}</section>
}
function Stat({title,value}:{title:string;value:number}){return <div className="panel stat"><span>{title}</span><strong className={value<0?'error':''}>{money(value)}</strong></div>}
function Empty({text}:{text:string}){return <p className="empty">{text}</p>}
function Progress({metric}:{metric:Metric}){
  return <div className="progress"><div><strong>{metric.name}</strong><span>{metric.percent}%</span></div>
    <progress value={Math.min(100,Math.max(0,Number(metric.percent)))} max={100} aria-label={metric.name}/>
    <small>{money(metric.current)} of {money(metric.target)} · {metric.remaining<0?money(-metric.remaining)+' over':money(metric.remaining)+' remaining'}{metric.status?' · '+metric.status:''}</small>
  </div>
}
function Groups({entries}:{entries:Group[]}){
  return entries.length?<>{entries.map(item=><div className="record" key={item.name}><span>{item.name}</span><strong>{money(item.amount)}</strong></div>)}</>:<Empty text="No activity this period."/>
}
function TransactionPanel({rows,snapshot,edit,remove}:{rows:Row[];snapshot:Snapshot;edit:(r:Row)=>void;remove:(r:Row)=>void}){
  const [filter,setFilter]=useState<Record<string,string>>({})
  const [page,setPage]=useState(0)
  const update=(key:string,value:string)=>{setFilter({...filter,[key]:value});setPage(0)}
  const filtered=rows.filter(row=>
    (!filter.kind||row.kind===filter.kind)&&(!filter.category||row.category_id===filter.category)&&
    (!filter.from||String(row.date)>=filter.from)&&(!filter.to||String(row.date)<=filter.to)&&
    (!filter.classification||row.classification===filter.classification)&&
    (!filter.merchant||String(row.merchant).toLowerCase().includes(filter.merchant.toLowerCase()))&&
    (!filter.min||Number(row.amount)>=Number(filter.min)*100)&&(!filter.max||Number(row.amount)<=Number(filter.max)*100))
  const last=Math.max(0,Math.ceil(filtered.length/25)-1)
  const visible=Math.min(page,last)
  return <Panel title="Transaction history"><div className="filters">
    <label>Type<select value={filter.kind||''} onChange={event=>update('kind',event.target.value)}><option value="">All types</option>{['income','expense','transfer'].map(k=><option key={k} value={k}>{label(k)}</option>)}</select></label>
    <label>Category<select value={filter.category||''} onChange={event=>update('category',event.target.value)}><option value="">All categories</option>{(snapshot.categories||[]).map(c=><option key={c.id} value={c.id}>{c.name}</option>)}</select></label>
    <label>Classification<select value={filter.classification||''} onChange={event=>update('classification',event.target.value)}><option value="">All spending</option><option value="necessary">Necessary</option><option value="unnecessary">Unnecessary</option></select></label>
    <label>Merchant<input value={filter.merchant||''} onChange={event=>update('merchant',event.target.value)}/></label>
    {[['from','From'],['to','Through'],['min','Minimum (₹)'],['max','Maximum (₹)']].map(([key,title])=><label key={key}>{title}<input type={key==='from'||key==='to'?'date':'number'} min={key==='min'||key==='max'?0:undefined} step="0.01" value={filter[key]||''} onChange={event=>update(key,event.target.value)}/></label>)}
  </div><TransactionList rows={filtered.slice(visible*25,visible*25+25)} snapshot={snapshot} edit={edit} remove={remove}/>
    {last>0&&<div className="actions"><button disabled={visible===0} onClick={()=>setPage(visible-1)}>Previous</button><span>{visible+1} / {last+1}</span><button disabled={visible===last} onClick={()=>setPage(visible+1)}>Next</button></div>}
  </Panel>
}
function TransactionList({rows,snapshot,edit,remove}:{rows:Row[];snapshot:Snapshot;edit:(r:Row)=>void;remove?:(r:Row)=>void}){
  if (!rows.length)return <Empty text="No transactions to show."/>
  const name=(group:string,id:Row[string])=>snapshot[group]?.find(row=>row.id===id)?.name
  return <>{rows.map(row=><div className="record transaction" key={row.id}><div>
    <strong>{row.merchant||name('categories',row.category_id)||label(String(row.kind))}</strong>
    <small>{[row.date, name('accounts',row.source_account_id),name('accounts',row.destination_account_id),row.classification,row.description].filter(Boolean).join(' · ')}</small></div>
    <strong className={row.kind==='expense'?'error':row.kind==='income'?'positive':''}>{row.kind==='expense'?'−':row.kind==='income'?'+':''}{money(Number(row.amount))}</strong>
    <div className="actions"><button onClick={()=>edit(row)}>Edit</button>{remove&&<button className="danger" onClick={()=>remove(row)}>Delete</button>}</div>
  </div>)}</>
}

function Modal({title,children,close}:{title:string;children:ReactNode;close:()=>void}){
  const dialog=useRef<HTMLDialogElement>(null)
  useEffect(()=>{const element=dialog.current;element?.showModal();return ()=>element?.close()},[])
  return <dialog ref={dialog} onCancel={event=>{event.preventDefault();close()}} aria-label={title}><div className="panel-head"><h2>{title}</h2><button type="button" onClick={close} aria-label="Close dialog">×</button></div>{children}</dialog>
}
function RecordEditor({editor,snapshot,token,close,saved}:{editor:Editor;snapshot:Snapshot;token:string;close:()=>void;saved:()=>void}){
  const {resource,row,preset}=editor
  const [draft,setDraft]=useState(()=>initial(resource,snapshot,row,preset))
  const [busy,setBusy]=useState(false)
  const [error,setError]=useState('')
  const attempt=useRef<{body:string;key:string}|null>(null)
  async function submit(event:FormEvent) {
    event.preventDefault()
    if(busy)return
    setBusy(true);setError('')
    try{
      const body=JSON.stringify(payload(resource,draft,snapshot,row))
      if(attempt.current?.body!==body)attempt.current={body,key:crypto.randomUUID()}
      await api(token,resource+(row?'/'+row.id:''),{method:row?'PUT':'POST',body,headers:{'Idempotency-Key':attempt.current.key}})
      saved()
    }catch(error){setError(errorText(error))}
    finally{setBusy(false)}
  }
  const schema=fields(resource,draft,snapshot,row)
  const change=(key:string,value:string)=>setDraft(previous=>{
    if(key==='kind'&&previous.kind!==value){
      const next={...previous,kind:value,category_id:'',destination_account_id:'',classification:''}
      delete (next as Record<string,string>).source_account_id
      return next
    }
    return {...previous,[key]:value}
  })
  return <Modal title={(row?'Edit ':'Add ')+resources[resource].toLowerCase()} close={()=>!busy&&close()}>
    <form onSubmit={submit} className="editor">
      {schema.map(field=>{
        const value=draft[field.key]??field.fallback??''
        const immutable=!!row&&((['accounts','categories'].includes(resource)&&field.key==='kind')||(resource==='investments'&&field.key==='account_id'))
        return <label key={field.key} className={field.type==='check'?'checkbox':''}>{field.label}
          {field.options?<select value={value} disabled={immutable} required={!field.optional} onChange={event=>change(field.key,event.target.value)}>
            {field.optional ? <option value="">Any</option> : !(field.key==='source_account_id'&&field.options.length) &&
              <option value="" disabled hidden={field.options.length>0}>
                {field.options.length ? 'Select '+field.label.toLowerCase() :
                  field.key==='category_id' ? 'No categories available' :
                  field.key==='source_account_id' ? 'No eligible accounts' : 'No options available'}
              </option>}
            {field.options.map(([key,name])=><option key={key} value={key}>{name}</option>)}</select>:
          field.type==='check'?<input type="checkbox" checked={value==='true'} onChange={event=>change(field.key,String(event.target.checked))}/>:
          <input value={value} required={!field.optional} type={field.type==='integer'?'number':field.type==='date'||field.type==='month'?field.type:'text'} inputMode={field.type==='money'?'decimal':undefined} min={field.type==='integer'?1:undefined} max={field.type==='integer'?99:undefined} onChange={event=>change(field.key,event.target.value)} />}
        </label>
      })}
      {error&&<p className="error" role="alert">{error}</p>}
      <div className="actions"><button type="button" disabled={busy} onClick={close}>Cancel</button><button className="primary" disabled={busy}>{busy?'Saving…':'Save'}</button></div>
    </form>
  </Modal>
}
function Projection({token}:{token:string}){
  const [result,setResult]=useState<{contributed:number;future:number;profit:number;assumption:string}|null>(null)
  const [error,setError]=useState('')
  async function calculate(event:FormEvent<HTMLFormElement>){
    event.preventDefault()
    const data=new FormData(event.currentTarget)
    setError('');setResult(null)
    try{setResult(await api(token,'projection',{method:'POST',body:JSON.stringify({initial:paise(String(data.get('initial'))),monthly:paise(String(data.get('monthly'))),annual_rate:String(data.get('rate')),months:Number(data.get('months'))})}))}
    catch(error){setError(errorText(error))}
  }
  return <Panel title="Investment calculator"><form onSubmit={calculate} className="filters">
    <label>Initial amount (₹)<input name="initial" inputMode="decimal" defaultValue="0" required/></label>
    <label>Monthly amount (₹)<input name="monthly" inputMode="decimal" defaultValue="1000" required/></label>
    <label>Assumed annual return (%)<input name="rate" type="number" step="0.01" defaultValue="7" required/></label>
    <label>Months<input name="months" type="number" min="1" max="600" defaultValue="12" required/></label>
    <button className="primary">Calculate</button>
  </form>{error&&<p role="alert" className="error">{error}</p>}
  {result&&<><div className="stats"><Stat title="Total contributions" value={result.contributed}/><Stat title="Estimated future value" value={result.future}/><Stat title="Estimated return" value={result.profit}/></div><p className="muted">{result.assumption}</p></>}</Panel>
}
createRoot(document.getElementById('root')!).render(<StrictMode><App/></StrictMode>)
