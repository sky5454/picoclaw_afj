---
description: "The desktop and browser workbench for the PicoClaw core."
---
# Desktop and browser workbench

The separate WebGUI project provides the desktop window, browser dashboard, sign-in, chat, and installer. Its backend starts the `picoclaw gateway` process and connects over a Windows named pipe or a Unix domain socket. [WebGUI installation and build instructions](https://github.com/sky5454/picoclaw_skygui/blob/webgui/webgui/README.en.md)

Clients that integrate directly with the engine can use its [IPC API and Pico protocol](../reference/gateway-api.md).

The [historical launcher snapshots](https://github.com/sky5454/picoclaw_skygui/tree/feature/archive) are preserved in the WebGUI repository. The [former personal Core archive](https://github.com/sky5454/picoclaw_skygui/tree/06ff0acb6c8d3a9387d72f7004a3cb2a3bafd0d6/bak/legacy-launcher) is available at its archived revision.
