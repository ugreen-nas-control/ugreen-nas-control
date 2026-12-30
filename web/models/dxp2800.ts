import type { Model } from './schema';

const SUB2_REPORT = {
    by: 'Morpho-54 (issue 433)',
    version: '6.0.0',
    date: '2026-12-15',
    ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/433'
};

export default {
    id: 'dxp2800',
    name: 'DXP2800',
    series: 'DXP',
    dmiPattern: '^DXP2800$',
    fixtureDmi: 'DXP2800',
    cpu: 'Intel N100',
    ram: { type: 'DDR5', mt: 4800 },
    bays: 2,
    m2Slots: 2,
    m2: { slots: ['m2-1', 'm2-2'], pcieSlot: false },
    lan: { maxMbit: [2500] },
    led: 'bays',
    caseView: 'full',
    caseVariant: 'rear2800',
    fan: {
        chip: 'ITE IT8613E',
        fans: { fan3: 'case' },
        kind: 'probe',
        minPctFloor: 25,
        watchdog: {
            status: 'community',
            ...SUB2_REPORT,
            note: 'On SUB2 BIOS EM_DXP2800_SUB2_V1.0.27 the diagnostic showed an armed 300 s timer with 0x71=00 and 0x72=80, last fed 34 s before the sample. PauloJSPereira confirmed that the watchdog feed stopped resets on a DXP2800 in #392.'
        }
    },
    verified: {
        leds: {
            status: 'community',
            ...SUB2_REPORT,
            note: 'LEDs reported working and the Intel LPSS I2C1 path read back successfully on SUB2 BIOS EM_DXP2800_SUB2_V1.0.27. On SUB2 BIOS EM_DXP2800S_SUB2_V1.0.11, DanielRuppen confirmed bay order with Identify and operation after reboot (#214). Set lpss_leds="0" to disable that path. Boards from December 2025 (V1.2, rev 251215) use LED chip 0xc5b2 and need a frame without an LED ID. An owner confirmed that SMBus frame with miskcoo\'s tool (issue 128). Plugin testing of that board revision is open.'
        },
        fans: {
            status: 'community',
            ...SUB2_REPORT,
            note: 'The SUB2 report shows an IT8613E, a confirmed case fan on header 3, and a running fan daemon. DanielRuppen also reported a fan on tach 3 in #244. On plugin 6.1.0, d4nnltd reported fan control working after the fan probe found the case fan on PWM3/fan3, at about 1000 rpm on the Standard profile (#462). The fan probe finds which output drives each fan, and control stays off until its result is confirmed.'
        },
        case: {
            status: 'community',
            ...SUB2_REPORT,
            note: "Case view reported working on SUB2, with both bays, both M.2 slots and the LAN port detected. DanielRuppen also confirmed these checks in #244. The drawing follows UGREEN's manual and photos, with the two M.2 slots on the inner left wall and the SO-DIMM socket in the bottom panel."
        },
        sensors: {
            status: 'community',
            ...SUB2_REPORT,
            note: 'CPU and drive temperatures read successfully on SUB2. DanielRuppen also confirmed CPU temperature in #244.'
        },
        panel: {
            status: 'partial',
            ...SUB2_REPORT,
            note: 'The owner reported the front panel works. The diagnostic read both buttons in the released state. Button events and beeper playback still need direct confirmation.'
        }
    },
    sources: [
        'https://datacenterdisk.com/nas-devices/ugreen',
        'https://nascompares.com/2024/02/05/the-ugreen-nasync-dxp-nas-series-should-you-buy/',
        'https://github.com/miskcoo/ugreen_leds_controller/issues/128',
        'https://github.com/miskcoo/ugreen_leds_controller/issues/133',
        'https://github.com/IT-Kuny/UGREEN-DXP-FAN-NAS-Driver'
    ],
    note: 'Two bays, two M.2 slots, one 2.5G LAN port. The V1.2 board (December 2025) has a new LED chip: the plugin falls back to the frame UGREEN ships for it, confirmed on a V1.2 board with miskcoo\'s tool, not yet with this plugin. SUB2 boards (BIOS EM_DXP2800S_SUB2) put the LED controller behind an Intel I2C controller without a kernel driver: the plugin drives them by default (lpss_leds="0" in leds.cfg turns that off); LEDs confirmed on a SUB2 board (#214), bay order right, reboot confirmed; ugreen-led-i2c lpss-probe checks the board without changing an LED.',
    shots: true
} satisfies Model;
