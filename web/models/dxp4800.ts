import type { Model } from './schema';

export default {
    id: 'dxp4800',
    name: 'DXP4800 Plus / Pro',
    series: 'DXP',
    dmiPattern: '^DXP4800 (Plus|Pro)$',
    fixtureDmi: 'DXP4800 Plus',
    cpu: 'Intel Pentium Gold 8505 (Plus), Core i3-1315U (Pro)',
    ram: { type: 'DDR5', mt: 4800 },
    bays: 4,
    m2Slots: 2,
    m2: { slots: ['m2-1', 'm2-2', 'system'], pcieSlot: false },
    lan: { maxMbit: [10000, 2500] },
    led: 'bays',
    caseView: 'full',
    caseVariant: 'rear4800',
    fan: {
        chip: 'ITE IT8613E',
        fans: { fan2: 'cpu', fan3: 'case' },
        kind: 'probe',
        minPctFloor: 25,
        watchdog: {
            status: 'expected',
            note: 'Expected, from the vendor driver and the kernel it87_wdt: the plugin only feeds a timer it sees counting, never arms it, and yields to it87_wdt. Not confirmed on this hardware.'
        }
    },
    verified: {
        leds: {
            status: 'community',
            by: 'users, ivolution (issue 266)',
            version: '5.5.0',
            date: '2026-11-07',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/266',
            note: 'Reported working by users of the Plus and the Pro (miskcoo issue 121). Plus owners on 5.5.0 (#266) and 6.0.0 (#441) report LED control working and six LEDs at 0x3a.'
        },
        fans: {
            status: 'community',
            by: 'ivolution (issue 266)',
            version: '5.5.0',
            date: '2026-11-07',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/266',
            note: "Plus owners on 5.5.0 (#266) and 6.0.0 (#440, #441) confirmed IT8613E fans working after the probe. The Plus used PWM2 for CPU and PWM3 for case, matching UGREEN's driver. The fan probe finds which output drives each fan and fan control stays off until its result is confirmed."
        },
        case: {
            status: 'community',
            by: 'ivolution (issue 184)',
            version: '5.2.0',
            date: '2026-11-05',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/184',
            note: "Front and rear confirmed by a Plus owner. The two M.2 slots of the underside panel are printed M2-KEYM1 (next to the RAM) and M2-KEYM3 on the board, shown as M.2-1 and M.2-3 (UGREEN's photos agree); the third slot, M2-KEYM2, is inside the case and reported as the system slot. The Plus inside view follows the owner photo in #297: overlapping RAM sockets at the right, M2-KEYM1 beside the RAM and M2-KEYM3 farther left. The owner confirmed the SSD-to-slot mapping in #297: root port 00:06.2 is M2-KEYM1 beside the RAM, 00:06.0 is M2-KEYM3 farther left (API slots m2-1 and m2-2 respectively). The owner also confirmed the physical RAM labels: DIMM1 is the upper socket nearer the service cover, DIMM2 the lower socket nearer the PCB. The internal M2-KEYM2 is root port 00:1c.4, from two Plus owners' reports of the boot SSD there (#365, #375); the inside view does not draw it. A Pro owner's diagnostic lists the same three root ports with the boot SSD on 00:1c.4 (#391), so the Pro uses the same slot map; the Pro inside view keeps the manual layout and was not compared. Matching software memory entries to those sockets remains unconfirmed. Works on 5.5.0 too (#266)."
        },
        sensors: {
            status: 'community',
            by: 'coen-vs (issue 440)',
            version: '6.0.0',
            date: '2026-12-16',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/440',
            note: 'Sensors reported working on a DXP4800 Plus. The ACPI thermal zone stays at about 28 C on that model (#266, #440), so the plugin omits it as a mainboard temperature.'
        },
        panel: {
            status: 'partial',
            by: 'ivolution (issue 266)',
            version: '5.5.0',
            date: '2026-11-07',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/266',
            note: 'Beeper: confirmed by a Plus owner. Buttons: the pad registers read real values (power 0xFD6A0980 = 0x04000100, reset 0xFD6D0A10 = 0x84000102). panel buttons --watch saw the reset button (down and up, held 0.60 s) but never the power button. The power button is a standard ACPI power button (/proc/bus/input/devices: Power Button, PNP0C0C/button/input0) that Unraid handles itself: set Settings > Power Options > Power Button there. The panel pad cannot read it, so the plugin’s shutdown on a held power button does not apply on this model. The button also starts the box from off.'
        }
    },
    sources: [
        'https://ai.ugreen.com/products/ugreen-nasync-dxp4800-plus-nas-storage',
        'https://ai.ugreen.com/products/ugreen-nasync-dxp4800-pro-4-bay-nas',
        'https://nascompares.com/2025/11/14/new-ugreen-dxp4800-pro-and-dxp4800s-nas-revealed/',
        'https://github.com/smashah/ugreen-dxp-fan-cli'
    ],
    note: 'Four bays, two M.2 slots, one 10G and one 2.5G LAN port. Fan control after a fan probe.',
    shots: true,
    fixture: { cpu: 'Intel Pentium Gold 8505' }
} satisfies Model;
