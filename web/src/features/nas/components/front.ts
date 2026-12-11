// The drawn front of a NAS: bays with their drives, the status LEDs and the ports. Pure markup without page state:
// the plugin (app.ts) puts it into the case view, the Pages site draws the same thing from the models registry.
import type { Bay, Hardware, Nvme } from '../../../core/contract';
import { degCompact, fmtSize, speedText, tempClass } from '../../../core/format';
import { escapeHtml } from '../../../core/html';
import { type Key, t } from '../text';

export const SOCKET = {
    usbc: '<svg viewBox="0 0 40 18"><rect x="3" y="3" width="34" height="12" rx="6" class="shell"/><rect x="9" y="7" width="22" height="4" rx="2" class="tongue"/></svg>',
    usba: '<svg viewBox="0 0 40 20"><rect x="2" y="2" width="36" height="16" rx="2" class="shell"/><rect x="6" y="8" width="28" height="5" class="tongue blue"/></svg>',
    usb2: '<svg viewBox="0 0 40 20"><rect x="2" y="2" width="36" height="16" rx="2" class="shell"/><rect x="6" y="8" width="28" height="5" class="tongue"/></svg>',
    hdmi: '<svg viewBox="0 0 48 20"><path d="M3 3h42v8l-5 6H8l-5-6z" class="shell"/><rect x="9" y="7" width="30" height="4" class="tongue"/></svg>',
    sd: '<svg viewBox="0 0 48 12"><rect x="1" y="3" width="46" height="6" rx="1" class="shell"/><rect x="5" y="5.2" width="38" height="1.6" rx=".8" class="tongue"/></svg>',
    usb2x2: '<svg viewBox="0 0 40 36"><rect x="2" y="2" width="36" height="14" rx="2" class="shell"/><rect x="6" y="7" width="28" height="4" class="tongue"/><rect x="2" y="20" width="36" height="14" rx="2" class="shell"/><rect x="6" y="25" width="28" height="4" class="tongue"/></svg>',
    dc: '<svg viewBox="0 0 32 32"><circle cx="16" cy="16" r="13" class="shell"/><circle cx="16" cy="16" r="5" class="tongue"/><circle cx="16" cy="16" r="1.6" class="pins"/></svg>',
    reset: '<svg viewBox="0 0 20 20"><circle cx="10" cy="10" r="7" class="shell"/><circle cx="10" cy="10" r="2" class="tongue"/></svg>',
    jack: '<svg viewBox="0 0 32 32"><circle cx="16" cy="16" r="12" class="shell"/><circle cx="16" cy="16" r="6" class="tongue"/></svg>',
    power: '<svg viewBox="0 0 28 28"><circle cx="14" cy="14" r="11" class="shell"/><path d="M14 7v7M9.8 9.6a6 6 0 1 0 8.4 0" fill="none" stroke="#8f99a4" stroke-width="2" stroke-linecap="round"/></svg>',
    ac: '<svg viewBox="0 0 56 34"><rect x="2" y="2" width="52" height="30" rx="3" class="shell"/><rect x="14" y="8" width="8" height="12" rx="1" class="tongue"/><rect x="34" y="8" width="8" height="12" rx="1" class="tongue"/><rect x="24" y="22" width="8" height="6" rx="1" class="tongue"/></svg>'
};

