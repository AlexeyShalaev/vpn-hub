# Groups and members

![The groups you give access to](../assets/screenshots/groups.png)

A group is a set of people you give access to (for example, "Family" or "Friends"). Access to
servers goes to groups, not to separate people, which makes it easier to manage.

## The list of groups

In **People**, on the **Groups** tab, every group is a card with its name, the number of members, avatars and a summary
of access ("N servers" or "no access").

## Creating a group

1. Press **"Create group"**.
2. Enter a name and save.

You automatically become a member of your own group, marked "(you)". On the page of the group
you can then invite people and set up access.

## Invitations {#invite}

The easiest way to add a person is to invite them with a link or a QR code.

1. On the page of the group press **"Invite member"**.
2. Show the **QR code** (the person points a camera at it) or send the **link** (the "Copy" button).
3. The person opens the link, registers right there if they need to, and joins.

The invitation link works both before and after signing in: if the person has no account yet, they create one on the
same screen. What the invited person sees is described in [Joining a group](../member/join.md).

!!! tip "Cancel an old link"
    The **"New link"** button in the invitation window generates a new code. The old link stops
    working at once, which helps if it has ended up in the wrong hands.

## Adding a member by hand

People usually join by themselves with a link, but you can also add a member by hand: use the
**"Add"** button in the "Members" block. The window offers two ways.

### Pick a user {#pick-user}

If the person is already registered in the panel, it is easier to pick them from a list:

1. Open the **"Pick a user"** tab (it opens first if there is anybody to pick).
2. Find the person by name and select them.
3. Choose a **role** and press **"Add"**.

The member becomes active at once, their name comes from their account, and they get the access of the group
immediately. People who are already in the group are not on the list.

Who you can see on the list:

| Who is adding | Who is on the list |
|---|---|
| An administrator of the panel | All active users of the panel, with full phone numbers; you can also search by the digits of a phone number |
| An ordinary owner of a group | Only people they already share a group with (members of their groups and of the groups they were added to). Phone numbers are masked, like `+7 *** ***-12-34`, and search works by name only |

Blocked users and users who are not approved yet are not on the list. This way the owner of a group
does not get a directory of all the phone numbers in the panel: to add somebody you don't share a group with, invite them
with a link or by phone.

### By phone

The **"By phone"** tab is the older way. It also works for people who have no account yet:

- **Name**: how to show the member (for example, "Grandma").
- **Role**: "Member" or "Group admin".
- **Phone**: optional.

What happens depends on the phone number:

| What you entered | Result |
|---|---|
| The phone number of a registered user | An active member at once, with access right away |
| The phone number of a person without an account | A member with the status **"invited"**: they are linked when the person registers or signs in with this number |
| No phone number | A placeholder that only shows who is in the group |

You cannot add somebody who is already in the group (the same user or the same phone number):
the panel says "This user is already in the group".

## Roles of members

![The page of a group: members, roles and limits](../assets/screenshots/group-detail.png)

Each person in a group has a role: **member** or **group admin**. Press the role button in the member's
row to switch it. The creator of the group is marked "admin" and "(you)".

!!! note "Who manages the group"
    The settings of a group (access, members, invitations, renaming, deletion) are managed by its
    **owner**, the person who created it. The "Group admin" role is a mark inside the group; it does not
    hand control of the panel to another person.

## Removing a member

The cross button in a member's row removes them from the group. The member immediately loses access to all
the servers of this group, and the configs they got through it are **revoked automatically** on the servers.

## Renaming and deleting a group

- **Rename**: the pencil button at the top of the group's page.
- **Delete**: the trash button. Confirm:

    > Members will lose access. This action cannot be undone.

When a group is deleted, all its members lose the access it gave them, and the related configs
are revoked on the servers.

What a group can use is set up in [Pools and access](access.md).
