import { chromium } from 'playwright';
import fs from 'node:fs';
import path from 'node:path';

const OUT = path.resolve('docs/screenshots/after');
fs.mkdirSync(OUT, { recursive: true });

const errors = [];
const checks = [];

function record(name, ok, detail = '') {
  checks.push({ name, ok, detail });
  console.log(`[${ok ? 'PASS' : 'FAIL'}] ${name}${detail ? ' — ' + detail : ''}`);
  if (!ok) errors.push(`${name}: ${detail}`);
}

async function checkLayout(page, label) {
  const overflow = await page.evaluate(() => {
    return document.documentElement.scrollWidth > window.innerWidth + 2;
  });
  record(`${label} no-horizontal-overflow`, !overflow, overflow ? 'scrollWidth > innerWidth' : '');
}

const browser = await chromium.launch({ headless: true, channel: 'chrome' });

try {
  // 1. CUSTOMER APP (http://127.0.0.1:5173)
  const custCtx = await browser.newContext({ viewport: { width: 390, height: 844 } });
  const page = await custCtx.newPage();
  const consoleErrs = [];
  page.on('console', (m) => { if (m.type() === 'error') consoleErrs.push(m.text()); });
  page.on('pageerror', (e) => consoleErrs.push(e.message));
  page.on('response', (res) => { if (res.status() >= 400) consoleErrs.push(`${res.status()} ${res.url()}`); });

  await page.goto('http://127.0.0.1:5173', { waitUntil: 'networkidle' });
  await page.getByRole('link',{name:'Sign in',exact:true}).first().click();
  await page.screenshot({ path: path.join(OUT, 'customer-login-390.png') });
  await checkLayout(page, 'customer-login-390');

  // Login using quick demo button + submit
  await page.getByRole('button', { name: /Demo Customer/i }).click();
  await page.getByRole('button', { name: /Sign In to ANDIAMO/i }).click();
  await page.waitForSelector('text=Where are we going today?', { timeout: 10000 });
  await page.screenshot({ path: path.join(OUT, 'customer-home-390-light.png') });
  await checkLayout(page, 'customer-home-390-light');

  // Dark mode toggle
  await page.getByRole('button', { name: /Switch to dark mode/i }).click();
  await page.waitForTimeout(300);
  await page.screenshot({ path: path.join(OUT, 'customer-home-390-dark.png') });
  // Switch back to light
  await page.getByRole('button', { name: /Switch to light mode/i }).click();
  await page.waitForTimeout(200);

  // Rides E2E at 390px
  await page.goto('http://127.0.0.1:5173/rides?type=car', { waitUntil: 'networkidle' });
  await page.waitForSelector('text=Estimate Fare & Route', { timeout: 8000 });
  await page.getByRole('button', { name: /Estimate Fare & Route/i }).click();
  await page.waitForSelector('text=Confirm & Request Car', { timeout: 8000 });
  await page.getByRole('button', { name: /Confirm & Request Car/i }).click();
  await page.waitForSelector('text=Trip-Start OTP', { timeout: 8000 });
  await page.waitForTimeout(2500);
  await page.screenshot({ path: path.join(OUT, 'customer-rides-390.png') });
  await checkLayout(page, 'customer-rides-390');

  // Wallet at 390px
  await page.goto('http://127.0.0.1:5173/wallet', { waitUntil: 'networkidle' });
  await page.waitForSelector('text=Unified Wallet', { timeout: 8000 });
  await page.screenshot({ path: path.join(OUT, 'customer-wallet-390.png') });
  await checkLayout(page, 'customer-wallet-390');

  // Desktop 1440px checks across all remaining services
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('http://127.0.0.1:5173/', { waitUntil: 'networkidle' });
  await page.screenshot({ path: path.join(OUT, 'customer-home-1440.png') });
  await checkLayout(page, 'customer-home-1440');

  await page.goto('http://127.0.0.1:5173/food', { waitUntil: 'networkidle' });
  await page.waitForSelector('text=Food Booking & Delivery', { timeout: 8000 });
  await page.waitForTimeout(500);
  await page.screenshot({ path: path.join(OUT, 'customer-food-1440.png') });
  await checkLayout(page, 'customer-food-1440');

  await page.goto('http://127.0.0.1:5173/parcels', { waitUntil: 'networkidle' });
  await page.waitForSelector('text=Parcel & Courier', { timeout: 8000 });
  await page.screenshot({ path: path.join(OUT, 'customer-parcels-1440.png') });
  await checkLayout(page, 'customer-parcels-1440');

  await page.goto('http://127.0.0.1:5173/rentals', { waitUntil: 'networkidle' });
  await page.waitForSelector('text=Car Rentals', { timeout: 8000 });
  await page.waitForTimeout(500);
  await page.screenshot({ path: path.join(OUT, 'customer-rentals-1440.png') });
  await checkLayout(page, 'customer-rentals-1440');

  await page.goto('http://127.0.0.1:5173/intercity', { waitUntil: 'networkidle' });
  await page.waitForSelector('text=Intercity & Person Travel', { timeout: 8000 });
  await page.waitForTimeout(500);
  await page.screenshot({ path: path.join(OUT, 'customer-intercity-1440.png') });
  await checkLayout(page, 'customer-intercity-1440');

  await page.goto('http://127.0.0.1:5173/flights', { waitUntil: 'networkidle' });
  await page.waitForSelector('text=Air Ticket Booking', { timeout: 8000 });
  await page.waitForTimeout(500);
  await page.screenshot({ path: path.join(OUT, 'customer-flights-1440.png') });
  await checkLayout(page, 'customer-flights-1440');

  await page.goto('http://127.0.0.1:5173/profile', { waitUntil: 'networkidle' });
  await page.waitForSelector('text=Profile, Places & Promos', { timeout: 8000 });
  await page.screenshot({ path: path.join(OUT, 'customer-profile-1440.png') });
  await checkLayout(page, 'customer-profile-1440');

  record('customer-console-errors', consoleErrs.length === 0, consoleErrs.join('; '));
  await custCtx.close();

  // 2. DRIVER APP (http://127.0.0.1:5174)
  const drvCtx = await browser.newContext({ viewport: { width: 390, height: 844 } });
  const drvPage = await drvCtx.newPage();
  const drvErrs = [];
  drvPage.on('pageerror', (e) => drvErrs.push(e.message));
  await drvPage.goto('http://127.0.0.1:5174', { waitUntil: 'networkidle' });
  await drvPage.getByRole('button', { name: /Demo Driver/i }).click();
  await drvPage.getByRole('button', { name: /Sign In to ANDIAMO/i }).click();
  await drvPage.waitForSelector('text=Tariqul Islam', { timeout: 8000 });
  await drvPage.waitForTimeout(400);
  await drvPage.screenshot({ path: path.join(OUT, 'driver-jobs-390-light.png') });
  await checkLayout(drvPage, 'driver-jobs-390-light');
  await drvPage.getByRole('button', { name: /Switch to dark mode/i }).click();
  await drvPage.waitForTimeout(200);
  await drvPage.screenshot({ path: path.join(OUT, 'driver-jobs-390-dark.png') });
  record('driver-page-errors', drvErrs.length === 0, drvErrs.join('; '));
  await drvCtx.close();

  // 3. ADMIN APP (http://127.0.0.1:5175)
  const admCtx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  const admPage = await admCtx.newPage();
  const admErrs = [];
  admPage.on('pageerror', (e) => admErrs.push(e.message));
  await admPage.goto('http://127.0.0.1:5175', { waitUntil: 'networkidle' });
  await admPage.getByRole('button', { name: /Demo Admin/i }).click();
  await admPage.getByRole('button', { name: /Sign In to ANDIAMO/i }).click();
  await admPage.waitForSelector('text=Service Volume', { timeout: 8000 });
  await admPage.waitForTimeout(500);
  await admPage.screenshot({ path: path.join(OUT, 'admin-overview-1440-light.png') });
  await checkLayout(admPage, 'admin-overview-1440-light');
  await admPage.getByRole('button', { name: /Switch to dark mode/i }).click();
  await admPage.waitForTimeout(200);
  await admPage.screenshot({ path: path.join(OUT, 'admin-overview-1440-dark.png') });
  record('admin-page-errors', admErrs.length === 0, admErrs.join('; '));
  await admCtx.close();

  // 4. PARTNER APP (http://127.0.0.1:5176)
  const ptCtx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  const ptPage = await ptCtx.newPage();
  const ptErrs = [];
  ptPage.on('pageerror', (e) => ptErrs.push(e.message));
  await ptPage.goto('http://127.0.0.1:5176', { waitUntil: 'domcontentloaded' });
  await ptPage.getByRole('button', { name: /Restaurant Partner/i }).click();
  await ptPage.getByRole('button', { name: /Sign In to ANDIAMO/i }).click();
  await ptPage.waitForSelector('text=Live Kitchen Orders', { timeout: 8000 });
  await ptPage.waitForTimeout(400);
  await ptPage.screenshot({ path: path.join(OUT, 'partner-restaurant-1440.png') });
  await checkLayout(ptPage, 'partner-restaurant-1440');
  record('partner-page-errors', ptErrs.length === 0, ptErrs.join('; '));
  await ptCtx.close();

} finally {
  await browser.close();
}

if (errors.length > 0) {
  console.error('VERIFICATION FAILED:', errors);
  process.exit(1);
}
console.log('ALL PLAYWRIGHT E2E & UI CHECKS PASSED!');
