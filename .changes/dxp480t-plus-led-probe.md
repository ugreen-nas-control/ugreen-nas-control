---
type: fix
---

DXP480T Plus: the LED controller check asks the power LED chip at 0x26 and requires its chip id (0xa5b5) instead of looking for a controller at 0x3a, so the page no longer flips to "LED controller not found". The steady-white init refuses another chip at 0x26.
