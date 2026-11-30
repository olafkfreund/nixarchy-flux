---
status: approved
issue: 82
author: olafkfreund
---

# Flux transfer reliability and companion workflows

## Problem

Duplicate daemon startup and damaged trust state can destroy transfer data. Other failures can strand or duplicate transfers, apply a clipboard write after revocation, or resume media during a call. Linux, Android, and browser users also need clearer controls and an installable fork release.

## Proposed outcome

Transfers survive ordinary restart and recovery cases. Device settings take effect before queued work writes, overlapping calls keep media paused, and users can see and use the controls their connected device supports. Linux and Android changes receive relevant checks before merge.

## Affected users and systems

Flux daemon, CLI, Linux Qt and Omarchy clients, Android phone clients, and browser extension users.

## Constraints

Preserve existing trust checks and file safety. Windows and Apple work is excluded by the owner. Release publication and persistent Firefox distribution use the existing release process and depend on available signing and distribution access. Bluetooth LE remains deferred.

## Open questions

None for the approved implementation scope. Release and browser signing availability must be verified separately.