// Sockets per model as [drawing, label]; rear labels are i18n keys, a LAN port is ['lan', index of
// the interface] in the order it sits on the panel.
// pcie: the model has a PCIe slot. Any model not listed is drawn like the DXP6800 Pro.
// strip: front strip with a power button and one LED per LAN / bay, bay bars hidden (DXP2800 GT, after its panel).
// fan: the rear fan behind its dust filter. hint: i18n key of the note below the inside view.
export type SocketKind = keyof typeof SOCKET;
export type RearPort = ['lan', number] | [SocketKind, Key];
export interface CaseModel {
    front: [SocketKind, string][];
    rear: RearPort[];
    rear6800?: boolean;
    rear4800?: boolean;
    rear2800?: boolean;
    gt?: boolean;
    lan?: string;
    dc?: string;
    rear6011?: boolean;
    rear8800?: boolean;
    lanLabels?: string[];
    inside6800?: boolean;
    inside4800gt?: boolean;
    // inside2800gt: the DXP2800 GT's chassis, also the DXP2800's.
    inside2800gt?: boolean;
    inside480?: boolean;
    // SO-DIMM sockets drawn in the inside view of the GT chassis and the DXP4800 family (default 2).
    ramSlots?: number;
    inside8800?: boolean;
    // The DXP8800 Ultra's variants of rear8800 and inside8800: upright power inlet, RAM 1 beside the M.2 slots, M.2-1 with its connector at the right.
    ultra8800?: boolean;
    inside4800?: boolean;
    inside4800plus?: boolean;
    lanAuto?: boolean;
    inside6011?: boolean;
    pcie?: boolean;
    sys?: boolean;
    // Numbers printed on the board for the two M.2 slots drawn, when they are not 1 and 2.
    m2Nos?: [number, number];
    // inside4800: the M.2 slots at the left and the SO-DIMM socket to their right (DXP4800).
    m2Left?: boolean;
    hint?: Key;
    noInside?: boolean;
    screen?: boolean;
    strip?: boolean;
    fan?: number | boolean;
    // All-flash: the M.2 slots take the place of the bays (withM2Bays). flat: the low front with the power button only,
    // rear480: its back with the ports in one row under a slotted vent (DXP480T Plus).
    m2Bays?: boolean;
    flat?: boolean;
    rear480?: boolean;
    // Hint under the inside view when it differs from `hint` (which an m2Bays model shows under its drive cards).
    hint2?: Key;
    // DX4600 / DX4700 and DH2600: their own backs (rear4600, rear2600); strip without a LAN LED (noLan);
    // insideTitles: the two panel titles of inside2800gt.
    rear4600?: boolean;
    rear2600?: boolean;
    noLan?: boolean;
    // powerDot: the power LED is a round dot at the head of the LED row instead of a button (DX4600 Pro, DX4700+).
    // door: one rounded door with a copper rim and the LEDs on the rim, no bays visible (DH2600).
    powerDot?: boolean;
    door?: boolean;
    insideTitles?: [Key, Key];
}
export const CASE_DEFAULT: CaseModel = {
    front: [
        ['sd', 'SD'],
        ['usbc', 'TB4'],
        ['usbc', 'TB4'],
        ['usba', '10G']
    ],
    rear6800: true,
    rear: [],
    inside6800: true,
    pcie: true,
    sys: true,
    hint: 'case.inside_hint'
};

