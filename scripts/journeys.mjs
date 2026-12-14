import {chromium} from 'playwright'
const browser=await chromium.launch({channel:'chrome'})
const page=await browser.newPage({viewport:{width:390,height:844}})
page.setDefaultTimeout(7000)
const api=async(path,body,token)=>{
 const res=await page.request.post('http://127.0.0.1:8080/api/v1'+path,{data:body,headers:token?{Authorization:'Bearer '+token}:{}})
 if(!res.ok())throw Error(path.split('/')[1]+' '+res.status())
 return (await res.json()).data
}
const login=async role=>(await api('/auth/login',{identifier:role+'@andiamo.demo',password:'Andiamo@2026'})).access_token
const click=name=>page.getByRole('button',{name}).first().click()
const created=async(path,name)=>{
 const result=page.waitForResponse(r=>r.request().method()==='POST'&&r.url().endsWith(path))
 await click(name)
 return (await (await result).json()).data
}
const base='http://127.0.0.1:5173'
try{
 await page.goto(base)
 await page.getByRole('link',{name:'Sign in',exact:true}).first().click()
 await click(/Demo Customer/)
 await click(/Sign In to ANDIAMO/)
 await page.locator('main').waitFor()
 const driver=await login('driver'),partner=await login('restaurant')
 for(const service of process.argv.length>2?process.argv.slice(2):['food','parcels','intercity','flights','rentals']){
 try{
 await page.goto(base+'/'+service)
 const availability=service==='rentals'?page.waitForResponse(r=>r.url().endsWith('/availability')&&r.request().method()==='GET'):null
 if(service!=='parcels')await page.locator('main button.text-left').first().click()
 if(service==='food'){
 await click(/^Add /)
 const order=await created('/orders',/Place Order/)
 for(const status of ['accepted','preparing','ready'])await api('/partner/restaurant/orders/'+order.id+'/status',{status},partner)
 for(const action of ['accept','pickup','deliver'])await api('/driver/orders/'+order.id+'/'+action,{},driver)
 await page.getByText('DELIVERED',{exact:true}).first().waitFor()
 }else if(service==='parcels'){
 await click(/Calculate Price/)
 await page.getByText(/Estimated Price/).waitFor()
 const parcel=await created('/parcels',/Create Shipment/)
 for(const action of ['accept','pickup','deliver'])await api('/driver/parcels/'+parcel.id+'/'+action,action==='deliver'?{otp:parcel.delivery_otp}:{},driver)
 await click(/^Track$/)
 await page.getByText('delivered',{exact:true}).last().waitFor()
 }else if(service==='intercity'){
 await page.locator('main button:enabled').filter({hasText:/^\d+[A-D]$/}).first().click()
 await click(/Confirm Seat/)
 await click(/Cancel Ticket/)
 await page.getByRole('dialog').getByText(/Cancel & Refund/).click()
 await page.getByText('cancelled',{exact:true}).waitFor()
 await page.getByText(/Refunded to wallet/).waitFor()
 }else if(service==='flights'){
 await click(/Issue PNR/)
 await click(/Change \(/)
 await page.getByRole('dialog').getByText('Pay Change Fee').click()
 await page.getByRole('dialog').waitFor({state:'hidden'})
 await click(/Cancel & Refund/)
 await page.getByRole('dialog').getByRole('button',{name:'Cancel & Refund'}).click()
 await page.getByText(/Refunded to Wallet/).waitFor()
 }else{
 const reservations=(await (await availability).json()).data
 let day=Date.now()+86400000*30
 const blocked=reservations.booked_ranges
 while(blocked.some(r=>day<Date.parse(r.end_date)+86400000 && day+86400000>=Date.parse(r.start_date)))day+=86400000
 for(const [i,label] of ['Start Date','End Date'].entries())await page.getByLabel(label).fill(new Date(day+i*86400000).toISOString().slice(0,10))
 await click(/Reserve Vehicle/)
 await click(/Return & Settle/)
 await page.getByText(/Final Invoice/).waitFor()
 }
 console.log(service,'PASS')
 }catch(e){console.log(service,String(e).slice(0,210),await page.getByRole('alert').allTextContents());process.exitCode=1}
 }
}finally{await browser.close()}
