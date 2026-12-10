# Passkey auth and invitations

Passkey auth and invitations let an administrator bootstrap the first account from the CLI, sign in and out with WebAuthn passkeys, invite teammates with single-use links and optional 6-digit verification codes, and approve open-signup users.

## Sub-features

- `auth-bootstrap` issues a single-use administrator invitation from `admin:bootstrap` only while no administrator exists.
- `auth-passkey-login` signs an active user out and back in using their registered passkey.
- `auth-invite-code` issues a one-time invitation link with a 6-digit verification code that rejects wrong codes and cannot be reused.
- `auth-open-signup` lets an administrator switch registration to `open_signup`, holds walk-in users in `pending`, and unlocks access after approval.

## How to get to it (user POV)

- Run `admin:bootstrap --email <email>` from the server CLI on an uninitialized database.
- Open `/login` and choose `パスキーでログイン`, or open `/register` (with or without `?invite=<token>`).
- Open `招待` (`/admin/invitations`), `管理` -> `設定` (`/admin/settings`), and `ユーザー` (`/admin/users`) from the administrator top navigation.
- Open `パスキー` (`/settings/passkeys`) to manage personal passkeys.

## Driving it with control-atlas

Preconditions:

- Launch an unseeded instance with `$CTL launch --no-seed` so no administrator exists yet.
- `$CTL doctor` reports `healthy: true` with `users: 0`.

- **Bootstrap first admin.** Issue the bootstrap invitation from the isolated CLI. Run `$CTL cli --save auth/bootstrap.json -- admin:bootstrap --email admin@example.com`. Exit code is `0` and stdout ends with `http://localhost:<port>/register?invite=<token>`.
- **Register admin passkey.** Open the emitted invite URL in the `admin` session, fill display name, and register. Run `$CTL browser goto "$INVITE_URL"`, `$CTL browser fill --testid name --value "Admin Ada"`, `$CTL browser click --testid register`, and `$CTL browser wait-url --pattern "/projects$"`. `current-user` shows `admin@example.com`.
- **Verify bootstrap lock.** Attempt a second bootstrap. Run `$CTL cli --allow-nonzero --save auth/bootstrap-second.json -- admin:bootstrap --email second@example.com`. Exit code is non-zero and stderr mentions that an administrator already exists.
- **Sign out and sign back in.** Log out and authenticate with the virtual passkey. Run `$CTL browser click --testid logout`, `$CTL browser wait-url --pattern "/login$"`, `$CTL browser click --testid login`, and `$CTL browser wait-url --pattern "/projects$"`. `current-user` again shows `admin@example.com`.
- **Issue invitation with verification code.** Navigate to invitations and create a coded invite. Run `$CTL browser goto /admin/invitations`, `$CTL browser fill --testid invite-email --value "member@example.com"`, `$CTL browser check --testid with-code`, `$CTL browser click --testid issue-invite`, and `$CTL browser wait --testid disclosure`. Capture `$CTL browser value --testid issued-url` and `$CTL browser text --testid issued-code` (a 6-digit code).
- **Register invitee in a second browser session.** Create a separate session with its own virtual authenticator, verify wrong code is rejected, then register with the real code. Run `$CTL browser new-session --name member`, `$CTL browser goto "$MEMBER_URL" --session member`, `$CTL browser fill --testid name --value "Member Mia" --session member`, `$CTL browser fill --testid verification-code --value "000000" --session member`, `$CTL browser click --testid register --session member`, and `$CTL browser wait --testid error --session member`. Then run `$CTL browser fill --testid verification-code --value "$MEMBER_CODE" --session member`, `$CTL browser click --testid register --session member`, and `$CTL browser wait-url --pattern "/projects$" --session member`.
- **Verify DB and audit trail.** Check persisted users, passkeys, and audit events. Run `$CTL db --sql "SELECT email, system_role, status FROM users ORDER BY id" --save auth/users-db.json` and `$CTL db --sql "SELECT action FROM audit_logs ORDER BY id" --save auth/audit-db.json`. Rows include `admin@example.com` (`admin`, `active`), `member@example.com` (`member`, `active`), `passkey.login`, and `invitation.issued`.
- **Proof.** Capture ARIA snapshot and screenshot of `/admin/users` as `admin`. Run `$CTL browser goto /admin/users`, `$CTL browser wait --testid users`, `$CTL browser snapshot --aria --path auth/users.aria.txt`, and `$CTL browser screenshot --path auth/users.png`. Both artifacts show `Admin Ada` and `Member Mia` as active users.

## Gotchas

- WebAuthn ceremonies fail on `127.0.0.1`; always use `http://localhost:<port>` (`control-atlas.mjs launch` configures this automatically).
- The invitation URL and 6-digit verification code are disclosed only once; reloading `/admin/invitations` clears the disclosure banner and only SHA-256 hashes are stored in `invitations`.
- Adding a second passkey on the same session requires `$CTL browser reset-authenticator` first, because the virtual authenticator refuses to re-register an excluded credential ID on the same device.
- Passkey login/register endpoints are throttled per minute (`passkey-login`: 20/min, `passkey-register`: 10/min); avoid tight retry loops.
