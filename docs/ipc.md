# Local IPC

[Documentation index](README.md)

The CLI and desktop hosts use JSON lines over a Unix socket.
`fluxd`, `flux-cli`, and both desktop hosts find the socket with the same rule:

1. `$FLUX_SOCKET`, when it is set.
2. Else `$XDG_RUNTIME_DIR/flux/fluxd.sock`.
3. Else `/run/user/<uid>/flux/fluxd.sock`.

Flux does not use the system temporary folder for the socket.
The daemon makes the folder of the socket with mode `0700` and the socket with mode `0600`.
It refuses a folder that is a symbolic link, that another user owns, or that other users can write to.
When others can read the `flux` runtime folder, the daemon changes its mode to `0700`.
It does not change the mode of a folder that `FLUX_SOCKET` names.
`flux-cli` checks that the folder and the socket belong to the user, and with `SO_PEERCRED` that `fluxd` runs as the user.

A second `fluxd` finds the socket of the first `fluxd`, and it stops before it starts the network.

## Requests and responses

Each request ends with a newline and has a numeric ID:

```json
{"id":1,"method":"state"}
```

Methods with arguments use a `params` object:

```json
{"id":2,"method":"ping","params":{"device":"DEVICE_ID","message":"Connection check"}}
```

A response uses the same ID and contains either `result` or `error`:

```json
{"id":2,"result":{}}
{"id":2,"error":{"code":"offline","message":"The phone is offline"}}
```

Responses can arrive out of order.
Match responses by ID.
A request line has at most 16 MiB. A longer line closes the connection.
A method that `fluxd` does not know returns the `unknown_method` error, also when no device is connected.

A client can close its write side after its requests, for example with `socat` or `nc -N`.
`fluxd` then sends the remaining responses and closes the connection:

```sh
printf '{"id":1,"method":"state"}\n' | socat - UNIX-CONNECT:"$XDG_RUNTIME_DIR/flux/fluxd.sock"
```

When a client closes the connection completely, `fluxd` stops the calls of that connection that still wait.
The Go types live in `internal/ipc/ipc.go`.
Method names and parameter handling live in `internal/core/api.go`.

## State and events