export const CASE_MODELS: [RegExp, CaseModel][] = [
    // Plain DX4600 and other variants: keep the family front/rear, but no assumed Pro inside layout.
    [/^DX4600(?! Pro)/, { front: [], strip: true, powerDot: true, rear4600: true, rear: [], noInside: true }],
    // DX4600 Pro and DX4700+: four bays behind a door, a strip of LEDs (power, LAN, DISK1-4) and nothing else at the
    // front, a big fan and the ports in one row at the back; both after the DX4600 Pro's shop renders. The DX4700+
    // is drawn after it (no photos of its own found). Inside: the board is not shown anywhere, drawn like the DXP4800's.
    [
        /^DX4600/,
        {
            front: [],
            strip: true,
            powerDot: true,
            rear4600: true,
            rear: [],
            inside4800: true,
            hint: 'case.inside_hint_dx'
        }
    ],
    [
        /^DX4700/,
        {
            front: [],
            strip: true,
            powerDot: true,
            rear4600: true,
            rear: [],
            inside4800: true,
            hint: 'case.inside_hint_dx4700'
        }
    ],
    // DH2600: two bays, rounded case with a door; LEDs power / DISK1 / DISK2 at the front, USB-C, two USB-A and one
    // 2.5G LAN port at the bottom of the back. Inside after the shop renders: two M.2 on the side of the drive cage, RAM on the
    // mainboard below.
    [
        /^DH2600/,
        {
            front: [],
            strip: true,
            door: true,
            noLan: true,
            rear2600: true,
            rear: [],
            inside2800gt: true,
            insideTitles: ['in.dh_cage', 'in.dh_board'],
            pcie: false,
            hint: 'case.inside_hint_dh'
        }
    ],
    // DXP480T Plus: a flat mini box, drawn after UGREEN's manual (front with the power button, back with the ports,
    // the four M.2 slots and two SO-DIMM sockets on the underside). Only a power LED, one 10G LAN port, no bays.
    [
        /^DXP480T/,
        {
            front: [],
            flat: true,
            rear480: true,
            m2Bays: true,
            dc: 'DC 20V',
            rear: [],
            inside480: true,
            hint: 'case.m2_hint',
            hint2: 'case.inside_hint_480'
        }
    ],
    // DXP4800 GT: the chassis of the DXP4800 Plus (mesh filter with the fan behind it, the ports in one row below),
    // but two 10G LAN ports.
    [
        /^DXP4800 GT/,
        {
            front: [
                ['sd', 'SD'],
                ['usbc', '10G'],
                ['usba', 'USB3.2']
            ],
            rear4800: true,
            lanLabels: ['LAN 10G', 'LAN 10G'],
            rear: [],
            pcie: false,
            inside4800gt: true,
            hint: 'case.inside_hint_gt'
        }
    ],
    // DXP4800, DXP4800 Plus and DXP4800 Pro: one chassis, drawn after a photo of the Plus. The slots of the
    // inside view after UGREEN's manual; no fan control either.
    // DXP2800: a shrunken DXP4800, drawn after photos: two bays, USB-C and USB-A at the front (no SD slot), one
    // 2.5G LAN port at the back. Inside after the manual (the GT's drawing with one RAM socket), no fan control.
    [
        /^DXP2800$/,
        {
            front: [
                ['usbc', '10G'],
                ['usba', '10G']
            ],
            rear2800: true,
            rear: [],
            inside2800gt: true,
            ramSlots: 1,
            dc: 'DC 12V',
            pcie: false,
            hint: 'case.inside_hint_2800'
        }
    ],
    // iDX6011 and iDX6011 Pro: six bays and a small display at the front, the ports like the DXP6800 Pro's;
    // the back after a photo (PCIe slot, mesh, vent, power inlet). No fan control.
    // DXP2800 GT: the same chassis in black with a grille like the DXP4800 GT; one 10G LAN port. Front after the product
    // photos: power button, LAN/DISK1/DISK2 LEDs, no bay LED bars. Inside after the manual.
    [
        /^DXP2800 GT/,
        {
            front: [
                ['usbc', '10G'],
                ['usba', '10G']
            ],
            strip: true,
            gt: true,
            rear2800: true,
            lan: 'LAN 10G',
            dc: 'DC 12V',
            rear: [],
            inside2800gt: true,
            pcie: false,
            hint: 'case.inside_hint_2800gt'
        }
    ],
    [
        /^iDX601[12]( Pro)?$/,
        {
            front: [
                ['sd', 'SD'],
                ['usbc', 'TB4'],
                ['usbc', 'TB4'],
                ['usba', '10G']
            ],
            screen: true,
            rear6011: true,
            rear: [],
            pcie: true,
            inside6011: true,
            hint: 'in.idx6011_hint'
        }
    ],
    // DXP6800 Ultra and DXP8800 Ultra: the front after UGREEN's renders (power button and LAN / DISK LEDs in a strip, no bay
    // LED bars), the back after the vendor's rear shot (ports as on the DXP6800 Pro / DXP8800 Plus). The DXP6800 Ultra has no photo of the
    // board, so its inside is the sister model's, slot positions assumed; the DXP8800 Ultra's follows an owner's photo and the manual.
    [
        /^DXP6800 Ultra/,
        {
            front: [
                ['sd', 'SD'],
                ['usbc', 'TB4'],
                ['usbc', 'TB4'],
                ['usba', '10G']
            ],
            strip: true,
            rear6800: true,
            rear: [],
            pcie: true,
            inside6800: true,
            hint: 'case.inside_hint_like_6800pro'
        }
    ],
    [
        /^DXP8800 Ultra/,
        {
            front: [
                ['sd', 'SD'],
                ['usbc', 'TB4'],
                ['usbc', 'TB4'],
                ['usba', '10G']
            ],
            strip: true,
            rear8800: true,
            rear: [],
            pcie: true,
            inside8800: true,
            ultra8800: true,
            hint: 'case.inside_hint_8800ultra'
        }
    ],
    // DXP8800 Plus: eight bays; the back after a photo (rear8800Html); the inside after UGREEN's manual. No fan control.
    [
        /^DXP8800( Plus| Pro)?$/,
        {
            front: [
                ['sd', 'SD'],
                ['usbc', 'TB4'],
                ['usbc', 'TB4'],
                ['usba', '10G']
            ],
            rear8800: true,
            rear: [],
            pcie: true,
            inside8800: true,
            hint: 'case.inside_hint_8800'
        }
    ],
    // DXP4800S: the chassis of the DXP4800 Plus with an N150 and one RAM slot. Whether it has one or two 2.5G LAN ports
    // is not settled (NASCompares says both), so the rear draws as many ports as the system finds.
    [
        /^DXP4800S$/,
        {
            front: [
                ['sd', 'SD'],
                ['usbc', '10G'],
                ['usba', '10G']
            ],
            rear4800: true,
            lanAuto: true,
            rear: [],
            inside4800: true,
            ramSlots: 1,
            hint: 'case.inside_hint_like_4800plus'
        }
    ],
    // DXP2800S: drawn after the DXP2800 (back) and the DXP2800 GT (inside); nothing is known about the S itself.
    [
        /^DXP2800S$/,
        {
            front: [
                ['usbc', '10G'],
                ['usba', '10G']
            ],
            rear2800: true,
            rear: [],
            pcie: false,
            inside2800gt: true,
            ramSlots: 1,
            dc: 'DC 12V',
            hint: 'case.inside_hint_like_2800'
        }
    ],
    // DXP6800S: drawn like the DXP6800 Pro (the default); nothing is known about the S itself.
    [
        /^DXP6800S$/,
        {
            ...CASE_DEFAULT,
            hint: 'case.inside_hint_like_6800pro'
        }
    ],
    [
        /^DXP4800$/,
        {
            front: [
                ['sd', 'SD'],
                ['usbc', '10G'],
                ['usba', '10G']
            ],
            rear4800: true,
            lanLabels: ['LAN 2.5G', 'LAN 2.5G'],
            rear: [],
            inside4800: true,
            m2Left: true,
            ramSlots: 1,
            hint: 'case.inside_hint_4800base'
        }
    ],
    [
        /^DXP4800 Plus$/,
        {
            front: [
                ['sd', 'SD'],
                ['usbc', '10G'],
                ['usba', '10G']
            ],
            rear4800: true,
            rear: [],
            inside4800: true,
            inside4800plus: true,
            m2Nos: [1, 3],
            hint: 'case.inside_hint_4800plus'
        }
    ],
    [
        /^DXP4800 Pro$/,
        {
            front: [
                ['sd', 'SD'],
                ['usbc', '10G'],
                ['usba', '10G']
            ],
            rear4800: true,
            rear: [],
            inside4800: true,
            m2Nos: [1, 3],
            hint: 'case.inside_hint_4800'
        }
    ]
];

