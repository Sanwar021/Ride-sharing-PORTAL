import {chromium} from 'playwright'
import fs from 'node:fs'
import assert from 'node:assert/strict'
const out='docs/screenshots/release'
fs.mkdirSync(out,{recursive:true})
const browser=await chromium.launch({channel:'chrome'})
const results=[],issues=[]
async function review(port,role,label,routes){
 const page=await browser.newPage()
 page.setDefaultTimeout(12000)
 const base='http://127.0.0.1:'+port
 page.on('pageerror',e=>issues.push([role,e.name]))
 page.on('response',r=>{if(r.status()>=400)issues.push([role,new URL(r.url()).hostname,r.status()])})
 await page.goto(base)
 if(role==="customer")await page.getByRole('link',{name:'Sign in',exact:true}).first().click()
 await page.getByRole('button',{name:label}).click()
 await page.getByRole('button',{name:/Sign In to ANDIAMO/}).click()
 await page.locator('main').waitFor()
 for(const route of routes){
  if(route.startsWith('/'))await page.goto(base+route)
  else if(route)await page.getByRole('tab',{name:new RegExp(route)}).click()
  await page.locator('main').waitFor()
  await page.waitForTimeout(350)
  for(const theme of ['light','dark']){
   const toggle=page.getByRole('button',{name:'Switch to '+theme+' mode'})
   if(await toggle.count())await toggle.click()
   for(const [width,height] of [[390,844],[768,1024],[1440,900]]){
    await page.setViewportSize({width,height})
    await page.waitForTimeout(300)
    const id=[role,route.replace(/\W/g,'')||'home',theme,width].join('-')
    const over=await page.evaluate(()=>document.documentElement.scrollWidth-innerWidth)
    results.push({id,over})
    if(over>1)issues.push([id,over])
    if(over>1||route===routes[0]||route==='/parcels')await page.screenshot({path:out+'/'+id+'.png',animations:'disabled'})
   }
  }
 }
 if(role==='customer')for(const mode of ['car','bike']){
  await page.goto(base+'/rides?type='+mode)
  const quote=page.waitForResponse(r=>r.url().endsWith('/rides/estimate')&&r.request().method()==='POST')
  await page.getByText('Estimate Fare & Route').click()
  const {data}=await (await quote).json()
  const booking=page.waitForResponse(r=>r.url().endsWith('/rides')&&r.request().method()==='POST')
  await page.getByText(/Confirm & Request/).click()
  const record=(await (await booking).json()).data
  assert.equal(record.total_minor,data.options[0].total_minor)
  await page.getByText('Trip receipt',{exact:true}).waitFor({timeout:30000})
  console.log(mode,'receipt matched quote',data.guidance.provider)
 }
 await page.close()
}
try{
 const runs=await Promise.allSettled([
 review(5173,'customer',/Demo Customer/,['/','/rides?type=car','/rides?type=bike','/food','/rentals','/parcels','/intercity','/flights','/wallet','/history','/notifications','/support','/profile']),
 review(5174,'driver',/Demo Driver/,['','Earnings','Vehicle']),
 review(5175,'admin',/Demo Admin/,['','Approvals','Pricing','Users','Audit']),
 review(5176,'restaurant',/Restaurant Partner/,['','Menu']),
 review(5176,'fleet',/Rental Fleet Partner/,[''])])
 for(const r of runs)if(r.status==='rejected')issues.push(String(r.reason).slice(0,250))
}finally{await browser.close()}
fs.writeFileSync('docs/layout.json',JSON.stringify({results,issues},null,2))
console.log(results.length,issues.slice(0,12))
if(issues.length||results.length!==144)process.exitCode=1
