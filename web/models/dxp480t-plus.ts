import type { Model } from './schema';

export default {
    id: 'dxp480t-plus',
    name: 'DXP480T Plus',
    series: 'DXP',
    dmiPattern: '^DXP480T',
    fixtureDmi: 'DXP480T Plus',
    cpu: 'Intel Core i5-1235U',
    ram: { type: 'DDR5', mt: 4800 },
    bays: 0,
    m2Slots: 4,
    m2: { slots: ['m2-1', 'm2-2', 'm2-3', 'm2-4'], pcieSlot: false },
    lan: { maxMbit: [10000] },
    led: 'power',
    caseView: 'full',
    caseVariant: 'rear480',
    fan: {
        chip: 'ITE IT8613E',
        fans: { fan2: 'cpu', fan3: 'case', fan4: 'case' },
        minPctFloor: 25
    },
    verified: {
        leds: {
            status: 'partial',
            by: 'users',
            ref: 'https://github.com/miskcoo/ugreen_leds_controller/issues/6',
            note: 'Only the power LED works; the model has no drive bays. A 5.5.0 owner (#271) reports the LEDs do not work there: LED probe failed, 0 LEDs; the power LED blinks white at power-on.'
        },
        fans: {
            status: 'expected',
            note: "Built-in wiring from UGREEN's own driver, no fan probe: cpu fan on header 3, case fans on headers 2 and 4 (its rpm sample reads fan3 as the cpu fan, fan2 and fan4 as system fans; header 4's control register is 0x1e). A fan probe on a DXP480T Plus found each output on the tach of the same number. The plugin's fan ids are fixed by role, so the cpu fan on header 3 shows as fan2. Never below 25 % like every IT8613E model without a measured floor. Fan control is off until the owner switches it on. On one box with it on, the cpu fan (pwm3, shown as fan2) followed the daemon's target from 41 % to 89 % in 5 s steps (pwm 105 to 227, 2198 to 3901 rpm) and the case fans (pwm2, pwm4) held the 25 % floor (pwm 64, about 2100 and 1900 rpm). Driven one role at a time with the daemon stopped, `set case 70` moved only pwm2 and pwm4 (179, 5192 and 4927 rpm) and `set cpu 60` only pwm3 (153, 2934 rpm), each `restore` wrote back pwm 60, 127, 60. On stop the BIOS values came back exactly (pwm 60, 127, 60, manual). The IT8613E watchdog is not used here and its BIOS state was not read, so whether it recovers a frozen box is untested."
        },
        case: {
            status: 'partial',
            by: 'datarepos76 (issue 271)',
            version: '5.5.0',
            date: '2026-11-08',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/271',
            note: "Drawn after UGREEN's manual (front, rear ports, four M.2 slots 01 to 04, two SO-DIMM sockets); which SSD sits in which slot is assumed from the PCIe order. Works on 5.5.0 (#271): no bays, one LAN port and the M.2 drives are listed; the diag found five NVMe drives where the registry has four slots, all shown as plain m2, so the slot order is still unconfirmed."
        },
        sensors: {
            status: 'community',
            by: 'datarepos76 (issue 271)',
            version: '5.5.0',
            date: '2026-11-08',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/271',
            note: 'Reported working by an owner on 5.5.0 (#271): CPU temperature check ok (coretemp 55 C), NVMe temperatures read.'
        },
        panel: {
            status: 'partial',
            by: 'datarepos76 (issue 271)',
            version: '5.5.0',
            date: '2026-11-08',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/271',
            note: 'An owner on 5.5.0 (#271) ticked the front panel as working. The diag reads real pad registers (power 0xFD6E0810 = 0x44000100, reset 0xFD6E0770 = 0x44000102) and both buttons read released; a panel buttons --watch test is still open.'
        }
    },
    sources: ['https://ai.ugreen.com/products/ugreen-nasync-dxp480t-plus-nas-storage', 'https://github.com/miskcoo/ugreen_leds_controller/issues/6'],
    note: 'All-flash model: no SATA bays, four M.2 slots (shown as drives in the case view), one 10G LAN port. Only the power LED works.',
    shots: false
} satisfies Model;
