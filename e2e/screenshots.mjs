import { mkdirSync, writeFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { startServer, startBrowser, chromePath } from './harness.mjs';
import { quantizePNG } from './png.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const out = join(root, 'docs', 'img');
const group = 'WMT26AX1S1';
const maxBytes = 150 * 1024;

const shots = [
    { file: 'day-light.png', view: 'day', theme: 'light', ready: `document.querySelectorAll('#view .ev-card').length > 0` },
    { file: 'week-dark.png', view: 'week', theme: 'dark', ready: `document.querySelectorAll('#view .wk-cell').length > 0` },
];

if (!chromePath) {
    console.error('Brak Chrome; ustaw CHROME_PATH.');
    process.exit(1);
}

mkdirSync(out, { recursive: true });
const server = await startServer();
const browser = await startBrowser();
const { page } = browser;
let failed = false;
try {
    await page.viewport(390, 844, true, 2);
    for (const shot of shots) {
        await page.goto(server.base + '/?landing');
        await page.eval(`localStorage.clear(); localStorage.setItem('settings', JSON.stringify({ theme: ${JSON.stringify(shot.theme)} })); true`);
        await page.goto(`${server.base}/plan/${group}?view=${shot.view}`);
        await page.waitFor(shot.ready, 10000);
        await page.eval(`document.fonts.ready.then(() => true)`);
        await page.eval(`document.getElementById('staleBanner').classList.add('hidden'), document.querySelectorAll('#notice').forEach(n => n.classList.remove('show')), window.scrollTo(0, 0), true`);
        await new Promise(r => setTimeout(r, 400));
        const png = quantizePNG(await page.screenshot());
        writeFileSync(join(out, shot.file), png);
        const kb = (png.length / 1024).toFixed(0);
        console.log(`${shot.file}: ${kb} KB`);
        if (png.length >= maxBytes) {
            console.error(`${shot.file} ma ${kb} KB, limit to ${maxBytes / 1024} KB`);
            failed = true;
        }
    }
    if (page.errors.length) {
        console.error('Błędy na stronie:', page.errors);
        failed = true;
    }
} finally {
    await browser.stop();
    server.stop();
}
process.exit(failed ? 1 : 0);
