# Users

![Managing the users of an instance](../assets/screenshots/users.png)

The **Users** tab in the **People** section is available to the administrator and shows all accounts of the instance. Here you
approve registrations, edit data, change passwords and delete users.

## The list of users

Administrators are shown above everyone else. For each account you see the name, the **"Admin"** mark (if it is an
administrator), the status, the phone number and the creation date. With three or more users, a search by
name and phone appears.

### Account statuses

| Status | Meaning | Can sign in |
|---|---|---|
| **Active** | An ordinary working account | Yes |
| **Pending** | Registered but not approved yet | No |
| **Blocked** | The administrator has closed access | No |

## Approving registrations {#approve}

When a person registers **without an invitation**, their account is created with the status
**"Pending"**, and they cannot sign in. To approve it:

1. Open the user in the list.
2. In the **"Status"** field choose **"Active"**.
3. Press **"Save"**.

To close access for a while, change the account to **"Blocked"**.

!!! tip "Invited people need no approval"
    If a person joins with an [invite link](../owner/groups.md#invite), their account
    is activated automatically. You do not have to approve it by hand.

## Editing a user {#edit}

A click on a row opens the **"User data"** window:

- **Name** and **Phone** (the phone number is the login).
- **Status**: for ordinary users. An administrator is always active, and that status cannot be edited.
- **Password**: the **"Set new"** button lets you type a password or **"Generate"**
  a random one. The old password is stored as an irreversible hash (Argon2) and is not shown.

Saving applies all the changes at once. The password changes only if you have set a new one.

## Deleting a user

In the user's window there is a **"Delete user"** button (not available for an administrator).
Confirm:

> The account will be permanently deleted.

## Who an administrator is

Administrator is a special mark on an account. Administrators see the **Users** tab and the
**System** section, and they are always "active".

!!! note "How administrators are appointed"
    The first administrator is created during the [first setup](../guide/first-run.md). You can also
    set an administrator with environment variables when you install the instance
    (`VPNHUB_ADMIN_PHONE` / `VPNHUB_ADMIN_PASSWORD`). The administrator mark cannot be switched in the
    user's edit window; this is done at the level of the instance.
