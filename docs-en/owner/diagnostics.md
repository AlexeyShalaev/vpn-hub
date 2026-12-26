# When something breaks

A server can answer a TCP check while clients cannot connect, or while the transfer
stops after the first few kilobytes. This page describes what to do and in which order. Each step
shows what the panel has really checked and what is still a guess.

The panel does not name the cause of a failure from a single timeout. Two things happening at the same time do not
prove a cause either. Conclusions about blocking, the provider's routes and the quality of the network
are up to the owner, based on several independent observations.

Start with the server's page: the **"Can the family reach it"** block says whether the server answers the VPN Hub apps and
since when. [How to read it](servers.md#reach). Below are the checks you need if there are no apps or the answer is not
enough.

## Step 1. The summary in the list of servers

In the list of servers each one has a short summary: which check ran
last, from where and when. "TCP to SSH port" only means that the port accepted a connection
from the panel's network. This status does not confirm that the VPN works.

## Step 2. The diagnostic map

Open the server, then **Monitoring → Diagnostic map**. The stages go from the network to the data.

| Stage | Source | What success confirms |
|---|---|---|
| TCP to SSH port | The panel | The port accepted a connection from the panel's network |
| SSH banner | The panel | The banner of the SSH server was received. It does not confirm an SSH login |
| Container | Docker over SSH | The container is running according to a fresh reading of its state |
| VPN session | The owner's word | The owner recorded a connection attempt in a particular network |
| Response integrity | Client report, per network | The last imported report of the tool for this network and protocol, see step 3 |
| Route | Client report, per network | The exit address matched the server's address in all downloads |
| DNS: Hub name | Client report, per network | The device resolved the name of the panel; the time is shown |

Every row has a result and a time. "No data" means that nothing was measured,
not that something failed. "Stale" means that the last measurement is too old to draw conclusions from.
A report from a device goes stale after 15 minutes, and so does a recorded VPN attempt. Reports older
than 30 days are not shown on the map. "Disabled" is shown for a protected server.
For an isolated server the map keeps the earlier results with their dates, but new checks
do not run. An idle client has no fresh handshake, and that does not prove a failure.

The "Response integrity" row shows how many bytes out of the expected number arrived in the last
download, for example "Received 16 KiB of 64 KiB". "Route through VPN not confirmed" means
that the exit address has not been shown to match. It does not mean that the tunnel failed. Runs without the VPN
are shown in a separate row, "Baseline". They describe your network, not the server, and do not count
as a VPN failure.

The tool resolves the name of the panel once, before the first request. The time is shown separately for a run
with the VPN and without it, so slow DNS inside the tunnel is easy to spot when you compare them. An answer from the
device's cache takes about 0 ms. Only the name of the panel is checked, not the DNS of the sites
the client opens. If the name was not resolved, the tool stops and saves a report that can only be
viewed. That result will not appear on the map; the reason and the time are in the file.

Above the map the panel writes a short summary, "What is known", and one **next safe step**.
The summary contains only facts from the rows of the map. A guess is always marked with the word "Hypothesis".
For example, if the transfer stops in one network only, the panel suggests repeating
the check in both networks and comparing. It will call a possible MTU problem a hypothesis.
For an isolated server there is one step: nothing is being checked, lift the isolation.

You may have a successful TCP check, a received banner, a running container and a VPN that does not work, all at once.
In that case go on to the check from a device.

![Diagnostic map: TCP and the SSH banner succeed, the VPN and data transfer do not](../assets/screenshots/diagnostics-map.png)

## Step 3. Checking the transfer from a device

This check runs only when the owner asks for it. The tool does not turn the VPN on or off,
does not change DNS, routes or the firewall, and does not read VPN profiles. How to run it and what the report looks like
is described in [Check transfers from a device](servers.md#check-from-device).

1. On the server's page open **Check transfers from a device**, choose a protocol and press
   **Get a 3-minute code**.
2. On the device, do two runs in the same network: without the VPN and with the VPN connected.
   Then repeat both in another network, for example at home and through a mobile operator.
3. Import the JSON files. Before anything is sent, the panel shows every field of the report.
   Importing the same run again does not create a second measurement.

Examples of conclusions a report lets you draw:

- "TCP to SSH is reachable from the panel. At home the tunnel is up, the transfer stopped
  after 16 KiB of 64 KiB. On the mobile network there is no data." The panel shows the same summary on the
  diagnostic map once the report is imported.
- "The whole file arrived in both networks. The route through the VPN is not confirmed."
  The tool cannot prove that the request went through the tunnel. For that you need
  a control address of your own.

![Client reports: the whole file arrived at home, on the mobile network the download stopped after 16 KiB](../assets/screenshots/diagnostics-transfer.png)

## Step 4. History and choosing a backup server

Under **Monitoring → History and fallback** choose a period and a network. In the
**Compare with server** field choose a candidate for the backup. The panel shows:

- the share of successful attempts, and availability over time: the share of 15-minute windows with data
  that had at least one success. These are different values;
- the median and p95 latency, if there are enough measurements. With few of them it says "Small sample";
- joint failures in shared 15-minute windows;
- prices in their original currencies.

Below, under **Backup candidates**, the panel compares the current server with all your
active servers at once and explains the verdict for each: too little data, weaker than the current one, a risk of shared
failures (the same provider, ASN, prefix or joint failures), or suitable. The
**Mark as backup** button only remembers your choice. More in
[History and choosing a backup server](servers.md#history).

![Comparison with the backup server by observation network and price](../assets/screenshots/diagnostics-fallback.png)

Different providers and different ASNs do not guarantee independence. Choose a backup server that has
successful measurements in the very networks you need, and look at how often the servers failed at the same time.
The panel does not switch clients automatically and does not buy servers.

## Step 5. Before you change anything

Before you change access, reinstall a protocol or edit Reality, read the
warnings in the dialog. Restarting Xray interrupts active sessions. If a server must not be
touched, turn on [protection](servers.md#protection) for it. Protection blocks checks, SSH
and background jobs. Keys already issued keep working on the server.

## What only the owner can do

| Action | Why the panel does not do it itself |
|---|---|
| Running the tool on a device and choosing the network | The panel does not control the devices of clients |
| Turning the VPN on and off between runs | The tool checks the connection that is already chosen |
| Confirming the route with a control address of your own | Without it the exit through the tunnel is not proven |
| Importing a config into a real client after an installation or an update | Synthetic tests do not replace the app |
| Lifting protection before revoking a key | Revoking needs SSH, and protection forbids it |
| Deciding what caused the failure | The panel shows facts and does not assign a cause |

## Demo with synthetic data

You can reproduce a scenario with four made-up servers without access to real ones.
The first server is isolated, on the second only SSH works, the third transfers data in only one
network, and the fourth is suitable as a backup. The commands are in
[tools/demo/README.md](https://github.com/AlexeyShalaev/vpn-hub/blob/master/tools/demo/README.md).
