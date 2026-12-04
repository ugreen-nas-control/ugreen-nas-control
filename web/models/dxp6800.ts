import type { Model } from './schema';

export default {
    id: 'dxp6800',
    name: 'DXP6800 / DXP6800 Plus',
    series: 'DXP',
    dmiPattern: '^DXP6800( Plus|\\+)?$',
    fixtureDmi: 'DXP6800 Plus',
    cpu: null,
    ram: null,
    bays: 6,
    m2Slots: 2,
    m2: { slots: ['m2-1', 'm2-2', 'system'], pcieSlot: true },
    lan: null,
    led: 'bays',
    caseView: 'full',
    caseVariant: 'rear6800',
    fan: { chip: 'ITE IT8613E', fans: { fan2: 'cpu', fan3: 'case', fan4: 'case' }, kind: 'probe', minPctFloor: 25 },
    verified: {
        leds: {
            status: 'community',
            by: 'LiboGuo (issue 386)',
            version: '5.8.0',
            date: '2026-12-04',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/386',
            note: "Reported working on a DXP6800 Plus. UGREEN's LED driver lists the plain DXP6800 with another frame; the plain DXP6800 was not tested."
        },
        fans: {
            status: 'community',
            by: 'LiboGuo (issue 386)',
            version: '5.8.0',
            date: '2026-12-04',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/386',
            note: "Reported working on a DXP6800 Plus: the fan probe agrees with UGREEN's wiring (cpu on header 2, case fans on headers 3 and 4). Fan control stays off until you confirm the result of the fan probe. The plain DXP6800 was not tested."
        },
        case: {
            status: 'community',
            by: 'LiboGuo (issue 386)',
            version: '5.8.0',
            date: '2026-12-04',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/386',
            note: 'Reported working on a DXP6800 Plus: six bays, M.2 slots m2-1, m2-2 and system. Drawn like the DXP6800 Pro; the plain DXP6800 was not tested.'
        },
        sensors: {
            status: 'community',
            by: 'LiboGuo (issue 386)',
            version: '5.8.0',
            date: '2026-12-04',
            ref: 'https://github.com/ugreen-nas-control/ugreen-nas-control/issues/386',
            note: 'Reported working on a DXP6800 Plus. The plain DXP6800 was not tested.'
        },
        panel: {
            status: 'expected',
            note: 'Both buttons read as released on a DXP6800 Plus; a press and the beeper are not confirmed.'
        }
    },
    sources: ['https://github.com/ugreen-opensource/kernel-6.12'],
    note: 'Six bays. LEDs, fans, case view and sensors reported working on a DXP6800 Plus; the plain DXP6800 has not been reported. Fan control after a fan probe.',
    shots: false,
    fixture: { cpu: 'Intel Core i5-1235U', ram: { type: 'DDR5', mt: 4800 } }
} satisfies Model;
