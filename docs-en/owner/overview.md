# Overview

![Overview: what needs attention, the servers and who is online now](../assets/screenshots/home.png)

**Overview** is the first screen an owner sees. It answers one question: do you need to do anything right now?

## Needs attention

If everything is fine, the top says **"All good"**. Otherwise there is a counter and a list, where every row has a button
that leads straight to the solution.

| What happened | What to do |
|---|---|
| Somebody asks for help | Read what is wrong and [answer](#help) |
| A server does not respond | Open the server and press ["Check from Russia and Europe"](servers.md#outside): then it is clear whether it is off or its address is blocked |
| A server is closed in Russia, in some of its networks, or only the hub does not see it | That is what other networks answered. Open the server: it says [what to do](servers.md#outside) |
| A server answers the hub only now and then | The server works, but some connections to the hub are lost on the way. [What it means](servers.md#shaky) |
| A server seems to be blocked, not everybody can reach it, or one protocol is closed | Open the server: it says who gets no answer and [what to do](servers.md#reach) |
| A protocol is not working | "Fix" opens the protocols of the server with a hint. The hub repairs some of the problems itself |
| The server's system has a dangerous hole or has been waiting for an update for a long time | Turn on the filter and update the system: [how to do it](servers.md#system) |
| More than 85% of the traffic is used | Check who uses how much, or move to a bigger plan |
| No master key is set | Set it in [System](../admin/backups.md#master-key) |
| There are no backups | Turn them on in [System](../admin/backups.md) |
| A new version is out | [Update the hub](../deploy/updates.md) |

Only an administrator sees the last three rows.

## Somebody asks for help {#help}

The app has a ["Help me"](../member/app.md#help) button. When a person writes to you, Overview shows
**"Mom asks for help"**: from which device, when, what she wrote and, in one sentence, what the reason seems to be. The hub
puts this sentence together from what it knows itself (access is paused, the limit is used up, the server is blocked) and
what the app has seen.

- **The button with an action** takes you to where you can fix it: resume access, raise the limit, fix the protocol,
  change the address.
- **"Answer"** sends a few words to the app. You can add a button to the answer: take another city, connect in
  another way, update the app. The person sees it under the answer, and nothing changes until they press it.
- **"Details"** shows which servers and protocols answered the device, and the version of the app.
- **"Solved"** closes the request. The person can close it too. The hub deletes it after 30 days.

The answer appears in the app within a minute if the app is open, and within an hour if only the VPN is running. A device
always has one request: a new one replaces the old one.

The request is visible to the owners of the groups the person belongs to, and each of them sees only their own servers in
it. An administrator sees it only if the person is not in any group. This needs app version 0.17.0 or newer.

## Servers and "Online now"

For each server you can see how many devices are going through it right now and how much traffic has passed in the current
paid period. If the plan has a limit, the share used is shown next to it.

On the right are the people who are online now and their devices. **"Added outside the hub"** means
[external clients](vpn.md#external): their keys were not created in the panel, so they have no names.

## Search

The **"Find"** button or **⌘K** (**Ctrl+K** on Windows and Linux) opens a search across the whole hub. Start
typing the name of a person, the name or address of a server, a section or an action, for example "add" or "dark", and press Enter.

## Other sections on a phone

The bottom menu only has room for the main sections. **Monitoring**, **Events** and **System** open from the bottom of Overview.
