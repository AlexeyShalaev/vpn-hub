# How VPN Hub works

This page explains the roles and the main ideas that the rest of the documentation relies on. If you meet a word you do
not know, the answer is most likely here or in the [glossary](../help/glossary.md).

## Roles {#roles}

Your role decides which sections you see in the menu. VPN Hub works it out automatically, there is nothing to assign.

| Role | How you get it | Sections in the menu |
|---|---|---|
| **Owner** | You have at least one server or group | Overview · Servers · People · Finance · Monitoring · Events |
| **Member** | You have no servers or groups of your own | My VPN · Servers · Apps · Help |
| **Administrator** | A mark given for the whole instance | + System and the tab "Users" in "People" |

A few details:

- **You become an owner automatically.** As soon as you add your first server or create your first group, the sections of
  an owner appear. Until then you are a member.
- **Administrator is a separate mark.** The first administrator is created on the [first start](first-run.md), the others
  are appointed by an administrator. An administrator is always "Active" and cannot be blocked. Administration (Users,
  System) has nothing to do with being an owner or a member: it is about managing the instance itself.
- **Roles can be combined.** The person who set up the panel is usually both an administrator and an owner. You can also
  be only a member, only an owner, and so on.

!!! note "Mode"
    An owner can switch to the member view to see the panel the way a member does: **Profile → Mode**. You can also
    put this switch in the menu there. It only changes which sections are shown, your access and data stay yours. More
    about it: [Profile and security](../help/profile.md#mode).

## Main ideas

```
Server (your VPS)
  └─ VPN software: Amnezia | OpenVPN | Outline   ← installed by the panel over SSH
        └─ protocols (Amnezia has several)       ← each one = a separate container

Group (those you share with)
  ├─ Members (people)
  └─ Access: a server pool  and/or  individual servers (+ a choice of VPN)

Member
  └─ Device (phone, laptop, router…)
        └─ Config = access to one VPN on one server
```

A **server** is the VPS you rent. The panel keeps its address and SSH access (encrypted) and uses this access to install
and look after the VPN. VPN Hub itself does not live on this server, only the VPN containers do.

**VPN software (vendor)** is what exactly is installed on the server. There are four options:

| VPN | What it is good at | What is inside |
|---|---|---|
| **Amnezia** | Disguises itself as ordinary traffic, the best one against blocking | AmneziaWG, AmneziaWG Legacy, Xray Reality, Xray XHTTP |
| **Hysteria2** | Fast, good on unstable and mobile connections | Hysteria2 on top of QUIC |
| **OpenVPN** | A classic that works with the widest range of devices | OpenVPN |
| **Outline** | One key, the simplest option for beginners | Shadowsocks (shadowbox) |

**Protocol.** One vendor can run several protocols. Amnezia has four (AmneziaWG, AmneziaWG Legacy, Xray Reality,
Xray XHTTP), and you tick the ones you want; each runs in its own container with its own port. OpenVPN, Outline and
Hysteria2 have one protocol each. When members get a config, they
can choose the protocol if there are several. More about it: [Installing a VPN on a server](../owner/vpn.md).

A **device** is a phone, tablet, computer or router of a member. Configs are issued for one particular device, so that
they can be told apart and revoked one by one.

A **config** is the access to one VPN on one server for one device. It is what a member loads into a VPN app. The owner
can [revoke a config](../owner/clients.md), and then it stops working.

A **group** is a set of people you share access with (for example, "Family"). Inside a group, people have roles (member or
group admin).

A **pool** is a named set of servers (for example, "Europe"). Pools are handy for giving access in bulk: give a group a
pool, and it gets all the servers inside; add a server to the pool, and it appears for every group that has the pool.

**Access** is what is open to a group. You can give it in two ways, also combined: a whole **pool**, or **piece by
piece**, as individual servers and even individual VPNs on them. More about it: [Pools and access](../owner/access.md).

## How it all fits together: the usual path

1. The **owner** adds a server and installs a VPN on it.
2. The owner creates a **group** and gives it **access** to the server (directly or through a pool).
3. The owner invites **members** with a link or a QR code.
4. A **member** adds a **device** and gets a **config**.
5. The member loads the config into a VPN app and connects.

With [the VPN Hub app](../member/app.md), steps 4 and 5 happen by themselves: the member signs in to it and turns the VPN on.

Now choose your path: [Quick start for an owner](quickstart.md) or
[Joining a group for a member](../member/join.md).