export const caseModel = (hw: { model?: string }): CaseModel => (CASE_MODELS.find(([re]) => re.test(hw.model || '')) || [null, CASE_DEFAULT])[1];

// The M.2 slots that stand in for bays.
const M2_BAYS = 4;

// An all-flash model has no SATA bays: its M.2 slots become the bays 01..04 of the case pictures. The internal system
// SSD ("system") is no user slot and stays out. An SSD the backend placed in "m2-N" takes bay N; the others (a plain
// "m2": the slot is not known) fill the free bays in the order of their PCIe addresses.
export function withM2Bays<T extends { model?: string; nvme: Nvme[] | null; bays: Bay[] | null }>(hw: T): T {
    if (!caseModel(hw).m2Bays) return hw;
    const user = [...(hw.nvme || [])]
        .filter(n => n.slot !== 'system')
        .sort((a, b) => (a.pci || '').localeCompare(b.pci || '') || a.id.localeCompare(b.id));
    const ssds: (Nvme | undefined)[] = Array.from({ length: M2_BAYS });
    const loose: Nvme[] = [];
    for (const n of user) {
        const i = /^m2-(\d+)$/.test(n.slot) ? Number(n.slot.slice(3)) - 1 : -1;
        if (i >= 0 && i < M2_BAYS && !ssds[i]) ssds[i] = n;
        else loose.push(n);
    }
    for (let i = 0; i < M2_BAYS && loose.length; i++) if (!ssds[i]) ssds[i] = loose.shift();
    const bays: Bay[] = Array.from({ length: M2_BAYS }, (_, i) => {
        const n = ssds[i];
        if (!n) return { bay: i + 1, present: false, hdd: false, temp: null, standby: false };
        return {
            bay: i + 1,
            present: true,
            device: n.id,
            model: n.model,
            size_bytes: n.size_bytes,
            hdd: false,
            role: n.boot ? t('nvme.boot') : (n.role ?? ''),
            id: n.id,
            temp: n.temp,
            standby: false
        };
    });
    return { ...hw, bays };
}

