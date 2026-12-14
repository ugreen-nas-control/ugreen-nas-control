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
    m2: { slots: ['m2-1', 'm2-2', 'm2-3', 'm2-4', 'system'], pcieSlot: false },
    lan: { maxMbit: [10000] },
    led: 'power',
    caseView: 'full',
    caseVariant: 'rear480',
    fan: {
        chip: 'ITE IT8613E',
        fans: { fan1: 'cpu', fan3: 'case', fan4: 'case' },
        kind: 'probe',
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
            status: 'community',
            by: 'mash2k3 (PR 431)',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/pull/431#issuecomment-7715640549',
            note: 'Hardware-verified by the owner on Unraid 7.4.1 with local builds from next at f2b7750. The confirmed probe mapped the CPU to PWM 3 and the case fans to PWM 2 and 4. Fan regulation worked and BIOS duty and enable values returned after both stops in a same-boot remap, a CPU-hot probe abort and forgetting the map via the CLI. The probe must be confirmed before fan control starts.'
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
