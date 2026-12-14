import {chromium} from 'playwright'
import assert from 'node:assert/strict'
const b=await chromium.launch({channel:'chrome'})
try{
 const p=await b.newPage()
 let moves=0,subscribed=false,query=false
 p.on('websocket',socket=>{
   if(new URL(socket.url()).pathname!=='/ws')return
   query ||= new URL(socket.url()).searchParams.has('token')
   socket.on('framereceived',({payload})=>{
    const m=JSON.parse(payload)
    if(m.type==='subscription'&&m.ok)subscribed=true
    if(m.type==='driver_location')moves++
   })
 })
 await p.goto('http://127.0.0.1:5173')
 await p.getByRole('link',{name:'Sign in',exact:true}).first().click()
 await p.getByRole('button',{name:/Demo Customer/}).click()
 await p.getByRole('button',{name:/Sign In to ANDIAMO/}).click()
 await p.locator('main').waitFor()
 await p.goto('http://127.0.0.1:5173/rides?type=bike')
 await p.getByText('Estimate Fare & Route').click()
 await p.getByText(/Confirm & Request Bike/).click()
 await p.getByText('Trip receipt',{exact:true}).waitFor({timeout:25000})
 console.log({subscribed,moves,query})
 assert.ok(subscribed && moves>1 && !query)
 console.log('Authorized tracking, movement events',moves,'and receipt verified')
}finally{await b.close()}
