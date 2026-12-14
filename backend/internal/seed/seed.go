package seed

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func Run(ctx context.Context, pool *pgxpool.Pool) error {
	if err := seedBase(ctx, pool); err != nil {
		return err
	}
	// Add missing simulated inventory only for seeded accounts, preserving existing vehicles.
	_, err := pool.Exec(ctx, `INSERT INTO vehicles(driver_id,vehicle_type,make,model,year,plate_no,color,is_active)
 SELECT d.id,v.kind,v.make,v.model,2024,'DEMO-'||split_part(u.email,'@',1)||'-'||v.kind,'Green',true
 FROM drivers d JOIN users u ON u.id=d.user_id
 CROSS JOIN (VALUES ('bike','Honda','CB Shine'),('car_xl','Toyota','Noah'),('car_premier','Toyota','Camry')) AS v(kind,make,model)
 WHERE u.email ~ '^driver[0-9]{0,2}@andiamo[.]demo$'
 AND NOT EXISTS(SELECT 1 FROM vehicles z WHERE z.driver_id=d.id AND z.vehicle_type=v.kind AND z.is_active)
 ON CONFLICT (plate_no) DO NOTHING`)
	return err
}

func seedBase(ctx context.Context, pool *pgxpool.Pool) error {
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM cities`).Scan(&count); err == nil && count >= 3 {
		log.Println("[SEED] Database already seeded; skipping.")
		return nil
	}
	log.Println("[SEED] Seeding ANDIAMO demo database...")

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// 1. Cities
	dacID := uuid.NewString()
	romID := uuid.NewString()
	nycID := uuid.NewString()

	cities := []struct {
		id, code, name, country, cur string
		lat, lng                     float64
		tz                           string
	}{
		{dacID, "DAC", "Dhaka", "Bangladesh", "BDT", 23.8103, 90.4125, "Asia/Dhaka"},
		{romID, "ROM", "Rome", "Italy", "EUR", 41.9028, 12.4964, "Europe/Rome"},
		{nycID, "NYC", "New York", "United States", "USD", 40.7128, -74.0060, "America/New_York"},
	}
	for _, c := range cities {
		if _, err := tx.Exec(ctx,
			`INSERT INTO cities (id, code, name, country, currency, center_lat, center_lng, timezone)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (code) DO NOTHING`,
			c.id, c.code, c.name, c.country, c.cur, c.lat, c.lng, c.tz,
		); err != nil {
			return err
		}
	}

	// 2. Exchange Rates (explicitly marked is_demo = true)
	rates := []struct {
		b, t string
		r    float64
	}{
		{"BDT", "BDT", 1.0}, {"BDT", "USD", 0.0084}, {"BDT", "EUR", 0.0078},
		{"USD", "USD", 1.0}, {"USD", "BDT", 119.50}, {"USD", "EUR", 0.92},
		{"EUR", "EUR", 1.0}, {"EUR", "BDT", 129.00}, {"EUR", "USD", 1.09},
	}
	for _, rt := range rates {
		if _, err := tx.Exec(ctx,
			`INSERT INTO exchange_rates (base_currency, target_currency, rate_numeric, is_demo)
			 VALUES ($1,$2,$3,true) ON CONFLICT (base_currency, target_currency) DO NOTHING`,
			rt.b, rt.t, rt.r,
		); err != nil {
			return err
		}
	}

	// 3. Pricing Rules
	pricing := []struct {
		svc, cls                 string
		base, perKm, perMin, min int64
		surge                    float64
		taxBps                   int
	}{
		{"car", "car_economy", 8000, 3200, 400, 12000, 1.00, 500},
		{"car", "car_premier", 14000, 4800, 600, 20000, 1.00, 500},
		{"car", "car_xl", 18000, 5800, 750, 25000, 1.00, 500},
		{"bike", "bike", 4000, 1600, 200, 6000, 1.00, 500},
	}
	for _, p := range pricing {
		if _, err := tx.Exec(ctx,
			`INSERT INTO pricing_rules (service_type, vehicle_class, base_fare_minor, per_km_minor, per_min_minor, min_fare_minor, surge_multiplier, tax_bps)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (service_type, vehicle_class) DO NOTHING`,
			p.svc, p.cls, p.base, p.perKm, p.perMin, p.min, p.surge, p.taxBps,
		); err != nil {
			return err
		}
	}

	// 4. Demo Accounts (password: Andiamo@2026)
	pwHashBytes, _ := bcrypt.GenerateFromPassword([]byte("Andiamo@2026"), 10)
	pwHash := string(pwHashBytes)

	customerID := uuid.NewString()
	driverUserID := uuid.NewString()
	restUserID := uuid.NewString()
	rentalUserID := uuid.NewString()
	adminUserID := uuid.NewString()

	demoUsers := []struct {
		id, email, phone, name string
		bal                    int64
		roles                  []string
	}{
		{customerID, "customer@andiamo.demo", "+8801700000001", "Amina Rahman", 25000000, []string{"customer"}},
		{driverUserID, "driver@andiamo.demo", "+8801700000002", "Tariqul Islam", 1250000, []string{"driver", "courier", "customer"}},
		{restUserID, "restaurant@andiamo.demo", "+8801700000003", "Marco Bellini (Partner)", 5000000, []string{"restaurant", "customer"}},
		{rentalUserID, "rental@andiamo.demo", "+8801700000004", "Nadia Karim (Fleet)", 8000000, []string{"rental_partner", "customer"}},
		{adminUserID, "admin@andiamo.demo", "+8801700000005", "Sofia Vance (Admin)", 10000000, []string{"admin", "customer"}},
	}
	for _, u := range demoUsers {
		if _, err := tx.Exec(ctx,
			`INSERT INTO users (id, email, phone, password_hash, full_name, city_id, wallet_balance_minor)
			 VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			u.id, u.email, u.phone, pwHash, u.name, dacID, u.bal,
		); err != nil {
			return err
		}
		for _, r := range u.roles {
			if _, err := tx.Exec(ctx, `INSERT INTO user_roles (user_id, role) VALUES ($1,$2)`, u.id, r); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO wallet_ledger (user_id, idempotency_key, entry_type, amount_minor, balance_after_minor, currency, reference_type, description)
			 VALUES ($1,$2,'topup',$3,$3,'BDT','seed','Initial demo wallet balance')`,
			u.id, "seed:"+u.id, u.bal,
		); err != nil {
			return err
		}
	}

	// 5. Places (63 places across Dhaka, Rome, New York)
	dhakaPlaces := []struct {
		name, cat, addr string
		lat, lng        float64
	}{
		{"Hazrat Shahjalal International Airport (DAC)", "airport", "Airport Rd, Dhaka 1229", 23.8433, 90.3978},
		{"Gulshan 2 Circle", "district", "Gulshan Ave, Dhaka 1212", 23.7949, 90.4143},
		{"Banani Road 11", "dining", "Road 11, Banani, Dhaka 1213", 23.7937, 90.4066},
		{"Dhanmondi 27", "district", "Satmasjid Rd, Dhaka 1209", 23.7516, 90.3765},
		{"Motijheel Commercial Area", "business", "Motijheel C/A, Dhaka 1000", 23.7330, 90.4172},
		{"Bashundhara City Shopping Complex", "shopping", "Panthapath, Dhaka 1205", 23.7509, 90.3907},
		{"Jamuna Future Park", "shopping", "Kuril Pragati Sarani, Dhaka 1229", 23.8135, 90.4242},
		{"Uttara Sector 7", "residential", "Lake Drive Rd, Uttara, Dhaka 1230", 23.8682, 90.3991},
		{"Mirpur 10 Roundabout", "transit", "Begum Rokeya Sarani, Dhaka 1216", 23.8069, 90.3687},
		{"Hatirjheel Amphitheatre", "landmark", "Hatirjheel, Dhaka 1212", 23.7592, 90.4050},
		{"Kamalapur Railway Station", "transit", "Kamalapur, Dhaka 1217", 23.7317, 90.4264},
		{"Sadarghat Launch Terminal", "transit", "Old Dhaka, Dhaka 1100", 23.7061, 90.4090},
		{"Lalbagh Fort", "landmark", "Lalbagh Rd, Dhaka 1211", 23.7189, 90.3881},
		{"University of Dhaka (TSC)", "campus", "Shahbagh, Dhaka 1000", 23.7339, 90.3958},
		{"Baridhara Diplomatic Zone", "diplomatic", "Park Rd, Baridhara, Dhaka 1212", 23.8034, 90.4220},
		{"Mohakhali DOHS", "business", "Mohakhali, Dhaka 1206", 23.7806, 90.3976},
		{"Farmgate", "transit", "Kazi Nazrul Islam Ave, Dhaka 1215", 23.7561, 90.3872},
		{"Baily Road", "dining", "New Baily Rd, Dhaka 1000", 23.7418, 90.4105},
		{"Kurmitola General Hospital", "medical", "Cantonment, Dhaka 1206", 23.8185, 90.4095},
		{"Aftabnagar Gate", "residential", "Badda, Dhaka 1212", 23.7654, 90.4295},
		{"Jatrabari Flyover", "transit", "Jatrabari, Dhaka 1204", 23.7104, 90.4352},
	}
	romePlaces := []struct {
		name, cat, addr string
		lat, lng        float64
	}{
		{"Leonardo da Vinci Fiumicino Airport (FCO)", "airport", "Via dell'Aeroporto di Fiumicino", 41.8003, 12.2389},
		{"Roma Termini Station", "transit", "Piazza dei Cinquecento, Roma", 41.9009, 12.5020},
		{"Colosseum", "landmark", "Piazza del Colosseo, 1, Roma", 41.8902, 12.4922},
		{"Piazza Navona", "landmark", "Piazza Navona, Roma", 41.8992, 12.4731},
		{"Trastevere", "dining", "Piazza di Santa Maria in Trastevere", 41.8895, 12.4701},
		{"Vatican Museums", "landmark", "Viale Vaticano, Roma", 41.9065, 12.4536},
		{"Spanish Steps", "shopping", "Piazza di Spagna, Roma", 41.9059, 12.4823},
		{"Trevi Fountain", "landmark", "Piazza di Trevi, Roma", 41.9009, 12.4833},
		{"Campo de' Fiori", "dining", "Piazza Campo de' Fiori, Roma", 41.8956, 12.4722},
		{"Villa Borghese", "park", "Piazzale Napoleone I, Roma", 41.9142, 12.4924},
		{"Pantheon", "landmark", "Piazza della Rotonda, Roma", 41.8986, 12.4769},
		{"Roma Tiburtina", "transit", "Piazzale della Stazione Tiburtina", 41.9102, 12.5305},
		{"EUR Business District", "business", "Viale Europa, Roma", 41.8322, 12.4712},
		{"Prati Via Cola di Rienzo", "shopping", "Via Cola di Rienzo, Roma", 41.9089, 12.4648},
		{"Testaccio Market", "dining", "Via Aldo Manuzio, Roma", 41.8772, 12.4754},
		{"Ostia Lido Centro", "coast", "Piazza Anco Marzio, Ostia", 41.7322, 12.2768},
		{"Monti District", "dining", "Via dei Serpenti, Roma", 41.8954, 12.4910},
		{"Piazza del Popolo", "landmark", "Piazza del Popolo, Roma", 41.9107, 12.4763},
		{"San Giovanni", "transit", "Piazza di Porta San Giovanni", 41.8859, 12.5094},
		{"Parioli", "residential", "Viale Parioli, Roma", 41.9265, 12.4869},
		{"Ciampino Airport (CIA)", "airport", "Via Appia Nuova 1651, Roma", 41.7994, 12.5949},
	}
	nycPlaces := []struct {
		name, cat, addr string
		lat, lng        float64
	}{
		{"JFK International Airport (JFK)", "airport", "Queens, NY 11430", 40.6413, -73.7781},
		{"LaGuardia Airport (LGA)", "airport", "Queens, NY 11371", 40.7769, -73.8740},
		{"Penn Station", "transit", "234 W 31st St, New York, NY", 40.7506, -73.9935},
		{"Grand Central Terminal", "transit", "89 E 42nd St, New York, NY", 40.7527, -73.9772},
		{"Times Square", "landmark", "Manhattan, NY 10036", 40.7580, -73.9855},
		{"SoHo Cast Iron District", "shopping", "Broadway & Spring St, NY", 40.7233, -74.0030},
		{"Wall Street / Financial District", "business", "Wall St, New York, NY", 40.7074, -74.0113},
		{"Central Park South", "park", "59th St & 5th Ave, NY", 40.7644, -73.9745},
		{"Brooklyn Bridge Park", "landmark", "334 Furman St, Brooklyn, NY", 40.7003, -73.9967},
		{"Williamsburg Bedford Ave", "dining", "Bedford Ave, Brooklyn, NY", 40.7173, -73.9574},
		{"Upper East Side", "residential", "Lexington Ave & 77th St, NY", 40.7736, -73.9566},
		{"Chelsea Market", "dining", "75 9th Ave, New York, NY", 40.7424, -74.0061},
		{"Hudson Yards", "business", "20 Hudson Yards, New York, NY", 40.7538, -74.0021},
		{"Tribeca", "residential", "Greenwich St, New York, NY", 40.7163, -74.0086},
		{"Greenwich Village", "dining", "Bleecker St, New York, NY", 40.7336, -74.0027},
		{"Harlem 125th St", "transit", "W 125th St, New York, NY", 40.8089, -73.9482},
		{"DUMBO Waterfront", "landmark", "Water St, Brooklyn, NY", 40.7033, -73.9881},
		{"Midtown East", "business", "53rd St & Lexington Ave, NY", 40.7583, -73.9708},
		{"Astoria Ditmars", "dining", "Ditmars Blvd, Queens, NY", 40.7750, -73.9120},
		{"Battery Park", "park", "State St, New York, NY", 40.7033, -74.0170},
		{"Union Square", "shopping", "E 14th St, New York, NY", 40.7359, -73.9911},
	}

	insertPlaces := func(cid string, list []struct {
		name, cat, addr string
		lat, lng        float64
	}) error {
		for _, p := range list {
			if _, err := tx.Exec(ctx,
				`INSERT INTO places (city_id, name, category, address, lat, lng) VALUES ($1,$2,$3,$4,$5,$6)`,
				cid, p.name, p.cat, p.addr, p.lat, p.lng,
			); err != nil {
				return err
			}
		}
		return nil
	}
	if err := insertPlaces(dacID, dhakaPlaces); err != nil {
		return err
	}
	if err := insertPlaces(romID, romePlaces); err != nil {
		return err
	}
	if err := insertPlaces(nycID, nycPlaces); err != nil {
		return err
	}

	// Saved places for demo customer
	_, _ = tx.Exec(ctx, `INSERT INTO saved_places (user_id, label, address, lat, lng) VALUES ($1,'Home','Gulshan 2 Circle, Dhaka',23.7949,90.4143),($1,'Office','Motijheel Commercial Area, Dhaka',23.7330,90.4172)`, customerID)

	// 6. 40 Drivers & 120 Vehicles
	carMakes := []string{"Toyota", "Honda", "Hyundai", "Nissan", "Suzuki", "Yamaha", "Bajaj"}
	carModels := []string{"Corolla Axio", "Civic", "Tucson", "X-Trail", "Swift", "FZ-S", "Pulsar 150"}
	colors := []string{"Pearl White", "Obsidian Black", "Verde Bosco", "Silver", "Midnight Blue"}

	for i := 0; i < 40; i++ {
		var uID string
		var cityID string
		var lat, lng float64
		if i == 0 {
			uID = driverUserID
			cityID = dacID
			lat, lng = 23.7949, 90.4143
		} else {
			uID = uuid.NewString()
			switch {
			case i < 24:
				cityID = dacID
				lat = 23.74 + float64(i%10)*0.012
				lng = 90.38 + float64(i%7)*0.008
			case i < 32:
				cityID = romID
				lat = 41.88 + float64(i%6)*0.008
				lng = 12.47 + float64(i%5)*0.008
			default:
				cityID = nycID
				lat = 40.71 + float64(i%6)*0.01
				lng = -74.00 + float64(i%5)*0.008
			}
			email := fmt.Sprintf("driver%02d@andiamo.demo", i+1)
			phone := fmt.Sprintf("+8801711%06d", i+1)
			if _, err := tx.Exec(ctx,
				`INSERT INTO users (id, email, phone, password_hash, full_name, city_id, wallet_balance_minor)
				 VALUES ($1,$2,$3,$4,$5,$6,500000)`,
				uID, email, phone, pwHash, fmt.Sprintf("Partner Driver %02d", i+1), cityID,
			); err != nil {
				return err
			}
			_, _ = tx.Exec(ctx, `INSERT INTO user_roles (user_id, role) VALUES ($1,'driver'),($1,'courier')`, uID)
		}

		drvID := uuid.NewString()
		status := "approved"
		online := true
		if i >= 37 {
			status = "pending"
			online = false
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO drivers (id, user_id, city_id, license_no, verification_status, is_online, current_lat, current_lng, rating_avg, rating_count)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,4.88,42)`,
			drvID, uID, cityID, fmt.Sprintf("DL-AND-%04d", i+100), status, online, lat, lng,
		); err != nil {
			return err
		}

		// 3 vehicles per driver = 120 vehicles total
		vTypes := []string{"car_economy", "bike", "car_premier"}
		if i%4 == 0 {
			vTypes = []string{"car_economy", "bike", "van"}
		}
		for vIdx, vt := range vTypes {
			mIdx := (i + vIdx) % len(carMakes)
			if vt == "bike" {
				mIdx = 5 + (i % 2)
			}
			active := vIdx == 0
			plate := fmt.Sprintf("AND-%02d-%02d", i+1, vIdx+1)
			if _, err := tx.Exec(ctx,
				`INSERT INTO vehicles (driver_id, vehicle_type, make, model, year, plate_no, color, is_active)
				 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
				drvID, vt, carMakes[mIdx], carModels[mIdx], 2021+(i%4), plate, colors[(i+vIdx)%len(colors)], active,
			); err != nil {
				return err
			}
		}
	}

	// 7. 25 Restaurants & 325 Menu Items (13 per restaurant)
	restNames := []struct {
		name, cuisine, city, addr string
		lat, lng                  float64
	}{
		{"Osteria Verde Bosco", "Italian", "DAC", "Road 11, Banani, Dhaka", 23.7937, 90.4066},
		{"Dhaka Spice Heritage", "Bengali", "DAC", "Gulshan 2, Dhaka", 23.7955, 90.4150},
		{"Nawab's Biryani House", "Mughlai", "DAC", "Dhanmondi 27, Dhaka", 23.7518, 90.3769},
		{"Padma River Grill", "Seafood", "DAC", "Hatirjheel, Dhaka", 23.7601, 90.4060},
		{"Baily Road Café & Bakery", "Café", "DAC", "New Baily Rd, Dhaka", 23.7420, 90.4109},
		{"Panthapath Noodle Bar", "Pan-Asian", "DAC", "Panthapath, Dhaka", 23.7512, 90.3910},
		{"Uttara Courtyard Kitchen", "Continental", "DAC", "Uttara Sector 7, Dhaka", 23.8685, 90.3995},
		{"Baridhara Espresso & Bistro", "Italian", "DAC", "Baridhara, Dhaka", 23.8038, 90.4222},
		{"Mirpur Kebab & Tandoor", "Grill", "DAC", "Mirpur 10, Dhaka", 23.8070, 90.3690},
		{"Old Dhaka Mezban", "Traditional", "DAC", "Lalbagh, Dhaka", 23.7192, 90.3885},
		{"Mohakhali Green Bowl", "Healthy", "DAC", "Mohakhali, Dhaka", 23.7808, 90.3978},
		{"Trattoria da Nonna", "Italian", "ROM", "Trastevere, Roma", 41.8895, 12.4701},
		{"Piazza Navona Gelateria", "Dessert", "ROM", "Piazza Navona, Roma", 41.8992, 12.4731},
		{"Monti Woodfire Pizzeria", "Pizza", "ROM", "Via dei Serpenti, Roma", 41.8954, 12.4910},
		{"Campo Pasta Fresca", "Italian", "ROM", "Campo de' Fiori, Roma", 41.8956, 12.4722},
		{"Testaccio Suppli & Wine", "Roman", "ROM", "Testaccio, Roma", 41.8772, 12.4754},
		{"Prati Espresso Bar", "Café", "ROM", "Via Cola di Rienzo, Roma", 41.9089, 12.4648},
		{"Termini Street Focaccia", "Bakery", "ROM", "Via Marsala, Roma", 41.9012, 12.5015},
		{"SoHo Artisanal Kitchen", "American", "NYC", "Spring St, New York", 40.7233, -74.0030},
		{"Chelsea Ramen & Bao", "Japanese", "NYC", "9th Ave, New York", 40.7424, -74.0061},
		{"Williamsburg Sourdough", "Pizza", "NYC", "Bedford Ave, Brooklyn", 40.7173, -73.9574},
		{"Tribeca Harvest", "Healthy", "NYC", "Greenwich St, New York", 40.7163, -74.0086},
		{"Midtown Steak & Grill", "Grill", "NYC", "53rd St, New York", 40.7583, -73.9708},
		{"Village Trattoria", "Italian", "NYC", "Bleecker St, New York", 40.7336, -74.0027},
		{"Astoria Aegean Taverna", "Mediterranean", "NYC", "Ditmars Blvd, Queens", 40.7750, -73.9120},
	}
	cityMap := map[string]string{"DAC": dacID, "ROM": romID, "NYC": nycID}
	menuTemplates := []struct {
		cat, name, desc string
		price           int64
	}{
		{"Starters", "Crispy Herb Bruschetta", "Toasted sourdough with heirloom tomato & basil oil", 35000},
		{"Starters", "Smoked Chicken Croquettes", "Golden panko crust with roasted garlic aioli", 42000},
		{"Starters", "Roasted Pumpkin Velouté", "Velvety soup with toasted pepitas and cream", 38000},
		{"Mains", "Signature Truffle Risotto", "Carnaroli rice slow-cooked with wild mushrooms", 89000},
		{"Mains", "Chargrilled Herb Chicken", "Served with rosemary potatoes and charred greens", 76000},
		{"Mains", "Slow-Braised Beef Ragù", "Rich 6-hour braised sauce over fresh pappardelle", 94000},
		{"Mains", "Pan-Seared Sea Bass", "Lemon caper butter with seasonal vegetables", 112000},
		{"Mains", "Wood-Fired Margherita", "San Marzano tomato, fior di latte, fresh basil", 68000},
		{"Mains", "Spiced Saffron Biryani", "Fragrant basmati rice with tender slow-cooked meat", 62000},
		{"Sides", "Truffle Parmesan Fries", "Hand-cut fries with aged Parmigiano", 28000},
		{"Sides", "Garden Greens Salad", "Mixed baby leaves with citrus vinaigrette", 24000},
		{"Desserts", "Classic Espresso Tiramisu", "Mascarpone cream with savoiardi & cocoa", 45000},
		{"Drinks", "Sparkling Blood Orange", "Chilled Sicilian blood orange soda", 22000},
	}

	for idx, rn := range restNames {
		rID := uuid.NewString()
		if _, err := tx.Exec(ctx,
			`INSERT INTO restaurants (id, partner_user_id, city_id, name, cuisine, address, lat, lng, rating_avg, prep_time_min, delivery_fee_minor, is_open)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,4.75,25,6000,true)`,
			rID, restUserID, cityMap[rn.city], rn.name, rn.cuisine, rn.addr, rn.lat, rn.lng,
		); err != nil {
			return err
		}
		for mIdx, mt := range menuTemplates {
			price := mt.price + int64((idx%4)*3000)
			if _, err := tx.Exec(ctx,
				`INSERT INTO menu_items (restaurant_id, category, name, description, price_minor, options_json, is_available)
				 VALUES ($1,$2,$3,$4,$5,'[{"name":"Extra Cheese","price_minor":8000},{"name":"Spicy Dip","price_minor":3000}]'::jsonb,true)`,
				rID, mt.cat, fmt.Sprintf("%s #%d", mt.name, mIdx+1), mt.desc, price,
			); err != nil {
				return err
			}
		}
	}

	// 8. 30 Rental Cars
	rentalSpecs := []struct {
		make, model, cat, trans string
		seats                   int
		rate, dep               int64
	}{
		{"Toyota", "Corolla Hybrid", "sedan", "automatic", 5, 450000, 1500000},
		{"Honda", "CR-V Touring", "suv", "automatic", 5, 680000, 2000000},
		{"Toyota", "Noah Hybrid", "van", "automatic", 7, 750000, 2200000},
		{"Suzuki", "Swift GLX", "compact", "automatic", 4, 340000, 1000000},
		{"BMW", "530i Executive", "luxury", "automatic", 5, 1450000, 4000000},
		{"Hyundai", "Elantra", "sedan", "manual", 5, 390000, 1200000},
	}
	cityIDs := []string{dacID, romID, nycID}
	for i := 0; i < 30; i++ {
		sp := rentalSpecs[i%len(rentalSpecs)]
		cid := cityIDs[0]
		if i >= 18 && i < 24 {
			cid = cityIDs[1]
		} else if i >= 24 {
			cid = cityIDs[2]
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO rental_cars (partner_user_id, city_id, make, model, year, category, transmission, seats, daily_rate_minor, deposit_minor, is_available)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,true)`,
			rentalUserID, cid, sp.make, fmt.Sprintf("%s %d", sp.model, 2023+(i%3)), 2023+(i%3), sp.cat, sp.trans, sp.seats, sp.rate, sp.dep,
		); err != nil {
			return err
		}
	}

	// 9. 15 Intercity Routes + Schedules + Seats
	intercityRoutes := []struct {
		orig, dest, mode, op string
		dur, km              int
		fare                 int64
	}{
		{"Dhaka", "Chattogram", "bus", "Andiamo Coach", 330, 248, 120000},
		{"Dhaka", "Sylhet", "train", "Sonar Bangla Rail", 300, 240, 95000},
		{"Dhaka", "Cox's Bazar", "bus", "Andiamo Sleeper", 540, 395, 220000},
		{"Dhaka", "Rajshahi", "train", "Padma Express", 310, 256, 85000},
		{"Dhaka", "Khulna", "bus", "Green Line Coach", 340, 270, 130000},
		{"Dhaka", "Sylhet", "private_transfer", "Andiamo Private", 260, 240, 650000},
		{"Dhaka", "Chattogram", "train", "Suborno Express", 315, 248, 110000},
		{"Rome", "Florence", "train", "Frecciarossa Demo", 95, 275, 450000},
		{"Rome", "Milan", "train", "Italo Demo", 180, 575, 690000},
		{"Rome", "Naples", "bus", "Andiamo Italia", 160, 225, 220000},
		{"Rome", "Venice", "train", "Frecciarossa Demo", 235, 530, 640000},
		{"New York", "Boston", "train", "Northeast Demo", 225, 346, 850000},
		{"New York", "Washington DC", "bus", "Andiamo Coach US", 260, 362, 420000},
		{"New York", "Philadelphia", "train", "Keystone Demo", 85, 152, 380000},
		{"New York", "Boston", "private_transfer", "Andiamo Private", 240, 346, 2200000},
	}
	baseDep := time.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
	for i, r := range intercityRoutes {
		rID := uuid.NewString()
		oCity, dCity := dacID, dacID
		cur := "BDT"
		if r.orig == "Rome" {
			oCity, dCity, cur = romID, romID, "EUR"
		} else if r.orig == "New York" {
			oCity, dCity, cur = nycID, nycID, "USD"
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO routes (id, origin_city_id, dest_city_id, origin_label, dest_label, mode, operator_name, duration_min, distance_km, allows_traveler_parcel)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,true)`,
			rID, oCity, dCity, r.orig, r.dest, r.mode, r.op, r.dur, r.km,
		); err != nil {
			return err
		}
		totalSeats := 24
		if r.mode == "private_transfer" {
			totalSeats = 4
		}
		for sIdx := 0; sIdx < 2; sIdx++ {
			sID := uuid.NewString()
			dep := baseDep.Add(time.Duration(i*2+sIdx*6) * time.Hour)
			arr := dep.Add(time.Duration(r.dur) * time.Minute)
			if _, err := tx.Exec(ctx,
				`INSERT INTO schedules (id, route_id, departure_at, arrival_at, base_fare_minor, currency, total_seats, vehicle_label, status)
				 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'scheduled')`,
				sID, rID, dep, arr, r.fare, cur, totalSeats, fmt.Sprintf("%s #%d", r.op, 100+i*10+sIdx),
			); err != nil {
				return err
			}
			for seatNum := 1; seatNum <= totalSeats; seatNum++ {
				row := (seatNum-1)/4 + 1
				col := []string{"A", "B", "C", "D"}[(seatNum-1)%4]
				if _, err := tx.Exec(ctx,
					`INSERT INTO seats (schedule_id, seat_no, seat_class, status) VALUES ($1,$2,'standard','available')`,
					sID, fmt.Sprintf("%d%s", row, col),
				); err != nil {
					return err
				}
			}
		}
	}

	// 10. 210 Simulated Flights & 630 Offers
	airlines := []struct{ code, name, aircraft string }{
		{"AD", "Andiamo Air (Simulated)", "Airbus A321neo"},
		{"BG", "Bengal Skies (Simulated)", "Boeing 787-8"},
		{"AZ", "Italia Verde (Simulated)", "Airbus A330-900"},
		{"UA", "Liberty Express (Simulated)", "Boeing 737 MAX 9"},
	}
	flightPairs := []struct {
		orig, dest string
		dur        int
		baseFare   int64
	}{
		{"DAC", "CXB", 65, 650000}, {"DAC", "ZYL", 50, 520000}, {"DAC", "DXB", 315, 4200000},
		{"DAC", "SIN", 255, 3800000}, {"DAC", "DOH", 330, 4500000}, {"DAC", "FCO", 610, 7800000},
		{"FCO", "JFK", 570, 6900000}, {"FCO", "LHR", 165, 1950000}, {"FCO", "DAC", 590, 7600000},
		{"JFK", "FCO", 510, 7100000}, {"JFK", "LHR", 420, 5800000}, {"JFK", "DAC", 960, 11200000},
		{"DXB", "DAC", 285, 4100000}, {"SIN", "DAC", 250, 3700000},
	}
	for i := 0; i < 210; i++ {
		pair := flightPairs[i%len(flightPairs)]
		al := airlines[i%len(airlines)]
		dayOffset := (i / len(flightPairs)) + 1
		hourOffset := (i % 4) * 5
		dep := baseDep.Add(time.Duration(dayOffset)*24*time.Hour + time.Duration(6+hourOffset)*time.Hour)
		arr := dep.Add(time.Duration(pair.dur) * time.Minute)
		fID := uuid.NewString()
		if _, err := tx.Exec(ctx,
			`INSERT INTO flights (id, flight_number, airline_code, airline_name, origin_code, dest_code, departure_at, arrival_at, duration_min, aircraft, is_simulated)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,true)`,
			fID, fmt.Sprintf("%s-%03d", al.code, 101+i), al.code, al.name, pair.orig, pair.dest, dep, arr, pair.dur, al.aircraft,
		); err != nil {
			return err
		}
		cabins := []struct {
			cls  string
			mult int64
			left int
		}{
			{"economy", 1, 24},
			{"business", 2, 8},
			{"first", 4, 4},
		}
		for _, cb := range cabins {
			fare := pair.baseFare * cb.mult
			if _, err := tx.Exec(ctx,
				`INSERT INTO flight_offers (flight_id, cabin_class, fare_minor, currency, seats_left, fare_rules_json, is_simulated, expires_at)
				 VALUES ($1,$2,$3,'BDT',$4,'{"refundable":true,"change_fee_minor":150000,"cancel_fee_minor":200000,"baggage_kg":20,"simulated_notice":"Demo offer only; not a real airline ticket"}'::jsonb,true,$5)`,
				fID, cb.cls, fare, cb.left, dep,
			); err != nil {
				return err
			}
		}
	}

	// 11. Coupons
	coupons := []struct {
		code, scope, dtype string
		val, min, max      int64
	}{
		{"WELCOME20", "all", "percent", 20, 10000, 50000},
		{"ANDIAMO500", "all", "fixed", 50000, 150000, 50000},
		{"FOOD15", "food", "percent", 15, 40000, 30000},
		{"FLY10", "flight", "percent", 10, 300000, 250000},
	}
	for _, cp := range coupons {
		if _, err := tx.Exec(ctx,
			`INSERT INTO coupons (code, service_scope, discount_type, discount_value, min_order_minor, max_discount_minor, expires_at, is_active)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,true) ON CONFLICT (code) DO NOTHING`,
			cp.code, cp.scope, cp.dtype, cp.val, cp.min, cp.max, time.Now().UTC().Add(365*24*time.Hour),
		); err != nil {
			return err
		}
	}

	// 12. Sample Notification
	_, _ = tx.Exec(ctx,
		`INSERT INTO notifications (user_id, title, body, category) VALUES ($1,'Welcome to ANDIAMO','Your unified mobility & travel wallet is ready with 250,000 BDT demo balance.','system')`,
		customerID,
	)

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	log.Println("[SEED] Demo database seeded successfully.")
	return nil
}
