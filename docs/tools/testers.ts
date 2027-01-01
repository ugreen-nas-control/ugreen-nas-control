/** People credited in the README (rendered by gen-docs.ts). Add the reporter's GitHub login when a model report is recorded (docs/hardware.md). */
export const TESTERS: { login: string; did: string }[] = [
    { login: 'bram-van', did: 'DXP4800 Plus LED/fan confirmation and missing-NIC case-view report (#323)' },
    { login: 'Killerkomando', did: 'iDX6011 Pro model report, night-mode blinking and rear-port feedback (#324)' },
    {
        login: 'manilx',
        did: 'DXP6800 Pro confirmation on 5.6.0 (#302), fan-curve feedback (#304), history time-zone report (#305), power-on-after-AC-loss reboot test (#346)'
    },
    { login: 'snipah', did: 'CPU spike measurements, diagnostic serial-scrubbing report and LAN investigation (#306)' },
    { login: 'Waxonwaxoffmyson', did: 'DXP4800 Plus diagnostic and model report (#317)' },
    { login: 'sbbbsbbb', did: 'Non-Pro DX4600: upstream CLI LED control test on DSM (miskcoo PR 132)' },
    { login: 'deiviest', did: 'Plain iDX6011: LED control, Identify, standby status and EC coexistence report (#318)' },
    { login: '321chills', did: 'DXP2800 GT: wiring research and fan control test' },
    { login: 'miskcoo', did: 'LED protocol and bay mapping (ugreen_leds_controller driver)' },
    { login: 'datarepos76', did: 'DXP480T Plus: power LED reports (#145), DXP480T Plus report with diag (#271)' },
    {
        login: 'mash2k3',
        did: 'DXP480T Plus system SSD identification, LED controller testing, and fan wiring, regulation and BIOS handback tests (#423, #424, #425, #431)'
    },
    { login: 'Chiconydu69', did: 'DXP8800 Plus: fan wiring, header 4 confirmation, NVMe root ports, front-panel button tests, beeper test' },
    { login: 'ivolution', did: 'Spanish translation, DXP4800 Plus tests, RAM layout and NVMe slot mapping/photos (#297), UI bug reports' },
    { login: 'DanielRuppen', did: 'DXP2800 SUB2: ACPI and PCI data, lpss-probe runs, LED path confirmation' },
    { login: 'jsaltzman', did: 'DXP6800 Pro bug reports, the cause of the failing update check' },
    { login: 'halloleo', did: 'DXP8800 Ultra: diagnostics, LED colour and Identify bay-order confirmation, probe and update error reports (#293, #340)' },
    { login: 'jmsaham', did: 'Fahrenheit display request (#338)' },
    { login: 'NotRetarded', did: 'Unassigned Devices standby LED idea and confirmation (#146), DXP6800 Pro fan report (#348)' },
    { login: 'rogvalinger-ops', did: 'DXP4800 testing, dual-LAN and single-RAM-slot corrections with photos (#299)' },
    { login: 'nlvw', did: 'DXP2800 GT: LED confirmation, model report and the missing reset button (#366)' },
    { login: 'zeusmaggy-web', did: 'DXP4800 Plus: internal M.2 slot identification (#365)' },
    { login: 'Atsukio', did: 'DXP4800 Plus: model report with the internal M.2 slot (#375)' },
    {
        login: 'pullingj',
        did: 'DXP8800 Ultra: diagnostics, M.2 slot numbering from the manual, case-view reports and the case-view confirmation on 5.9.1 (#376)'
    },
    {
        login: 'LiboGuo',
        did: 'DXP6800 Plus: first model report with full diag, fan probe run, LED, fan, case view and sensors confirmation and front-panel button and beeper tests (#386), PCIe SATA card bay mapping report (#447)'
    },
    { login: 'DawidZwd', did: 'DXP4800 Pro: model report with the M.2 root ports and the fan-mode report (#391)' },
    { login: 'Bollex43', did: 'DXP8800 Plus: report of the warning on spun-down disk inputs (#388) and the log analysis of the emergency input flap (#364)' },
    { login: 'PauloJSPereira', did: 'DXP2800: model report and the watchdog reset report (#390, #392)' },
    { login: 'kenchiichi', did: 'DXP6800 Pro: model report with the raw watchdog registers, the watchdog fix test and the reset-button test (#405)' },
    { login: 'Adnouf', did: 'DXP4800 GT: model report on a second box with a newer BIOS and kernel (#406)' },
    { login: 'Morpho-54', did: 'DXP2800 SUB2: model report and armed watchdog readback (#433)' },
    { login: 'stevenkeller1', did: 'DXP4800 Pro: MQTT CPU and RAM telemetry request (#475)' },
    { login: 'alextprice', did: 'DXP6800 Pro: unassigned-drive temperature request with a sensors.d workaround (#434)' },
    { login: 'titandrive', did: 'DXP4800 Plus model report and out-of-sync standby LED pulses (#441, #442)' },
    { login: 'coen-vs', did: 'DXP4800 Plus fan probe, case and sensor confirmation, and BIOS power-loss recovery test (#440)' },
    { login: 'd4nnltd', did: 'DXP2800 model report with LED, case, sensor and fan control confirmation, which showed the missing fan probe reason (#462)' },
    { login: 'svenachilles1', did: 'DXP4800 Plus: network LED on a two-port bridge, with the cause traced in the code (#469)' },
    { login: 'VSeidel-Lab', did: 'Upstream LED CLI tests on two DXP4800 GTs and two DXP2800s, plus GT SATA bay-order confirmation (miskcoo PR 100)' }
];

/** Testers on the Unraid forum without a known GitHub account: named, not linked. */
export const FORUM_TESTERS = ['fkiesler', 'gigios', 'NullNull67', 'cardsdoc', 'gonzlobo', 'Raident'];

/** Maintainers, shown first in the README credits. */
export const MAINTAINERS: { login: string; name: string }[] = [
    { login: 'j3n57h0m45', name: 'Jens Thomas' },
    { login: 'alexanderschubert', name: 'Alexander Schubert' }
];
