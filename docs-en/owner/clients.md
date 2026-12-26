# Who uses a server

![Monitoring: recent client activity and traffic on all servers](../assets/screenshots/monitoring.png)

On the page of each server, below the block with the VPNs, there are two sections that show where the server
is used and who actually uses it.

## Where used

Shows how the server has been given out:

- **Pools**: which pools it belongs to.
- **Groups**: which groups can use it, and **how exactly** (directly or through a pool). Click a group
  to open its page.

If the server is not in any pool and has not been given to any group, the section says so.

## Users with access

![Clients and configs of a server: pausing and revoking access](../assets/screenshots/server-access.png)

A list of the people who can use this server. For each person you see:

- their name and phone number;
- the **groups** that give them access;
- the mark **"no access"** if the person is formally tied to the server but has no effective access
  right now (for example, none of the VPNs they are allowed to use is left on the server);
- **issued configs**: for which device and with which protocol, with the status.

### Rename a config

The pencil button next to a config lets you give it a clear name (for example, "Anna's iPhone"). The same name is
used for the client on the server.

### Revoke a config

The trash button next to a config revokes it. Confirm:

> The config "…" will stop working: the peer will be removed on the server, and the user will lose access to this server
> through it.

If the panel could not confirm that the client was removed on the server, the config stays in the list.
The old key may still work. Check the state of the server before you try again.
You can do the same in the ["… · details"](vpn.md#peers) window.

## Revoke a config or narrow access: which to choose

These two operations mean different things:

| Action | What it does | When to use it |
|---|---|---|
| **Revoking a config** | Removes one particular config on the server | One device is compromised; access has to be issued again |
| **Narrowing access** ([Access](access.md)) | Closes the server or VPN to the whole group; configs are revoked automatically | A group or a person should no longer use the server |

!!! note "You revoked a config, and it came back?"
    If the person **still has access** to the server (through a group), they can simply get
    a config again in "Set it up by hand". To close access for good, remove the server or VPN from the
    access of the group, or remove the person from the group. The panel will then remove the configs itself and will
    not let them get new ones.


## Changing access in Xray

Adding a client, revoking, pausing and resuming can interrupt all active sessions
in the container concerned. The same goes for changing Reality or a chain and for turning on
statistics. When you change access for several devices of one user, use
the common pause button. The panel puts everything into one edit per container and skips the restart
if the content of the configuration has not changed.

Server protection blocks both single operations and pausing or resuming in bulk.
If protection is turned on after the file has been read, the hub checks the permission again before it sends
the new configuration. A script already running on the server may finish.

If only a part succeeded, refresh the list and check the status of each device.
TCP/REALITY and XHTTP run in separate containers. Success in one does not guarantee that the change
was applied in the other. XHTTP is issued as a separate VLESS profile with the server's path and the
`auto` mode. For TCP the hub uses Vision. You need to confirm import and data transfer
in the client you have chosen.

### Checking and recovery

The hub sends files over SSH through stdin, checks the candidate with the command
[`xray run -test`](https://github.com/XTLS/Xray-core/blob/v25.8.3/main/run.go)
and compares the checksums of the original files before replacing them. The limit for each file is
4 MiB. After the restart the hub checks that the Xray process is there. This check does not prove
that the tunnel works.

If the start fails, the panel tries to restore the previous files and checks the
process again. If SSH is lost or the rollback fails, the state may be unknown.
Stop any competing operations, check the process and compare the files in
`/opt/amnezia/xray/.hub-edit` inside the container with the working files. The directory may
contain secrets. Do not publish it, and do not delete it until the recovery is finished.
While it exists, further changes are blocked.

### Local check for developers

`POST /api/v1/servers/{sid}/clients/pause-batch` takes `ids`, 1–200 config IDs,
and a boolean field `pause`. Only the owner has access. The response contains `ok`, the target
`status`, and the ID lists `applied` and `failed`. If only a part was applied, `ok=false`.
From the backend directory run
`uv run pytest tests/unit/infra/provisioning/test_xray_edit.py tests/integration/services/test_server_access.py`.
The test bench replaces Docker and SSH, checks the rollback on temporary files and uses SQLite.
It needs a POSIX shell, or Git Bash in the standard Windows directory.
