import {chromium} from 'playwright'
import assert from 'node:assert/strict'
const browser=await chromium.launch({channel:'chrome'})
const page=await browser.newPage({viewport:{width:390,height:844},reducedMotion:'reduce'})
page.setDefaultTimeout(10000)
const press=async(role,name)=>page.getByRole(role,{name}).first().press('Enter')
try{
 await page.goto('http://127.0.0.1:5173')
 await press('link',/^Book a ride/i)
 await press('button',/Demo Customer/)
 await press('button',/Sign In to ANDIAMO/)
 await page.getByText('Estimate Fare & Route').waitFor()
 const destination=page.getByLabel('Drop-off Location')
 await destination.fill('Gulshan')
 await page.getByRole('group',{name:'Location suggestions'}).getByRole('button',{name:/Gulshan/}).first().waitFor()
 await destination.press('ArrowDown')
 await page.keyboard.press('Enter')
 assert.match(await destination.inputValue(),/Gulshan/)
 await press('button',/Estimate Fare/)
 await page.getByText(/Confirm & Request Car/).waitFor()
 await page.evaluate(()=>window.scrollTo(0,document.body.scrollHeight))
 await page.screenshot({path:'docs/screenshots/mono/quote.png'})
 for(const width of [1440,768,390]){
  await page.setViewportSize({width,height:900})
  await page.waitForTimeout(450)
  assert.ok(await page.locator('.leaflet-container').evaluate(el=>{
    const box=el.getBoundingClientRect(), pins=[...el.querySelectorAll('.leaflet-marker-icon')]
    return pins.length>=2 && pins.every(pin=>{
     const b=pin.getBoundingClientRect()
     return b.top>=box.top&&b.bottom<=box.bottom&&b.left>=box.left&&b.right<=box.right
    })
  }))
 }
 await page.goto('http://127.0.0.1:5175')
 await press('button',/Demo Admin/)
 await press('button',/Sign In to ANDIAMO/)
 const download=page.waitForEvent('download')
 await press('button',/CSV Export/)
 assert.equal((await download).suggestedFilename(),'andiamo-report.csv')
 await page.getByRole('tab',{name:/Overview/}).press('ArrowRight')
 const reject=page.getByRole('button',{name:'Reject',exact:true}).first()
 await reject.press('Enter')
 await page.getByRole('dialog').waitFor()
 await page.keyboard.press('Escape')
 await page.getByRole('dialog').waitFor({state:'hidden'})
 assert.ok(await reject.evaluate(el=>document.activeElement===el))
 console.log('PASS service deep link, keyboard destination, quote, resized pins, CSV, tabs, Escape and focus restoration')
}finally{await browser.close()}
