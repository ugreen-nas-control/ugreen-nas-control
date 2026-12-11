import type { Model } from './schema';

export default {
    id: 'dxp4800-gt',
    name: 'DXP4800 GT',
    series: 'DXP',
    dmiPattern: '^DXP4800.*GT',
    fixtureDmi: 'DXP4800 GT',
    cpu: 'AMD Ryzen Embedded R2514',
    ram: { type: 'DDR4', mt: 3200 },
    bays: 4,
    m2Slots: 2,
    m2: { slots: ['m2-1', 'm2-2'], pcieSlot: false },
    lan: { maxMbit: [10000, 10000] },
    led: 'bays',
    caseView: 'full',
    caseVariant: 'rear4800',
    fan: {
        chip: 'ITE IT5571 embedded controller',
        fans: { fan1: 'cpu', fan3: 'case' },
        watchdog: { status: 'expected', note: 'Registers from the driver UGREEN ships; no armed watchdog seen on a device with this plugin yet.' }
    },
    verified: {
        leds: {
            status: 'verified',
            by: 'maintainer (tower)',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/152',
            version: '5.7.0',
            date: '2026-11-30',
            note: 'Through /dev/mem on the AMD DesignWare I2C controller. Identify per bay and power LED colours seen on the box. VSeidel-Lab also confirmed SMBus block writes with the upstream v0.4-beta CLI on two TrueNAS/HexOS units and left-to-right SATA bay order on one of them.'
        },
        fans: {
            status: 'verified',
            by: 'maintainer (tower)',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/152',
            version: '5.7.0',
            date: '2026-11-30',
            note: 'CPU fan and case fan measured; the roles are not swapped.'
        },
        case: {
            status: 'verified',
            by: 'maintainer (tower)',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/152',
            version: '5.7.0',
            date: '2026-11-30',
            note: 'Inside view drawn from the service panel. LAN 1 is eth0 (checked by unplugging it). RAM/M.2 slot numbering assumed, open an issue if your box differs.'
        },
        sensors: {
            status: 'verified',
            by: 'maintainer (tower)',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/152',
            version: '5.7.0',
            date: '2026-11-30',
            note: 'CPU temperature (k10temp), board temperature from the IT5571, NVMe and disk temperatures.'
        },
        panel: { status: 'expected', note: "Buttons from UGREEN's driver source; the vendor driver has no beeper for this model." }
    },
    sources: [
        'https://ai.ugreen.com/products/ugreen-nasync-dxp4800-gt-4-bay-nas-storage',
        'https://github.com/miskcoo/ugreen_leds_controller/pull/100#issuecomment-7604778697'
    ],
    note: 'Four bays (SATA or U.2), two M.2 slots, two 10G LAN ports. Fan control through the IT5571 embedded controller; LEDs through /dev/mem.',
    shots: true
} satisfies Model;
