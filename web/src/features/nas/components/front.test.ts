import { beforeAll, expect, test } from 'bun:test';
import type { Bay, Hardware, Nvme } from '../../../core/contract';

let frontHtml: typeof import('./front').frontHtml;

// The texts come from window.UNC_I18N; a missing table shows the keys, which is enough here.
beforeAll(async () => {
    (globalThis as { window?: unknown }).window ??= {};
    ({ frontHtml } = await import('./front'));
});

const bays = (n: number): Bay[] => Array.from({ length: n }, (_, i) => ({ bay: i + 1, present: i % 2 === 0, hdd: true, temp: null, standby: false }));
const hw = (model: string, n: number): Hardware => ({ ok: true, model, memory: [], nvme: [], bays: bays(n), net: [] });
const names = (html: string): string[] => [...html.matchAll(/data-led="(\w+)"/g)].map(m => m[1] ?? '');

test('the LED page draws the model front with one paint target per LED', () => {
    // Strip fronts (DXP2800 GT): the LEDs sit in the strip, the bay bars are hidden and carry no target.
    expect(names(frontHtml(hw('DXP2800 GT', 2), { leds: ['power', 'netdev', 'disk1', 'disk2'] })).sort()).toEqual(['disk1', 'disk2', 'netdev', 'power']);
    // Bay bars (DXP6800 Pro): the bars are the drive LEDs, power and LAN sit in the front.
    const pro = frontHtml(hw('DXP6800 Pro', 6), { leds: ['power', 'netdev', 'disk1', 'disk2', 'disk3', 'disk4', 'disk5', 'disk6'] });
    expect(names(pro).sort()).toEqual(['disk1', 'disk2', 'disk3', 'disk4', 'disk5', 'disk6', 'netdev', 'power']);
    expect(pro.match(/data-bay-info="disk\d"/g)).toHaveLength(6);
});

test('the LED page front has the link speed slot, a second LAN LED on request and no bay details', () => {
    for (const model of ['DXP2800 GT', 'DXP6800 Pro', 'DX4600 Pro']) {
        const html = frontHtml(hw(model, 2), { leds: ['power', 'netdev', 'disk1', 'disk2'] });
        expect(html.match(/data-link-speed/g)).toHaveLength(1);
        expect(html).not.toContain('netdev2');
        expect(html).not.toContain('class="role"');
    }
    for (const model of ['DXP2800 GT', 'iDX6011 Pro']) expect(names(frontHtml(hw(model, 2), { leds: ['power', 'netdev', 'netdev2'] }))).toContain('netdev2');
});

test('without the LED option the front is the Overview one', () => {
    const html = frontHtml(hw('DXP6800 Pro', 6));
    expect(html).not.toContain('data-led');
    expect(html).not.toContain('data-bay-info');
    expect(html).not.toContain('data-link-speed');
    expect(html).toContain('class="role"');
});

test('an all-flash model keeps the internal system SSD out of the four M.2 bays', async () => {
    const { withM2Bays } = await import('./front');
    const nvme = (id: string, pci: string, slot: string): Nvme => ({ id, model: id, size_bytes: 1, slot, pci, temp: null, boot: false });
    const all = [
        nvme('nvme0', '0000:01:00.0', 'm2-1'),
        nvme('nvme3', '0000:02:00.0', 'm2-2'),
        nvme('nvme1', '0000:73:00.0', 'm2-3'),
        nvme('nvme2', '0000:75:00.0', 'system'),
        nvme('nvme4', '0000:76:00.0', 'm2-4')
    ];
    const ids = (nv: Nvme[]) => withM2Bays({ model: 'DXP480T Plus', nvme: nv, bays: [] as Bay[] }).bays?.map(b => b.id);
    expect(ids(all)).toEqual(['nvme0', 'nvme3', 'nvme1', 'nvme4']);
    // A slot number places the SSD even when the PCIe order differs.
    expect(ids([nvme('a', '0000:76:00.0', 'm2-1'), nvme('b', '0000:01:00.0', 'm2-2')])).toEqual(['a', 'b', undefined, undefined]);
    // Plain "m2" (an older backend) keeps the PCIe order, and a missing SSD leaves its bay empty.
    expect(ids([nvme('x', '0000:02:00.0', 'm2'), nvme('y', '0000:01:00.0', 'm2')])).toEqual(['y', 'x', undefined, undefined]);
});