Call `state` for a snapshot.
The snapshot includes `self`, `devices`, `approvals`, `clipboard`, `clipboardPaused`, `transfers`, `commands`, `settings`, `webcam`, `mic`, `screen`, `desktop`, `speaker`, `browse`, `herdr`, and `motion`.
`clipboardPaused` is true while `clipboard.pause` holds or any owned pause holds. The plain pause survives a restart of fluxd, not a reboot. Owned pauses do not survive a restart of fluxd.
`clipboardPauses` is always an array: one `{"owner":"LABEL","expires":UNIX_SECONDS}` per owned pause, sorted by owner, then `{"owner":""}` without `expires` for the plain pause.
An older fluxd has no `clipboardPauses`.
`motion` is the state of the [motion cues](motion-cues.md): `running`, the feeding `device` and its `deviceName`, `auto` for a start of vehicle detection, `active` while fresh motion arrives, and the last phone `error`.
`browse` lists the [Browse PC](features.md#browse-pc) sessions, the oldest first: the `device` ID, the `name`, and `since`, the Unix time of the start.
`approvals` lists the requests that wait for a phone, `sudo` before `ssh`, then the oldest first: `kind` (`sudo` or `ssh`), the `device` ID, and `since`, the Unix time when the wait started.
It is `[]` when no request waits.

`self` describes this computer:

| Field | Value |
| --- | --- |
| `id`, `name`, `type` | The device ID, the name, and the device type that fluxd announces. |
| `tcpPort` | The TCP port of fluxd. |
| `version` | The build version of the running fluxd. An earlier fluxd has no `version`. |
| `pendingVersion` | The version of a new fluxd binary on disk, or an empty string. `fluxd.service` restarts into it when no transfer, stream, Browse PC session, app send, or approval runs. |

`update` is the result of the [release check](configuration.md#release-check):

| Field | Value |
| --- | --- |
| `enabled` | `false` when `check_updates` is off. The other fields are then empty. |
| `latest` | The version of the latest release, such as `0.7.0`, or an empty string before the first answer. |
| `available` | `true` when `latest` is newer than the running fluxd. |
| `url` | The GitHub page of the latest release. |
| `apk` | The download address of the Android app in the latest release. |
| `checkedAt` | The Unix time of the last answer, or `0`. |
| `error` | The error of the last check, such as a missing network, or an empty string. |

To receive events, send:

```json
{"id":3,"method":"subscribe"}
```

Events use `event` and `data` fields:

```json
{"event":"state","data":{"devices":[],"approvals":[]}}
```

The example omits the other state fields.
Events can arrive before the subscription response.
fluxd sends a `state` event only when the state changed.
The other event is `toast`, with a short `text` for the window.
A client that reads slowly gets only the newest `state` event.

### Snapshot semantics

The snapshot is a level, not an event log.
fluxd waits 100 ms before it sends a `state` event and sends only the newest snapshot, so short transitions can be skipped.
Each call, missed call, Do Not Disturb report, and approval carries a stable `since` or `at` timestamp so a client can tell a new event from a repeat.

Next to the newest `state` event, fluxd queues at most 256 messages for each connection: the responses and the `toast` events.
When a `toast` event does not fit in the queue, the client loses its connection.
A response waits for a free place.
The socket buffer of the kernel takes the data first.
When that buffer is full and a write does not end in 5 seconds, the client loses its connection.
So read the socket all the time, also while you wait for a response.

### Motion events

A client that draws the [motion cues](motion-cues.md) asks for the `motion` events:

```json
{"id":4,"method":"subscribe","params":{"motion":true}}
```

A later `subscribe` without `"motion":true` turns them off. The `state` and `toast` events go on.
fluxd sends a `motion` event at once, then at most 30 each second while the cues run:

```json
{"event":"motion","data":{"active":true,"device":"<id>","size":"medium","offsetX":-12.5,"offsetY":3.25,"flowX":-40,"flowY":9.5,"density":0.21}}
```

| Field | Value |
| --- | --- |
| `active` | `true` while fresh motion arrives. With `false`, the other values are 0 and the dots fade out. |
| `size` | The dot size: `small`, `medium`, or `large`. |
| `offsetX`, `offsetY` | The shift of all dots in logical pixels, from -46 to 46. y grows down. |
| `flowX`, `flowY` | The drift speed of the dots in logical pixels each second, from -180 to 180. |
| `density` | From 0 to 1. It shows the extra dots. |

Like `state`, a slow client gets only the newest `motion` event, and a `motion` event never takes a place in the queue.

For shell scripts, use the CLI wrappers:

```sh
flux-cli status --json
flux-cli watch
```

## Devices

Each device in `devices` has these fields:

| Field | Value |
| --- | --- |
| `id`, `name`, `type` | The device ID, the name, and the device type, such as `phone` or `laptop`. |
| `fingerprint` | 16 uppercase hex digits: the first 8 bytes of the SHA-256 of the SubjectPublicKeyInfo of the certificate of the device. An empty string when fluxd knows no certificate. It tells 2 devices with the same name apart. |
| `paired`, `online` | Whether the device is paired, and whether it has a link now. |
| `pairState` | `none`, `paired`, `requested` for a request of this computer, `confirm` for a request of this computer that the device accepted, or `incoming` for a request of the device. |
| `pairKey` | The verification key of an open pairing: 16 uppercase hex digits. The apps show it in 4 groups of 4. |
| `ip`, `addresses`, `lastSeen` | The address of the last link, the [extra addresses](#extra-addresses), and the Unix time of the last packet. |
| `battery`, `notifications`, `conversations` | The phone data. A device that is not paired has none. |
| `call` | The active phone call: `id` (empty for an older app), `state` (`ringing` or `talking`), `caller`, `number`, `since` (Unix seconds), `waiting` (call waiting), and `handsFree` (connected hands-free device names). Omitted when no call is active, after the link closes, or when the device is not paired. |
| `lastCall` | The last ended call: `id`, `end` (`hangup`, `missed`, or `lost` on a link drop), and `at` (Unix seconds). Omitted after 30 seconds or when the device is not paired. |
| `missedCall` | The last missed call: `id`, `caller`, `number`, and `at` (Unix seconds). Omitted when none is recent, after 10 minutes, after a new call starts, or when the device is not paired. |
| `dnd` | The Do Not Disturb state that the phone reported for itself: `on` (`true`, `false`, or `null` when the phone cannot read or set it), `by` (`phone`, `sync`, `set`, or `connect`, or an empty string for a value this fluxd does not know), and `at` (Unix seconds when fluxd received the report). Omitted when the device has no link or is not paired. |
| `outbox` | The text messages that `sms.send` sent through the device and that the device did not report yet. See [the outbox](#outbox). A device that is not paired has an empty list. |
| `plugins` | The features that the device offers. `streamrequest` means that the device can start its camera and its microphone when this computer asks. `speaker` means that the device can also play the audio of this computer when this computer asks. `dnd` means that the device reports its Do Not Disturb state and accepts `dnd.set`. `telephony.action` means it accepts `call.action`. |
| `app` | The Flux program of the device: `android`, `android-debug`, `ios`, `macos`, or `fluxd`. An earlier app sends none. |
| `appVersion` | The version of that program, such as `0.7.0`. |
| `appUpdate` | The version of a newer Android app in the latest release, or an empty string. |

A device that is not paired shows only while it has a link.

## Method groups

| Group | Methods |
| --- | --- |
| State | `state`, `subscribe`, `discover` |
| Pairing | `pair.address`, `pair.request`, `pair.accept`, `pair.reject`, `pair.unpair` |
| Addresses | `addresses.add`, `addresses.remove` |
| Device | `ring`, `ping`, `dnd.set`, `call.action`, `device.settings`, `device.settings.set` |
| Sharing | `clipboard.send`, `clipboard.copy`, `clipboard.pause`, `clipboard.resume`, `clipboard.pauseOwned`, `clipboard.resumeOwned`, `clipboard.delete`, `clipboard.clear`, `clipboard.pin`, `clipboard.unpin`, `clipboard.search`, `share.files`, `share.text`, `share.url`, `transfer.retry`, `transfer.cancel`, `transfer.open`, `transfer.copy` |
| Commands | `commands.add`, `commands.remove`, `commands.run`, `automation.add`, `automation.remove` |
| Notifications | `notification.dismiss`, `notification.dismissAll`, `notification.reply`, `notification.action`, `notification.rule.add`, `notification.rule.remove`, `notify.send` |
| Text messages | `sms.refresh`, `sms.thread`, `sms.send` |
| Streams | `webcam.start`, `webcam.config`, `webcam.stop`, `mic.start`, `mic.stop`, `speaker.start`, `speaker.stop`, `screen.stop`, `desktop.stop`, `browse.stop` |
| Motion cues | `motion.start` with an optional `device`, `motion.stop` |
| Approval | `approve.request`, `approve.wait`, `approve.enroll`, `approve.cancel` |
| SSH key | `ssh.keys` |
| Settings and updates | `settings.set`, `update.install`, `update.sendApp` |

`share.files` takes `paths`, a list of absolute file paths. A relative path returns the error code `bad_params`.
`update.install` opens a terminal that runs `flux-cli update`.
`update.sendApp` with a `device` downloads the Android app of the latest release, checks it, and sends it to that phone.
It first checks `SHA256SUMS.sig` with the public release key when the build of `fluxd` has one.
Then it checks the APK against `SHA256SUMS`.
When the build has a key and the release has no `SHA256SUMS.sig`, the phone gets no offer.

### Parameters

The `device` parameter takes a device ID or a name.
A name matches only a device that is paired or connected, and a paired device comes first.
Without `device`, a method uses the only connected paired device.

| Method | Parameters |
| --- | --- |
| `state`, `subscribe`, `discover` | None |
| `pair.address` | `address`: an IP address or a host name, with an optional port |
| `pair.request`, `pair.unpair` | `device` |
| `pair.accept`, `pair.reject` | `device`, and an optional `key`. See [pairing](#pairing). |
| `addresses.add`, `addresses.remove` | `device`, `address` |
| `ring` | `device` |
| `ping` | `device`, and an optional `message` |
| `dnd.set` | `device`, and `on` (`true` or `false`). It sets Do Not Disturb on that phone only and returns `{"sent":true}`. The phone's next `dnd` report shows the result. Errors: `bad_params` without `on`, `not_supported` when the device lacks `dnd` in `plugins`, `offline` without a link. |
| `call.action` | `device`, `id` from the current `call`, and `action` (`answer` or `reject`). Requires a paired, online, ringing, non-waiting call with a matching ID and the `telephony.action` capability. A call with `actionsAllowed: false` lacks Android call permission. Older phones omit the field. Returns `{"sent":true}` when sent. The next call report shows the result. |
| `clipboard.send` | `device`, and `text`. Without `text`, the clipboard of the computer. |
| `clipboard.copy` | `id` of an entry, or `text`, or `path` of an image in the history |
| `clipboard.pause` | None. `owner` or `expires`, even `null` or `0`, returns `bad_params`: use `clipboard.pauseOwned`. |
| `clipboard.resume` | Optional `force` (`true`) also ends every owned pause. Without `force` it ends only the plain pause. `owner` or `expires` returns `bad_params`. |
| `clipboard.pauseOwned` | `owner`, a label of 1 to 64 bytes of valid UTF-8 without control characters or U+FFFD, and `expires`, a whole number of seconds from 1 to 3600. It returns `{"expires":UNIX_SECONDS}`. |
| `clipboard.resumeOwned` | `owner`. It ends that owner's pause and returns `{}`. An unknown owner is not an error. |
| `share.files` | `device`, and `paths`, a list of absolute paths. The result has the IDs of the new `transfers`. |
| `share.text`, `share.url` | `device`, and `text` or `url` |
| `transfer.cancel` | `id` of a transfer |
| `transfer.open` | `id` of a finished incoming transfer |
| `transfer.copy` | `id` of a finished incoming transfer |
| `transfer.retry` | `id` of a transfer |
| `commands.add` | `name`, `command`. The result has the new `id`. |
| `commands.remove`, `commands.run` | `id` |
| `notification.dismiss` | `device`, `id` |
| `notification.dismissAll` | `device`. The result has the number that it `dismissed`. |
| `notification.reply` | `device`, `id`, `message` |
| `notification.action` | `device`, `id`, `action` |
| `notify.send` | `device`, `title`, `body`. It shows a notification on the device. |
| `sms.refresh`, `sms.thread`, `sms.send` | See [text messages](#text-messages). |
| `webcam.start`, `mic.start`, `speaker.start` | An optional `device`. See [start a stream](#start-a-stream). |
| `webcam.config` | `config`, or `reset` set to `true` |
| `webcam.stop`, `mic.stop`, `speaker.stop`, `screen.stop`, `desktop.stop` | None |
| `browse.stop` | An optional `device`. Without `device`, it ends every Browse PC session. It returns `not_active` when no session ends. |
| `approve.request`, `approve.enroll`, `approve.wait`, `approve.cancel` | For the approval helper and `flux-cli approve`. See [approval](#approval). |
| `ssh.keys` | None. The result has the ssh-agent `socket`, an `error` when `fluxd` has no socket, and the `keys` of the connected phones. Each key has `device`, `name`, `key` for `authorized_keys`, and `fingerprint`. See [SSH key on the phone](ssh.md). |
| `settings.set` | `key`, `value` |
| `update.install` | None |
| `update.sendApp` | `device` |

`share.url` takes only an `http` or `https` URL with a host.
`share.text`, `share.url`, and `clipboard.send` refuse a text of more than 256 KiB with `too_large`.

`settings.set` takes these keys with a boolean `value`: `autoClipboard`, `notifications`, `shareHome`, `pauseMediaOnCall`, `syncDnd`, `herdr`, `herdrControl`, `herdrTerminals`, `remoteInput`, `remoteDesktop`, `checkUpdates`, `motionCues`, and `motionAuto`.
`name`, `downloadDir`, and `motionSize` (`small`, `medium`, or `large`) take a string.
`clipboardLimit` takes an integer between 1 and 500 (default 50).
`motionIdle` takes an integer between 30 and 3600 (seconds).
`motionSensitivity` takes a number (`0.5`, `1`, or `1.6`).
To turn the release check off or on over IPC, send:

```json
{"id":4,"method":"settings.set","params":{"key":"checkUpdates","value":false}}
```

### Pairing

`pair.request`, `pair.accept`, `pair.reject`, and `pair.unpair` return the device that they acted on:

```json
{"id":7,"method":"pair.request","params":{"device":"Pixel 8"}}
{"id":7,"result":{"device":"DEVICE_ID","name":"Pixel 8","key":"5EE6825F974ED59A","fingerprint":"0A1B2C3D4E5F6071"}}
```

| Field | Value |
| --- | --- |
| `device`, `name` | The device ID and the name. |
| `key` | The verification key of the request: 16 uppercase hex digits, without spaces. Empty for `pair.unpair` when no pair request is open. |
| `fingerprint` | The `fingerprint` of the device, as in the state. |

`pair.address` connects to a device without discovery and returns its `device` ID and its `name`.
It waits up to 40 seconds. Then send `pair.request` with that ID.
The device must show Flux, because a phone takes a link from a new computer only then.
A failed connection returns the code `unreachable` with the cause.

`pair.request` finds a name only among the devices that are connected and not paired.
`pair.accept` and `pair.reject` find a name only among the devices with `pairState` `incoming` or `confirm`.
A client follows the device ID of the result, so that another device with the same name cannot change the answer.

A pairing that this computer starts has 2 steps:

1. `pair.request` sets `pairState` to `requested`, and the device shows the key.
2. When the device accepts, `pairState` changes to `confirm`. The device pinned this computer, but `fluxd` pins the device only after `pair.accept`.

In state `confirm`, `pair.accept` pins the device and sends nothing to it.
`pair.reject`, the timeout of 30 seconds, and a new link of the device send `pair: false`, so that the device removes its pin.
When the link of the pairing closes, `fluxd` sends `pair: false` on the next link of the device with the same certificate.

`pair.accept` and `pair.reject` take the `key` that the user compared.
The key can have spaces and lower case letters.
With a `key`, fluxd acts only on the pairing with that key, and returns `no_request` when the open pairing has another key.
The Flux window and `flux-cli` always send the key:

```json
{"id":8,"method":"pair.accept","params":{"device":"DEVICE_ID","key":"5EE6825F974ED59A"}}
```

`pair.unpair` sends `pair: false` to the device, closes its link, and ends each session of the device.

## Errors

An error has a `code` for scripts and a `message` for people.
These codes need a step from the client:

| Code | Meaning |
| --- | --- |
| `ambiguous` | The name matches more than 1 device. The message lists the device IDs. Send the ID. Without `device`, more than 1 paired device is connected. |
| `unknown_method` | fluxd does not know the method, for example an earlier `fluxd`. |
| `not_found` | No device, command, transfer, clipboard entry, or request has the name or the ID. |
| `no_device` | No paired device is connected, and the request has no `device`. For `webcam.start`, `mic.start`, and `speaker.start`, no connected device can take the request. |
| `not_supported` | The device cannot do the request, for example an earlier app. |
| `already_active` | A stream of that kind runs. Stop it first. |
| `too_soon` | The same request went to the same device less than 3 seconds ago. Wait, then send it again. |
| `not_paired`, `offline` | The device is not paired, or it has no link now. |
| `unreachable` | `pair.address` cannot open a link to the address. The message gives the cause. |
| `no_request` | No device with the name has an open pair request, or the open pairing has another `key`. |
| `not_saved` | `pair.unpair` could not save `devices.json`; the device is unpaired only until fluxd restarts. Or `clipboard.pause` or `clipboard.resume` could not write or remove the pause marker (the plain pause only); the call took effect, but a restart of fluxd brings back the state before it. |
| `too_many` | `clipboard.pauseOwned` for a ninth owner. A renewal by an owner that holds a pause still works. |
| `too_large` | The text has more than 256 KiB, the most that fluxd sends to a device. |
| `bad_params`, `bad_setting` | A parameter or a setting is missing or has the wrong type. For `clipboard.pauseOwned` and `clipboard.resumeOwned`, also an `owner` that is empty, longer than 64 bytes, not valid UTF-8, or has a control character or U+FFFD. For `clipboard.pauseOwned`, also an `expires` that is missing or outside 1 to 3600. |

The [herdr wire format](herdr.md#wire-format) uses the code `blocked` for a prompt to an agent that waits for a choice.
That code comes in a `flux.herdr` packet on the link of the device, not on this socket.

## Start a stream

`webcam.start` and `mic.start` ask a device to start its camera or its microphone for this computer.
`speaker.start` asks a device to play the audio of this computer.
The device asks its user first. The stream starts only after a tap on the device.

```json
{"id":9,"method":"webcam.start","params":{"device":"Pixel 8"}}
{"id":9,"result":{"device":"DEVICE_ID","name":"Pixel 8"}}
```

The result names the device that got the request: the `device` ID and the `name`.
It does not mean that the stream started.
The stream shows in `webcam`, `mic`, or `speaker` of a later state event.

Without `device`, fluxd selects the only paired, connected device with `streamrequest` in its `plugins`.
For `speaker.start`, the device must also have `speaker` in its `plugins`.
With no such device, the method returns `no_device`.
With more than 1, it returns `ambiguous` with their names.

A `device` that cannot take the request returns `not_supported`.
A `device` that is not paired returns `not_paired`, and a `device` with no link now returns `offline`.
A `fluxd` in headless mode returns `not_supported` for each request.
While a stream of that kind runs, the method returns `already_active`.
A second request of the same kind to the same device in 3 seconds returns `too_soon`.

`speaker` in the state is null while no phone plays the audio of this computer:

```json
{"active":true,"to":"DEVICE_ID","toName":"Pixel 8","rate":48000,"channels":2,"mute":true,"muted":"Laptop Speakers"}
```

`mute` is true when the phone asks `fluxd` to mute the default output.
`muted` is the description of the output that `fluxd` muted, and `muteError` tells why it could not.
After a failed start, the object has only `error`.
See [start from the computer](camera.md#start-from-the-computer).

## herdr

The `herdr` field of the state has the agents, the terminals, and the switches of the [herdr agents](herdr.md).
The socket has no herdr method.
The apps talk to `fluxd` with `flux.herdr` packets on their link:

- A `prompt` has an `answer` flag. Without `"answer": true`, fluxd refuses a prompt to an agent that waits for a choice, with the code `blocked` and the message `The agent waits for a choice. Pick a choice first.`
- An app can add a `request` number to `keys`, `prompt`, `input`, `create`, `close`, `terminal_open`, and `terminal_release`. fluxd copies it into the answer: `sent`, `created`, `closed`, `terminal_opened`, or `terminal_closed`.

See the [wire format](herdr.md#wire-format).

## Approval

Read the handler before you add a client call.
The approval helper applies additional peer and signature checks beyond this general socket protocol.
See the [approval design](approve.md).

- `approve.request` and `approve.enroll` start a request and return its `id`.
- `approve.wait` with the `id` waits for the answer of the phone, for at most 50 seconds. After 50 seconds, it returns the state `pending`, and the client calls it again. When the wait time of the request ends in this call, `fluxd` cancels the request on the phone.
- `approve.cancel` with the `id` ends the request and closes it on the phone.

An `approve.request` or `approve.enroll` belongs to the connection that started it.
When that connection closes, `fluxd` ends the request and closes it on the phone.
So a stopped `sudo` does not keep the phone busy until the timeout.
The helper connects only to `/run/user/<uid>/flux/fluxd.sock`. It does not read `FLUX_SOCKET` or `XDG_RUNTIME_DIR`.
While a `sudo` approval or an SSH sign request waits on a phone, `approvals` in `state` lists its `kind` (`sudo` or `ssh`), `device`, and `since`.
It omits enrollments and never includes the PAM service, user, command, key, fingerprint, or signature.
A disconnect or an unpair cancels the waiting `sudo` request of that device at once.
`approve.wait` then returns `{"state":"failed","error":"cancelled","message":"…"}`, and the phone is told to close its prompt.

## Clipboard

The [workflow controls](workflows.md) expose these additional IPC methods:

| Method | Parameters |
| --- | --- |
| `transfer.retry`, `transfer.cancel` | `id` identifies a transfer. |
| `clipboard.delete` | `id` identifies a history entry or saved snippet to delete. |
| `clipboard.clear` | Optional `all` to also remove saved snippets. |
| `clipboard.pin` | `id` identifies a history entry. Optional `expires` is a Unix timestamp in seconds. |
| `clipboard.unpin` | `id` identifies a saved snippet. |
| `clipboard.search` | `text` contains the query. The result is an array of matching entries. |
| `device.settings` | `device` selects the paired device. |
| `device.settings.set` | `device`, `key`, and `value`. A null value removes the override. |
| `notification.rule.add` | `config` contains `app`, `mode`, and optional `device`, `until`, `start`, and `end`. |
| `notification.rule.remove`, `automation.remove` | `id` identifies the rule. |
| `automation.add` | `config` contains `event`, `command`, and optional `device`, `below`, `cooldown`, and `disabled`. |

The settings snapshot includes `deviceRules`, `notificationRules`, and `automationRules`.
Clipboard entries include `pinned` and optional `expires` for saved snippets.
Queued transfers use `waiting` while the device is offline or a retry waits.

Each `clipboard` entry has an `id`, and `text` or an `image` with the path of a PNG, JPEG, GIF, or WebP file.
The text of an image entry is empty.
The state holds only the first 1024 bytes of a longer text.
Such an entry has `"truncated": true` and the full length in bytes in `size`.

`dir` is `in` for an entry from a device and `out` for an entry of this computer.
`device` names the device that sent the entry or that got it.
A local copy that clipboard sync sent has an empty `device` and the IDs of the devices that got it in `to`.
`source` tells where the entry came from:

| `source` | Entry |
| --- | --- |
| empty | A clipboard copy, or a clip that Send clipboard sent. |
| `share` | A text that a device shared, or a text from `share.text`. |
| `scan` | A text that the phone camera scanned. |
| `link` | A web link that a device opened on this computer, or a link from `share.url`. The link does not go on the clipboard. |

To put an entry on the desktop clipboard again, call `clipboard.copy` with its `id`:

```json
{"id":4,"method":"clipboard.copy","params":{"id":"a1b2c3"}}
```

The call copies the full text or the image of the entry.
`clipboard.copy` also accepts `text`, or `path` with the `image` of an entry in the history.
`clipboard.send` without `text` sends the image on the desktop clipboard, or else its text.

`clipboard.pause` stops the automatic sync of copies on this computer until `clipboard.resume`.
A copy that fluxd handles while paused goes to no device, stays out of the history, and is not sent to a device that connects later.
A pause also clears the last copy that a device would get when it connects.
It stops an automatic image send at once, and a text send before its next device.
A send that passed its check just before the pause can still go out; it holds a copy from before the pause.
Every copy made while paused is dropped, however late its record arrives.
A copy made in the 250 ms after a resume is dropped too, so a new copy in that time isn't synced.
The watcher ignores a repeat of the last copy at any time, so a value copied while paused doesn't sync by copying it again after the resume; copy something different or send it by hand.
The 250 ms count from the start of the watcher script, so on a very loaded machine a copy whose script starts more than 250 ms after the copy, with a resume in between, can still sync.
Manual `clipboard.send` still works while paused, and clips from devices still arrive.
`clipboard.pause` and `clipboard.resume` are idempotent. They set and clear the plain pause only, unless `resume` has `force`.
`clipboard.pauseOwned` holds a pause for an `owner` until `expires` seconds pass or `clipboard.resumeOwned` ends it.
The clipboard stays paused until the plain pause and every owned pause have ended, and the 250 ms after a resume start when the last one ends.
A second `clipboard.pauseOwned` with the same owner is a renewal: it replaces the expiry. The clear and the stop above happen on every pause call.
One continuous hold by an owner lasts at most 1 hour, however often it renews, and at most 8 owners may hold one at the same time.
A renewal near the cap returns an `expires` earlier than asked, possibly now, so check it: when it has passed, the hold has ended, and the next call starts a fresh hour.
An owner is a label, not a lock. fluxd does not identify socket callers, so use a unique label for each job, such as `nixi:JOB_ID`.
Labels are untrusted text: show them as text, never as markup or commands.
Owned pauses do not survive a restart of fluxd. Read `state` before and during the job, and renew when your entry is missing from `clipboardPauses`.
An older fluxd answers `unknown_method` to the owned methods and ignores `force`. Treat that as an error, not as "no pause".

## Text messages

`sms.refresh` asks the phone for the latest message of each conversation.
The conversations arrive in the `conversations` list of the device in the next state event.
The answer of Flux for Android replaces the list, so a conversation that you delete on the phone goes.
An older app only adds conversations.
`sms.thread` returns the last 100 messages of 1 conversation, the oldest first:

```json
{"id":5,"method":"sms.thread","params":{"device":"Pixel 8","thread":12}}
{"id":5,"result":{"messages":[{"id":881,"thread":12,"body":"On my way","address":"+15550100123","addresses":["+15550100123"],"name":"Kari","time":1790000000,"outgoing":true,"pending":false,"failed":false,"read":true}]}}
```

`name` is the contact name, or the address when the phone has no contact.
`pending` marks a sent message that is still on its way, and `failed` marks a sent message that the phone could not send.
A phone that does not answer in 8 seconds returns the `timeout` error.

`sms.send` sends a text message through the phone:

```json
{"id":6,"method":"sms.send","params":{"device":"Pixel 8","addresses":["+15550100123"],"body":"On my way"}}
{"id":6,"result":{}}
```

The result means that the request went to the phone.
The phone reports the sent message, and the conversation changes in a later state event.
Flux for Android sends a text message to 1 address. More addresses return the `unsupported` error.
A connected phone that does not share text messages returns `not_supported`.

### Outbox

fluxd adds each text message that `sms.send` sends to the `outbox` list of the device, the oldest first.
The window shows the entries in the thread, with **Sending…** or **Not sent** under each one.

```json
{"thread":12,"address":"+15550100123","body":"On my way","time":1790000000,"outgoing":true,"pending":true,"failed":false}
```

| Field | Value |
| --- | --- |
| `thread` | The thread of the newest conversation with only this address, or `-1` when no conversation has the address. |
| `address`, `body` | The address and the text of the message. |
| `time` | The Unix time of the send, from the clock of the computer. |
| `outgoing` | Always `true`, so that a client can show the entry as a message of `sms.thread`. |
| `pending`, `failed` | `pending` is `true` while fluxd waits for the phone. After 60 seconds without a report, `pending` changes to `false` and `failed` changes to `true`. |

fluxd removes an entry when the phone reports a sent message with the same text in the same thread, or to the same number: a phone number matches on its last 8 digits.
A message from the phone that is more than 120 seconds older than the entry does not count.
When the clock of the phone is further behind, fluxd measures the gap from the time of the phone in the packet.
A late report also removes a failed entry.

fluxd keeps at most 50 entries for each device. A new entry removes the oldest one.
An unpair removes all entries of the device.
A device that stops offering its text messages also loses its entries.
fluxd keeps the outbox only in memory, so a restart of fluxd also removes the entries.

## Extra addresses

`addresses.add` and `addresses.remove` change the extra addresses of a paired device.
`fluxd` dials these addresses while the device is offline, for example through [Tailscale](tailscale.md).

```json
{"id":4,"method":"addresses.add","params":{"device":"Pixel 8","address":"pixel-8"}}
{"id":4,"result":{"device":"Pixel 8","address":"pixel-8","addresses":["pixel-8"]}}
```

The result gives the address in its stored form and the new list.
Each device in the state has the same list in its `addresses` field.
An address with a port or a scheme returns the `bad_address` error.
A sixth address returns `too_many`.
An address that the device does not have returns `not_found` from `addresses.remove`.
