---
type: fix
---

Fans: the fan service uses less CPU on each 2-second tick: it no longer re-reads every kernel thread's command line and finds the sensor files only every 30 seconds. Thanks to [Bollex43](https://github.com/Bollex43) for the spike log.
