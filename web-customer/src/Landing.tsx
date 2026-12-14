import { Link } from 'react-router-dom'
import { ArrowRight, ArrowDown, Car, Bike, Plane, Train, KeyRound, Package, Utensils } from 'lucide-react'
import { ThemeToggle } from '@andiamo/shared-ui'
import './landing.css'

const services = [
  {icon:Car,name:'Car rides',url:'/rides?type=car',copy:'Choose a car, see your fare and follow your driver to pickup.'},
  {icon:Bike,name:'Bike rides',url:'/rides?type=bike',copy:'Get across town on two wheels with a single passenger seat.'},
  {icon:KeyRound,name:'Car rentals',url:'/rentals',copy:'Pick your dates, compare daily rates and choose cover.'},
  {icon:Utensils,name:'Food',url:'/food',copy:'Browse local kitchens and track your meal to the door.'},
  {icon:Package,name:'Parcels',url:'/parcels',copy:'Get a delivery quote and confirm the handoff with a code.'},
  {icon:Train,name:'Intercity',url:'/intercity',copy:'Compare bus, rail and private transfers between cities.'},
  {icon:Plane,name:'Flights',url:'/flights',copy:'Explore simulated fares, seats and baggage options.'},
]

export function Landing(){
 return <div className="public">
  <header><a href="#top" className="wordmark">ANDIAMO</a>
   <nav aria-label="Explore"><a href="#services">Services</a><Link to="/rides?type=car">Ride</Link><Link to="/food">Order food</Link><Link to="/flights">Travel</Link></nav>
   <div><ThemeToggle/><Link className="sign" to="/login">Sign in</Link></div>
  </header>
  <main id="top">
   <section className="campaign">
    <img src="/motion.png" alt="Black sedan passing a sunlit colonnade" width="1672" height="941"/>
    <div className="intro">
     <h1>Every journey, one app.</h1>
     <p>Rides, deliveries and travel in Dhaka, Rome and New York.</p>
     <div><Link to="/rides?type=car">Book a ride <ArrowRight size={18}/></Link><a href="#services">Explore services <ArrowDown size={17}/></a></div>
    </div>
   </section>
   <section id="services">
    <div><h2>Where to next?</h2><p>Seven services. One account.</p></div>
    <div>{services.map(({icon:Icon,name,url,copy})=><Link key={name} to={url}><Icon size={28} strokeWidth={1.7}/><span><strong>{name}</strong><small>{copy}</small></span><ArrowRight size={22}/></Link>)}</div>
   </section>
  </main>
  <footer><span className="wordmark">ANDIAMO</span><span>Local demo · Simulated payments and tickets</span></footer>
 </div>
}
