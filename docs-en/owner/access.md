# Pools and access

![Setting up which servers and protocols each group can use](../assets/screenshots/access.png)

Access defines which servers (and which VPNs on them) are open to a group. You set it up in
**People → Access**.

There are two ways to give access to a group, and you can combine them:

- **by pool**: a whole set of servers at once;
- **individually**: single servers, down to particular VPNs on them.

The resulting (effective) access of a group = the servers of its pools **plus** the servers given individually.

## The "Access" screen

1. At the top, choose the **group** you are setting up access for.
2. Below it is a **summary**: how many servers the group can use.
3. Further down there are two blocks: **Server pools** and **Individual servers**.

## Server pools

A pool is a named set of servers (for example, "Europe"). Pools are handy when you have many servers.

!!! tip "The main advantage of a pool"
    Give a pool to a group, and the group gets every server in it. Add a new server to the pool, and it
    **automatically** appears for all the groups that have this pool. You don't have to update the access
    of each group by hand.

**Create a pool:** press **"New pool"** → enter a name and tick the servers that belong to it.

**Change what is in it:** press **"Members"** next to the pool. If you remove a server, the panel revokes the configs of
the members who no longer have access to it. A config stays if the server is still open through another pool, another
group or individually. Adding a server or renaming a pool revokes nothing.

**Give a pool to a group:** use the switch next to the pool in the "Server pools" block.

**Delete a pool:** press "Delete" in the window with its servers. Groups lose the access they had through this pool,
and configs are revoked by the same rule.

Before you change or delete a pool, the panel shows how many configs will be revoked and on which servers,
and asks you to confirm. If at least one server in the pool is [protected](servers.md#protection), the operation is
not carried out.

When a group gets a server through a pool, **all the VPNs installed on it** are open to the group.

## Individual servers

Here you can give access one server at a time and in more detail:

- The switch next to a server turns access to it on or off.
- Turning it on opens all the VPNs installed on the server; after that you can use the **chip buttons** to
  keep only the ones you need (for example, only Amnezia).

If a server is already open to the group **through a pool**, it is marked 'via pool "…"'. You cannot switch it
individually, because the pool controls the access. Take the server out of the pool or turn the pool off if you
want to control it individually.

## How the resulting access is worked out

- **Through a pool** → all the VPNs installed on the servers of the pool.
- **Individually** → only the VPNs you have chosen, and only those that are really installed.
- The result is both of these together. A server given both through a pool and individually is open to the
  group once (with all the VPNs from the pool).

## Changes to access apply at once

Access is recalculated immediately:

- You **widened** access (turned on a server, a VPN or a pool): the members of the group see the server in
  [My VPN](../member/devices.md) right away and can get a config.
- You **narrowed** access (turned off a server, a VPN or a pool, took a server out of a pool, deleted a pool): the panel
  tries to revoke on the servers the configs that members have lost access to. If the operation is not confirmed, a key
  issued earlier may keep working. Check the configs on the server's page and revoke them again by hand.

To see who actually uses a particular server, open its page: see
[Who uses a server](clients.md).
