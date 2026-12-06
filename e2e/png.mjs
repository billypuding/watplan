import { deflateSync, inflateSync } from 'node:zlib';

const SIGNATURE = Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]);

const crcTable = new Int32Array(256).map((_, n) => {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    return c;
});

function crc32(buf) {
    let c = -1;
    for (const b of buf) c = crcTable[(c ^ b) & 0xff] ^ (c >>> 8);
    return (c ^ -1) >>> 0;
}

function chunk(type, data) {
    const head = Buffer.alloc(8);
    head.writeUInt32BE(data.length, 0);
    head.write(type, 4, 'latin1');
    const crc = Buffer.alloc(4);
    crc.writeUInt32BE(crc32(Buffer.concat([head.subarray(4), data])), 0);
    return Buffer.concat([head, data, crc]);
}

function paeth(a, b, c) {
    const p = a + b - c;
    const pa = Math.abs(p - a), pb = Math.abs(p - b), pc = Math.abs(p - c);
    return pa <= pb && pa <= pc ? a : pb <= pc ? b : c;
}

function unfilter(raw, width, height, bpp) {
    const stride = width * bpp;
    const out = Buffer.alloc(stride * height);
    for (let y = 0; y < height; y++) {
        const type = raw[y * (stride + 1)];
        const src = raw.subarray(y * (stride + 1) + 1, (y + 1) * (stride + 1));
        const row = out.subarray(y * stride, (y + 1) * stride);
        const prev = y > 0 ? out.subarray((y - 1) * stride, y * stride) : null;
        for (let x = 0; x < stride; x++) {
            const a = x >= bpp ? row[x - bpp] : 0;
            const b = prev ? prev[x] : 0;
            const c = prev && x >= bpp ? prev[x - bpp] : 0;
            const pred = [0, a, b, (a + b) >> 1, paeth(a, b, c)][type];
            row[x] = (src[x] + pred) & 0xff;
        }
    }
    return out;
}

function refilter(pixels, width, height, bpp) {
    const stride = width * bpp;
    const out = Buffer.alloc((stride + 1) * height);
    const line = Buffer.alloc(stride);
    for (let y = 0; y < height; y++) {
        const row = pixels.subarray(y * stride, (y + 1) * stride);
        const prev = y > 0 ? pixels.subarray((y - 1) * stride, y * stride) : null;
        let best = 0, bestScore = Infinity, bestLine = null;
        for (let type = 0; type < 5; type++) {
            let score = 0;
            for (let x = 0; x < stride; x++) {
                const a = x >= bpp ? row[x - bpp] : 0;
                const b = prev ? prev[x] : 0;
                const c = prev && x >= bpp ? prev[x - bpp] : 0;
                const pred = [0, a, b, (a + b) >> 1, paeth(a, b, c)][type];
                const v = (row[x] - pred) & 0xff;
                line[x] = v;
                score += v < 128 ? v : 256 - v;
            }
            if (score < bestScore) {
                bestScore = score;
                best = type;
                bestLine = Buffer.from(line);
            }
        }
        out[y * (stride + 1)] = best;
        bestLine.copy(out, y * (stride + 1) + 1);
    }
    return out;
}

export function optimizePNG(png) {
    if (!png.subarray(0, 8).equals(SIGNATURE)) throw new Error('to nie jest PNG');
    let offset = 8, header = null;
    const idat = [], rest = [];
    while (offset < png.length) {
        const length = png.readUInt32BE(offset);
        const type = png.toString('latin1', offset + 4, offset + 8);
        const data = png.subarray(offset + 8, offset + 8 + length);
        if (type === 'IHDR') header = data;
        else if (type === 'IDAT') idat.push(data);
        else if (type !== 'IEND') rest.push(chunk(type, data));
        offset += length + 12;
    }
    const width = header.readUInt32BE(0), height = header.readUInt32BE(4);
    const depth = header[8], colorType = header[9], interlace = header[12];
    const channels = { 2: 3, 6: 4 }[colorType];
    if (depth !== 8 || !channels || interlace) return png;
    const pixels = unfilter(inflateSync(Buffer.concat(idat)), width, height, channels);
    let data = pixels, bpp = channels, ihdr = header;
    if (channels === 4 && pixels.every((v, i) => i % 4 !== 3 || v === 255)) {
        data = Buffer.alloc(width * height * 3);
        for (let i = 0, j = 0; i < pixels.length; i += 4, j += 3) pixels.copy(data, j, i, i + 3);
        bpp = 3;
        ihdr = Buffer.from(header);
        ihdr[9] = 2;
    }
    const body = deflateSync(refilter(data, width, height, bpp), { level: 9, memLevel: 9 });
    return Buffer.concat([SIGNATURE, chunk('IHDR', ihdr), ...rest, chunk('IDAT', body), chunk('IEND', Buffer.alloc(0))]);
}

