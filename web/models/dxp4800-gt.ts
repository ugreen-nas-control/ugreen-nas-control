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
            version: '6.1.0',
            date: '2026-12-31',
            note: 'AMD DesignWare via /dev/mem. On Tower (6.2.0-next.000465), Identify lit bay 2 white (seen at the box), power white, network green and the sleeping bays pulsed orange; an RGB write, Identify and restoration matched controller readback. VSeidel-Lab confirmed SMBus block writes with the upstream CLI on two TrueNAS/HexOS units and left-to-right SATA bay order on one.'
        },
        fans: {
            status: 'verified',
            by: 'maintainer (tower)',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/152',
            version: '6.1.0',
            date: '2026-12-31',
            note: 'CPU and case fan roles verified. On Tower (6.2.0-next.000465), the case fan went from 782 to 1151 rpm at a manual 60%, both fans reported RPM and returned to BIOS automatic control on restore.'
        },
        case: {
            status: 'verified',
            by: 'maintainer (tower)',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/152',
            version: '6.1.0',
            date: '2026-12-31',
            note: 'Inside view drawn from the service panel. LAN 1 is eth0 (checked by unplugging it). Tower (6.2.0-next.000465) reported all four bays, both M.2 slots (m2-1, m2-2), both LAN interfaces and both RAM modules. Physical RAM and M.2 numbering remains provisional.'
        },
        sensors: {
            status: 'verified',
            by: 'maintainer (tower)',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/152',
            version: '6.1.0',
            date: '2026-12-31',
            note: 'CPU temperature (k10temp), board temperature from the IT5571, NVMe and disk temperatures. On Tower (6.2.0-next.000465), CPU, board, both NVMe and both NIC temperatures were reported. The disks stayed in standby.'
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
