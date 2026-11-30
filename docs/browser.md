# Browser extension

[Documentation index](README.md)

The Flux extension sends a link or a web page to your phone, from the right-click menu.
It talks to `fluxd` through a native messaging host, so it needs no network access of its own and works on the same link the CLI uses.

## What it does

- **Send a link or the page you are on** to a paired phone, from the right-click menu or from the icon.

The extension follows the language of the browser, with English and Spanish so far.

## Install

The extension needs two halves: the native messaging host, which the browser starts, and the extension itself, which the browser loads.

1. Write the host manifests for the browsers you have:

   ```sh
   flux-cli browser install
   ```

   `flux-cli setup` does not write host manifests unless you pass `--browser`.
   `flux-cli setup --browser` runs `flux-cli browser install` as part of setup.

2. Install the extension in each browser you want it in.

   | Browser | Where |
   | --- | --- |
   | Chromium, Chrome, Brave, Edge, Vivaldi, Opera | The extensions page, then **Developer mode**, then **Load unpacked** |
   | Firefox 142 or later, Zen | To keep the add-on after a restart, open `about:addons` and use **Install Add-on From File** with a Mozilla-signed Flux XPI. To test an unsigned build, open `about:debugging#/runtime/this-firefox` and choose **Load Temporary Add-on**. |

   Chromium browsers load the `browser-extension` folder. For temporary loading in Firefox and Zen, choose `manifest.json` inside the `browser-extension-firefox` folder next to it.
   Firefox reads `manifest.json` from the folder of the file that you pick, so each folder has its own `manifest.json`.
   Loading the Chromium folder in Firefox fails with *background.service_worker is currently disabled*, because a Gecko browser reads the background as a list of scripts.
   If picking a file inside the folder is awkward, `make browser` also builds `browser/dist/flux-firefox.zip`, the same add-on as one archive, which loads the same way.
   Firefox loads an unsigned add-on only as a temporary add-on, so it lasts until a browser restart.
   Zen was tested on `1.22.3b`.

`flux-cli browser install` prints the folder to load.
It writes the host manifest for every installed browser in one pass, with the ID that browser expects: the extension ID for Chromium, and the add-on ID for Firefox and Zen.
That add-on ID (`flux@omarchy.org`) is fixed in `manifest.firefox.json`, so the manifest does not change from one profile to the next.

The folders to load are `/usr/share/flux/browser-extension` and `/usr/share/flux/browser-extension-firefox`, or the same names under `$XDG_DATA_HOME/flux` (`~/.local/share/flux`) after a user or Nix install.
`flux-cli browser install` prints the one for each browser it finds.
It is unpacked on purpose: a browser refuses an extension it cannot verify, and a folder needs no signature.

## Use it

| Action | How |
| --- | --- |
| Send a link | Right-click it, then **Send this link to the phone with Flux** |
| Send the page you are on | Right-click the page, then **Send this page to the phone with Flux**, or **Send page** in the icon |
| Send to another phone | Mark it with the radio button in the icon first |

The icon shows the result of a send: **…** while it works, **✓** when it is on the phone, and **!** when it is not.
The tooltip keeps the message until the next one.

The phone that the icon marks is the one that a menu click sends to, and Flux stores that choice in the browser profile.
With no choice yet, a send goes to the only connected phone, and with several connected it says so and asks for a mark in the icon.

## Remove it

```sh
flux-cli browser remove
flux-cli browser remove --dry-run
```

Then remove the extension from each browser the same way you loaded it.
The host manifests go, and nothing else does.

`--dry-run` shows what `install` or `remove` would write or remove, which is worth doing before the first run on a machine with many browsers.

## How it works

The extension uses `activeTab`, `contextMenus`, `nativeMessaging`, and `storage`. Firefox declares browsing activity and website content because the extension sends the tab URL or the link you choose through the native host to your paired device. The extension sends those URLs only when you choose **Send**. It has no telemetry or server upload.

It never opens a socket of its own.
Each message goes to the native host `org.omarchy.flux`, which is the `flux-native` binary that Flux installs next to the CLI.
That host reads one message, asks `fluxd` over the Unix socket, and writes one reply:

| Command | What it does |
| --- | --- |
| `{"command":"devices"}` | Lists the paired phones, so the icon can show them |
| `{"command":"send","url":…,"device":…}` | Sends a web link to one phone |

The host is the boundary that matters.
The browser only ever starts `flux-native`, that binary only talks to the local socket, and the host manifest names one extension ID as the only allowed caller.
A web page cannot reach it, because the extension never opens a socket and does not expose messaging to web origins.
Any local unpacked Chromium extension that uses the public key in `manifest.json` (`jgfibbdalckcbmdcngbalobbhcbepamm`), or any Gecko add-on with the ID `flux@omarchy.org`, can start `flux-native`.
`flux-native` exposes only the `devices` and `send` commands, so an extension with that fixed ID can only list paired devices and send a link.

The same message goes to a phone as `flux-cli url` sends it, so `share.url` in the daemon does all the work.
Both the extension and `flux-native` check the URL so that only web links (`http` or `https` with a host name) can be sent.
A link that is not `http` or `https` is refused, and a link over 8 KiB is refused rather than cut, because half a link goes nowhere.

## Troubleshooting

| Message | What it means |
| --- | --- |
| Flux did not answer. Run: flux-cli browser install | The browser has the host manifest from a different install, or none at all. Run the command again, and reload the extension. |
| Flux sends web links only | A `chrome://` page, or a page that is not a web address. Flux shares web links. |
| The icon stays on **…** | The host is running but the daemon is not answering. Check `flux-cli status`. |
| Nothing happens on the phone | The phone is out of battery saver, or Flux is off. `flux-cli status` shows the link. |

`flux-cli doctor` checks the daemon and the phone.
For the browser half, `flux-cli browser install --dry-run` shows whether the manifests are where the browser looks for them.

## Build it

```sh
make browser
```

That writes two zip files to `browser/dist`: `flux-chromium.zip` and `flux-firefox.zip`, each with the version of the build in the manifest.
The Arch package does not use them: it installs the extension unpacked, as described above.

Firefox and Zen get a different manifest, because they need an add-on ID and a list of background scripts instead of a service worker.
Both manifests come from the same files, so a change to the extension needs only one edit.

## Sign for permanent Firefox installation

Build with `VERSION=vMAJOR.MINOR.PATCH make browser` and submit `browser/dist/flux-firefox.zip` for unlisted signing in the Mozilla Add-on Developer Hub. The submitting account must control the fixed add-on ID `flux@omarchy.org` so the installed add-on can reach the existing native host. Download the signed XPI and install it in a clean Firefox profile. Restart the browser and verify **Send this link** still reaches the chosen device.

Distribute the signed XPI after the clean-profile check. The unsigned ZIP is for temporary installation and Mozilla submission. See [Mozilla's signing and distribution guide](https://extensionworkshop.com/documentation/publish/signing-and-distribution-overview/).
