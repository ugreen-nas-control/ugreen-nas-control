---
type: fix
---

Network LED: A bridge with several ports, such as `br0` with an unplugged onboard port and a connected add-in port, follows the port that has a link instead of the first one, so the LED no longer shows red while the network works. Thanks to [svenachilles1](https://github.com/svenachilles1) for the report and the analysis (#469).
