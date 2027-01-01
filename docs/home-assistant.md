# Home Assistant

The MQTT state (see [MQTT](mqtt.md)) shows in Home Assistant with hand-written MQTT sensors and a dashboard. The plugin sends no Home Assistant discovery, so the sensors read the fields of the `state` JSON with templates.

Two files are a worked example, built for a DXP6800 Pro (six bays, four M.2 slots, two network ports):

- [`examples/home-assistant/mqtt-sensors.yaml`](examples/home-assistant/mqtt-sensors.yaml): the sensors, under the `mqtt:` key of `configuration.yaml`.
- [`examples/home-assistant/dashboard.yaml`](examples/home-assistant/dashboard.yaml): a dashboard of built-in cards only (nothing from HACS), with German labels.

## Set up

1. Switch MQTT on in the plugin and note the name in the MQTT card (`mqtt_name`). The topics are `ugreen-nas/<name>/state` and `ugreen-nas/<name>/availability`. In Home Assistant, Settings, Devices & services, MQTT, Configure, listen to `ugreen-nas/#` to see them.
2. In the sensor file, replace `ugreen-nas/nas/` with `ugreen-nas/<name>/` (search and replace) and put the entries under `mqtt:` in `configuration.yaml`, or in a file it includes. Check the configuration, then reload the MQTT entities.
3. Open a dashboard, edit it, and paste the dashboard file into the raw configuration editor.

The entity ids come from the sensor names: `sensor.ugreen_cpu_usage`, `sensor.ugreen_bay_1`, `binary_sensor.ugreen_online` and so on. The sensors carry no `device:` block: with one, newer Home Assistant puts the device name in front of each entity id and the dashboard would not find them.

## What it shows

- The NAS: model, Unraid version, uptime, fan mode, whether the plugin regulates the fans, and whether the publisher is online.
- Temperatures of the CPU, the mainboard and the case; both fans by role (`cpu`, `case`) with rpm and percent.
- CPU utilisation (per core as an attribute), frequency, load averages, memory and swap, from the `system` block of the state.
- Each bay as a temperature sensor with role, drive model and type as attributes, and a status sensor (`aktiv`, `Standby`, `leer`). A drive in standby has no temperature, so its temperature sensor is unknown while the status sensor says `Standby`; the publisher never wakes a drive to read it.
- NVMe temperatures, network rates in Mbit/s and link speed per port, array and pool usage, the parity progress, alarms, Unraid notifications and available updates.

## Adapt it

- A different number of bays, M.2 slots or ports: copy or delete the per-index entries in both files. Bays are found by their number, M.2 slots and ports by their position in the state.
- A value the NAS cannot read is `null` in the state; the templates show it as `None`, which current Home Assistant versions read as an unknown state. An older version may log a value error for such a sensor.
- The cards that read attributes (bays, M.2 slots, cores, array disks) are Markdown cards with templates: they show `–` while the sensor they read is unknown.

## Tested

The sensors and the dashboard were checked against a sample state with a template engine, and in Home Assistant on a DXP6800 Pro: the values arrive, the gauges, tables and history graphs fill and the standby status shows. Not seen in Home Assistant: an active alarm, a parity check and a pool.