export const socket = (kind: SocketKind, label: string, extra = ''): string => `
    <div class="unc-socket ${kind}">
        ${SOCKET[kind]}
        <small>${escapeHtml(label)}</small>
        ${extra}
    </div>`;

// led: the bar under the knob is the bay LED; the caller paints it from the LED controller (data-led).
// infoHook: for the LED page: the text above the knob carries data-bay-info (the page writes the bay condition into it)
// and role and size are left out.
export function bayHtml(bay: Bay, led = false, infoHook = false): string {
    const no = String(bay.bay).padStart(2, '0');
    const bar = (state: string): string => `<span class="bar${state ? ` ${state}` : ''}"${led ? ` data-led="disk${bay.bay}"` : ''}></span>`;
    const hook = infoHook ? ` data-bay-info="disk${bay.bay}"` : '';
    if (!bay.present) {
        return `
            <div class="unc-nbay empty">
                <span class="no">${no}</span>
                <span class="info empty"${hook}>${escapeHtml(t('case.empty'))}</span>
                <span class="knob"></span>
                ${bar('')}
            </div>`;
    }
    const kind = bay.hdd ? 'disk' : 'nvme';
    const state = bay.standby ? 'standby' : tempClass(bay.temp, kind) || 'ok';
    const text = bay.standby ? t('case.standby') : degCompact(bay.temp);
    return `
        <div class="unc-nbay" title="${escapeHtml([bay.role, bay.id || bay.model].filter(Boolean).join(' · '))}">
            <span class="no">${no}</span>
            <span class="info ${state}"${hook}>${escapeHtml(text)}</span>
            ${
                infoHook
                    ? ''
                    : `<span class="role">${escapeHtml(bay.role || bay.device)}</span>
            <span class="size">${escapeHtml([fmtSize(bay.size_bytes), t(bay.hdd ? 'case.hdd' : 'case.ssd')].join(' · '))}</span>`
            }
            <span class="knob"></span>
            ${bar(state)}
        </div>`;
}

// leds: the LED names the controller has. The LED page passes it: the LEDs of the front then carry data-led for the
// page to paint, the bay text carries data-bay-info, netdev2 gets a second LAN LED and the link speed is an empty
// [data-link-speed] the page fills in.
export interface FrontOptions {
    leds?: string[];
}

