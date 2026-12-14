import {chromium} from 'playwright'
import fs from 'node:fs'
const out='docs/screenshots/mono'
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
 if(role==='customer'){
  await inspect('landing')
  await page.getByRole('link',{name:'Sign in',exact:true}).first().click()
 }
 await inspect('login')
 await page.getByRole('button',{name:label}).click()
 await page.getByRole('button',{name:/Sign In to ANDIAMO/}).click()
 await page.locator('main').waitFor()
 for(const route of routes){
  if(route.startsWith('/'))await page.goto(base+route)
  else if(route)await page.getByRole('tab',{name:new RegExp(route)}).click()
  await page.locator('main').waitFor()
  await page.waitForTimeout(350)
  await inspect(route)
 }
 async function inspect(route){
  await page.addScriptTag({path:'node_modules/axe-core/axe.min.js'})
  for(const theme of ['light','dark']){
   const toggle=page.getByRole('button',{name:'Switch to '+theme+' mode'})
   if(await toggle.count())await toggle.click()
   for(const [width,height] of [[390,844],[768,1024],[1440,900]]){
    await page.setViewportSize({width,height})
    await page.waitForTimeout(360)
    const id=[role,route.replace(/\W/g,'')||'home',theme,width].join('-')
    const over=await page.evaluate(()=>document.documentElement.scrollWidth-innerWidth)
    const violations=await page.evaluate(async()=> (await window.axe.run({runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21aa']}})).violations.map(v=>[v.id,v.nodes.map(n=>n.target.join(' ')).slice(0,4)]))
    const targets=await page.evaluate(()=>[...document.querySelectorAll('button,a[href],summary,select,input:not([type=checkbox]),label:has(input[type=checkbox])')].filter(el=>{
      const {height,width}=el.getBoundingClientRect()
      return width>0&&height>0&&(height<43.99||width<43.99)&&!el.closest('.leaflet-control-attribution')
    }).map(el=>el.tagName+' '+el.className).slice(0,5))
    results.push({id,over,violations,targets})
    if(over>1)issues.push([id,over])
    await page.screenshot({path:out+'/'+id+'.png',animations:'disabled',fullPage:route==='landing'})
   }
  }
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
fs.writeFileSync(out+'/layout.json',JSON.stringify({results,issues},null,2))
console.log(results.length,issues.slice(0,12))
if(issues.length||results.length!==180||results.some(r=>r.violations.length||r.targets.length))process.exitCode=1
