# What leaves your device

The VPN Hub app has no ads, no analytics and no account with its author. The author does not learn that you have installed
it and gets nothing about you. The app talks to the hub that you have connected it to, and to the few addresses in the
table below.

## Whom the app talks to

| Where | What for | What they see | How to turn it off |
|---|---|---|---|
| Your hub | To get servers and keys, and once an hour what is new | The key of the device, the versions of the app and the system, your IP address | Remove the hub in “Settings” → “Hubs” |
| Your hub | [To tell which servers do not answer](../member/app.md#reports) | The server, the way to connect, whether it answered, the kind of internet: mobile or other | “Settings” → “Hubs” |
| Your hub | [A request for help](../member/app.md#help-sent) | What the screen shows before it is sent | Sent only when you press the button |
| GitHub | To learn about a new version and load it | An IP address, as with any site that you open | “Settings” → “App” |
| Cloudflare, `1.1.1.1` | To find the addresses of the sites that go through the VPN | Names of sites, and the address of the VPN server instead of yours | Set a DNS server of your own in “Settings” |
| Google, `gstatic.com` | To check that a server works | An empty request from the address of the VPN server | Not possible: without it “Auto” would not notice a broken server |
| Cloudflare and jsDelivr | To check a connection when you press the button | A download of 64 KB from the address of the VPN server | Sent only when you press the button |
| A few well-known sites | To find out why the VPN does not connect | An ordinary visit to a page without the VPN | Only while the VPN is on and has no connection |

If you have added [a subscription of your own](../member/app.md#own), the app updates it by the link that you have pasted.

## What stays on the device

Settings, keys, the log of the app and [the count of traffic](../member/app.md#needs) are kept only on the device itself.
Nothing is counted until you turn it on. Removing the app from Windows deletes these files.

## What the owner of the hub sees

The owner sees your devices, when they were online and how much traffic went through each server. The hub keeps no list of
sites and shows none. But all the traffic of the VPN goes through the servers of the owner, so use the hub of a person
you trust.

The hub itself runs on the server of its owner. It sends nothing to the author of the program.

## Questions

Does the app contact anything else? That is a bug, [please report it](https://github.com/AlexeyShalaev/vpn-hub/issues).
All the code is open [on GitHub](https://github.com/AlexeyShalaev/vpn-hub).