function boxStats(box) {
    let n = 0;
    const sum = [0, 0, 0], sq = [0, 0, 0];
    for (const c of box) {
        n += c[3];
        for (let a = 0; a < 3; a++) {
            sum[a] += c[a] * c[3];
            sq[a] += c[a] * c[a] * c[3];
        }
    }
    const err = [0, 1, 2].map(a => sq[a] - sum[a] * sum[a] / n);
    return { n, mean: sum.map(v => Math.round(v / n)), err };
}

function medianCut(counts, size) {
    let boxes = [[...counts.entries()].map(([key, n]) => [key >> 16 & 255, key >> 8 & 255, key & 255, n])];
    let stats = boxes.map(boxStats);
    while (boxes.length < size) {
        let pick = -1, pickErr = 0, pickAxis = 0;
        stats.forEach((st, i) => {
            if (boxes[i].length < 2) return;
            st.err.forEach((e, axis) => {
                if (e > pickErr) { pickErr = e; pick = i; pickAxis = axis; }
            });
        });
        if (pick < 0) break;
        const box = boxes[pick].sort((a, b) => a[pickAxis] - b[pickAxis]);
        const total = stats[pick].n;
        let acc = 0, cut = 1;
        for (let i = 0; i < box.length - 1; i++) {
            acc += box[i][3];
            if (acc >= total / 2) { cut = i + 1; break; }
        }
        const left = box.slice(0, cut), right = box.slice(cut);
        boxes.splice(pick, 1, left, right);
        stats.splice(pick, 1, boxStats(left), boxStats(right));
    }
    return stats.map(st => st.mean);
}

export function quantizePNG(png, size = 256) {
    const optimized = optimizePNG(png);
    let offset = 8, header = null;
    const idat = [];
    while (offset < optimized.length) {
        const length = optimized.readUInt32BE(offset);
        const type = optimized.toString('latin1', offset + 4, offset + 8);
        const data = optimized.subarray(offset + 8, offset + 8 + length);
        if (type === 'IHDR') header = data;
        if (type === 'IDAT') idat.push(data);
        offset += length + 12;
    }
    if (header[9] !== 2) return optimized;
    const width = header.readUInt32BE(0), height = header.readUInt32BE(4);
    const rgb = unfilter(inflateSync(Buffer.concat(idat)), width, height, 3);
    const counts = new Map();
    for (let i = 0; i < rgb.length; i += 3) {
        const key = rgb[i] << 16 | rgb[i + 1] << 8 | rgb[i + 2];
        counts.set(key, (counts.get(key) || 0) + 1);
    }
    const toRGB = (k) => [k >> 16 & 255, k >> 8 & 255, k & 255];
    let palette;
    if (counts.size <= size) {
        palette = [...counts.keys()].map(toRGB);
    } else {
        const byCount = [...counts.entries()].sort((a, b) => b[1] - a[1]);
        const exact = byCount.slice(0, size / 2);
        palette = [...exact.map(([k]) => toRGB(k)), ...medianCut(new Map(byCount.slice(size / 2)), size - exact.length)];
    }
    const nearest = new Map();
    const indexOf = (r, g, b) => {
        const key = r << 16 | g << 8 | b;
        let hit = nearest.get(key);
        if (hit !== undefined) return hit;
        let best = 0, bestDist = Infinity;
        palette.forEach((p, i) => {
            const d = (p[0] - r) ** 2 + (p[1] - g) ** 2 + (p[2] - b) ** 2;
            if (d < bestDist) { bestDist = d; best = i; }
        });
        nearest.set(key, best);
        return best;
    };
    const indexed = Buffer.alloc(width * height);
    for (let i = 0, j = 0; i < rgb.length; i += 3, j++) indexed[j] = indexOf(rgb[i], rgb[i + 1], rgb[i + 2]);
    const raw = Buffer.alloc((width + 1) * height);
    for (let y = 0; y < height; y++) indexed.copy(raw, y * (width + 1) + 1, y * width, (y + 1) * width);
    const ihdr = Buffer.from(header);
    ihdr[9] = 3;
    const plte = Buffer.from(palette.flat());
    return Buffer.concat([SIGNATURE, chunk('IHDR', ihdr), chunk('PLTE', plte), chunk('IDAT', deflateSync(raw, { level: 9, memLevel: 9 })), chunk('IEND', Buffer.alloc(0))]);
}