export function frontHtml(hw: Hardware, options: FrontOptions = {}): string {
    const leds = options.leds;
    const hook = (name: string): string => (leds ? ` data-led="${name}"` : '');
    const speedHook = leds ? '<span class="speeds" data-link-speed hidden></span>' : '';
    const lan2 = leds?.includes('netdev2') ?? false;
    const net = hw.net;
    const lan = net.some(n => n.link);
    const speeds = leds ? '' : net.map(n => `<span>${n.link ? speedText(n.speed_mbit) : '✕'}</span>`).join('');

    const model = caseModel(hw);
    const ports = `<span class="unc-front-ports">${model.front.map(([kind, label]) => socket(kind, label)).join('')}</span>`;
    const led = (label: string, on: boolean, key: string): string =>
        `<span class="unc-led"><span class="unc-pled ${on ? 'on' : ''}" data-led="${key}"></span><span class="lbl">${escapeHtml(label)}</span></span>`;
    const powerIcon = `<svg class="pwr-ico" viewBox="0 0 10 10" aria-hidden="true"><path d="M5 1v4M2.8 2.6a3.4 3.4 0 1 0 4.4 0" fill="none" stroke="currentColor" stroke-width="1.1" stroke-linecap="round"/></svg>`;
    const dot = (html: string, key: string): string =>
        `<span class="unc-led dot"><span class="unc-pled power round" data-led="${key}"></span><span class="lbl">${html}</span></span>`;
    if (model.door) {
        const disks = (hw.bays || []).map(b => led(`DISK ${b.bay}`, b.present, `disk${b.bay}`)).join('');

        return `
        <div class="unc-nas door">
            <div class="unc-dh">
                <div class="face"></div>
                <span class="unc-leds">${dot(powerIcon, 'power')}${disks}</span>
            </div>
            <div class="unc-nas-model">${escapeHtml(hw.model)}</div>
        </div>`;
    }
    if (model.flat) {
        return `
        <div class="unc-nas flat">
            <div class="unc-f480">
                <span class="door"></span>
                <span class="unc-pbtn"><span class="unc-pled power" data-led="power" title="${escapeHtml(t('case.power'))}"></span></span>
            </div>
            <div class="unc-nas-model">${escapeHtml(hw.model)}</div>
        </div>`;
    }
    const strip = model.strip
        ? `
            <div class="unc-nas-front">
                ${model.powerDot ? '' : `<span class="unc-pbtn"><span class="unc-pled power"${hook('power')}></span></span>`}
                <span class="unc-leds">${model.powerDot ? dot(powerIcon, 'power') : ''}${model.noLan ? '' : led('LAN', lan, 'netdev') + speedHook}${lan2 ? led('LAN 2', lan, 'netdev2') : ''}${(hw.bays || []).map(b => led(`DISK${b.bay}`, b.present, `disk${b.bay}`)).join('')}</span>
                <span class="spacer"></span>
                ${ports}
            </div>
            <div class="unc-nas-model">${escapeHtml(hw.model)}</div>`
        : `
            <div class="unc-nas-front">
                <span class="unc-pled power"${hook('power')}></span><span class="lbl">${escapeHtml(t('case.power'))}</span>
                <span class="unc-pled lan ${lan ? 'on' : ''}"${hook('netdev')}></span><span class="lbl">LAN</span>
                ${lan2 ? `<span class="unc-pled lan ${lan ? 'on' : ''}"${hook('netdev2')}></span><span class="lbl">LAN 2</span>` : ''}
                <span class="speeds"${leds ? ' data-link-speed hidden' : ''}>${speeds}</span>
                <span class="spacer"></span>
                ${ports}
                <b class="brand">UGREEN</b>
            </div>`;

    return `
        <div class="unc-nas${model.strip ? ' strip' : ''}" style="--bays:${(hw.bays || []).length || 6}">
            <div class="unc-nas-bays ${model.screen ? 'with-screen' : ''}">${(hw.bays || []).map(b => bayHtml(b, Boolean(leds) && !model.strip, Boolean(leds))).join('')}${model.screen ? '<div class="unc-nscreen" aria-hidden="true"><i></i><b></b></div>' : ''}</div>${strip}
        </div>`;
}

// The compact front for the dashboard tile: the bays and a thin strip (power, LAN, brand), no ports. The bay LEDs
// (data-led) and the two strip LEDs are painted by the caller. Styled by .unc-nas.mini in app.css.
export function miniFrontHtml(hw: Hardware): string {
    const bays = hw.bays || [];
    const lan = (hw.net || []).some(n => n.link);
    const flash = Boolean(caseModel(hw).m2Bays);

    return `
        <div class="unc-nas mini" style="--bays:${bays.length || 6}">
            <div class="unc-nas-bays">${bays.map(b => bayHtml(b, !flash)).join('')}</div>
            <div class="unc-nas-front">
                <span class="unc-pled power" data-led="power"></span>${flash ? '' : `<span class="unc-pled lan ${lan ? 'on' : ''}" data-led="netdev"></span>`}
                <span class="spacer"></span>
                <b class="brand">UGREEN</b>
            </div>
        </div>`;
}
