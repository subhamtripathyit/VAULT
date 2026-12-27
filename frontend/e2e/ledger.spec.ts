import { expect, test } from '@playwright/test'

test('signs in and records an expense through the responsive quick-add form',async({page})=>{
  const transactions:Record<string,unknown>[]=[]
  let restoreCalls=0
  const user={id:'00000000-0000-4000-8000-000000000001',aud:'authenticated',role:'authenticated',email:'owner@example.test',app_metadata:{},user_metadata:{}}
  const responseHeaders={'access-control-allow-origin':'*','access-control-allow-headers':'*','access-control-allow-methods':'*'}
  await page.route('https://auth.vault.test/**',async route=>{
    if(route.request().method()==='OPTIONS'){await route.fulfill({status:204,headers:responseHeaders});return}
    await route.fulfill({headers:responseHeaders,json:{access_token:'fixture-token',refresh_token:'fixture-refresh',expires_in:3600,token_type:'bearer',user}})
  })
  await page.route('https://api.vault.test/**',async route=>{
    if(route.request().method()==='OPTIONS'){await route.fulfill({status:204,headers:responseHeaders});return}
    const request=route.request()
    const path=new URL(request.url()).pathname
    expect(request.headers().authorization).toBe('Bearer fixture-token')
    if(path.endsWith('/backup/preview')||path.endsWith('/backup/restore')){
      expect(request.postDataJSON()).toMatchObject({version:1})
      if(path.endsWith('/restore')){
        expect(request.headers()['backup-confirmation']).toBe('fixture-preview')
        restoreCalls++
      }
      await route.fulfill({headers:responseHeaders,json:{confirmation:'fixture-preview',current:{transactions:1},incoming:{transactions:0}}})
      return
    }
    if(path.endsWith('/transactions')){
      expect(request.headers()['idempotency-key']).toMatch(/^[0-9a-f-]{36}$/)
      const entry=request.postDataJSON()
      expect(entry).toMatchObject({kind:'expense',amount:12550,category_id:'food',source_account_id:'cash',classification:'necessary',merchant:'Campus cafe'})
      const created={...entry,id:'expense-1'}
      transactions.push(created)
      await route.fulfill({status:201,headers:responseHeaders,json:created})
      return
    }
    if(path.endsWith('/snapshot')){
      await route.fulfill({headers:responseHeaders,json:{accounts:[{id:'cash',name:'Cash',kind:'cash'}],categories:[{id:'food',name:'Food',kind:'expense'}],transactions}})
      return
    }
    const expense=transactions.length?12550:0
    await route.fulfill({headers:responseHeaders,json:{as_of:'2027-03-31',balances:{cash:300000-expense},goals:[{id:'assets',name:'2027 asset goal',current:600000-expense,target:5000000,remaining:4400000+expense,percent:'12',status:'active'}],budgets:[{id:'food',name:'March spending',current:expense,target:350000,remaining:350000-expense,percent:'3.59',status:'within budget'}],holdings:[],trend:[{month:'2027-01',income:500000,expenses:350000},{month:'2027-02',income:650000,expenses:420000},{month:'2027-03',income:380000,expenses:156500+expense}],categories:[],merchants:[],income_categories:[],phase:{name:"Build a savings base"},planned:200000,assets:600000-expense,spending:300000-expense,savings:200000,emergency:100000,investments:0,gain:0,income:380000,expenses:156500+expense,net:223500-expense,contributions:200000,necessary:126500+expense,unnecessary:30000}})
  })
  await page.setViewportSize({width:390,height:844})
  await page.goto('/')
  await page.getByLabel('Email').fill(user.email)
  await page.getByLabel('Password').fill('fixture-password')
  await page.getByRole('button',{name:'Sign in',exact:true}).click()
  await expect(page.getByRole('heading',{name:'Overview',exact:true})).toBeVisible()
  await page.getByLabel('Reporting month').fill('2027-03')
  await page.getByRole('button',{name:'+ Transaction',exact:true}).click()
  const dialog=page.getByRole('dialog')
  await dialog.getByLabel('Amount (₹)').fill('125.50')
  await dialog.getByLabel('Date',{exact:true}).fill('2027-03-27')
  await expect(dialog.getByLabel('From account')).toHaveValue('cash')
  await expect(dialog.getByLabel('From account').locator('option')).toHaveCount(1)
  await dialog.getByLabel('Category').selectOption('food')
  await dialog.getByLabel('Classification').selectOption('necessary')
  await dialog.getByLabel('Merchant').fill('Campus cafe')
  await dialog.getByRole('button',{name:'Save'}).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByText('Campus cafe')).toBeVisible()
  await expect(page.getByText('−₹125.50',{exact:true})).toBeVisible()
  if(process.env.VAULT_CAPTURE_PREVIEW){
    await page.setViewportSize({width:1440,height:1050})
    await expect(page.getByRole('heading',{name:'Income and expenses'})).toBeVisible()
    await page.screenshot({path:'../../vault-dashboard-preview.png', fullPage:true})
    await page.setViewportSize({width:390,height:844})
  }
  await page.getByRole('button',{name:'Transactions',exact:true}).click()
  await page.getByLabel('Merchant').fill('unmatched')
  await expect(page.getByText('No transactions to show.')).toBeVisible()
  await page.getByText('More',{exact:true}).click()
  await page.getByRole('button',{name:'Settings',exact:true}).click()
  await page.getByLabel('Preview a VAULT backup').setInputFiles({
    name:'vault-fixture.json',mimeType:'application/json',buffer:Buffer.from('{"version":1}'),
  })
  const restore=page.getByRole('button',{name:'Restore backup'})
  await expect(restore).toBeDisabled()
  expect(restoreCalls).toBe(0)
  await page.getByLabel('I want to replace my current records').check()
  await restore.click()
  await expect.poll(()=>restoreCalls).toBe(1)
})
