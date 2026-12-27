import { useState } from 'react'
import type { ChangeEvent } from 'react'
import { api } from './api'

type Backup = { version:number; created_at:string; records:Record<string,unknown[]> }
type Preview = { current:Record<string,number>; incoming:Record<string,number>; confirmation:string }
const limit = 8 * 1024 * 1024

export default function BackupPanel({token,owner,onRestored}:{token:string;owner:string;onRestored:()=>void}) {
  const storageKey='vault:last-backup:'+owner
  const [last,setLast]=useState(()=>{
    try { return localStorage.getItem(storageKey) } catch { return null }
  })
  const [raw,setRaw]=useState('')
  const [preview,setPreview]=useState<Preview|null>(null)
  const [confirmed,setConfirmed]=useState(false)
  const [busy,setBusy]=useState(false)
  const [error,setError]=useState('')
  const [message,setMessage]=useState('')
  const begin=()=>{setBusy(true);setError('');setMessage('')}
  const fail=(error:unknown)=>setError(error instanceof Error ? error.message : 'Could not complete backup operation.')

  async function download() {
    begin()
    try {
      const backup=await api<Backup>(token,'backup')
      const url=URL.createObjectURL(new Blob([JSON.stringify(backup,null,2)],{type:'application/json'}))
      const link=document.createElement('a')
      link.href=url
      link.download='vault-backup-'+backup.created_at.slice(0,10)+'.json'
      document.body.append(link)
      link.click()
      link.remove()
      window.setTimeout(()=>URL.revokeObjectURL(url),1000)
      setLast(backup.created_at)
      try { localStorage.setItem(storageKey,backup.created_at) } catch { /* Download still works with storage disabled. */ }
      setMessage('Backup downloaded. Store it somewhere private.')
    } catch(error){fail(error)} finally{setBusy(false)}
  }

  async function inspect(event:ChangeEvent<HTMLInputElement>){
    const file=event.target.files?.[0]
    event.target.value=''
    if(!file)return
    setPreview(null);setRaw('');setConfirmed(false);begin()
    try{
      if(file.size>limit)throw new Error('Choose a backup smaller than 8 MiB.')
      const data=await file.text()
      const result=await api<Preview>(token,'backup/preview',{method:'POST',body:data})
      setPreview(result);setRaw(data)
    }catch(error){fail(error)}finally{setBusy(false)}
  }

  async function restore(){
    if(!confirmed||!preview||busy)return
    begin()
    try{
      await api<Preview>(token,'backup/restore',{method:'POST',body:raw,headers:{'Backup-Confirmation':preview.confirmation}})
      setPreview(null);setRaw('');setConfirmed(false)
      setMessage('Backup restored. Your dashboard is updating.')
      onRestored()
    }catch(error){fail(error);setConfirmed(false)}finally{setBusy(false)}
  }

  return <section className="panel" aria-labelledby="backup-title">
    <div className="panel-head"><h2 id="backup-title">Backup and recovery</h2><button disabled={busy} onClick={()=>void download()}>Download JSON backup</button></div>
    <p className="muted">Last download on this browser: {last ? new Date(last).toLocaleString('en-IN',{timeZone:'Asia/Kolkata'}) : 'None yet'}</p>
    <label>Preview a VAULT backup<input type="file" accept=".json,application/json" disabled={busy} onChange={event=>void inspect(event)}/></label>
    {preview&&<div>
      <h3>Review replacement</h3>
      <p>Restoring replaces your current financial records with this backup. Download a fresh backup first if you want to keep the current records.</p>
      <table><thead><tr><th scope="col">Records</th><th scope="col">Current</th><th scope="col">Backup</th></tr></thead>
        <tbody>{Object.entries(preview.incoming).map(([name,count])=><tr key={name}><th scope="row">{name.replaceAll('_',' ')}</th><td>{preview.current[name]}</td><td>{count}</td></tr>)}</tbody>
      </table>
      <label className="checkbox"><input type="checkbox" checked={confirmed} disabled={busy} onChange={event=>setConfirmed(event.target.checked)}/>I want to replace my current records</label>
      <button className="danger" disabled={!confirmed||busy} onClick={()=>void restore()}>Restore backup</button>
    </div>}
    {busy&&<p role="status">Working…</p>}
    {error&&<p className="error" role="alert">{error}</p>}
    {message&&<p role="status">{message}</p>}
  </section>
}
