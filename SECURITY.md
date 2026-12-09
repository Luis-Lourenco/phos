# Security

Phos holds people's private photos and videos, so security reports are welcome and taken seriously.

## Reporting a problem

Please **don't open a public issue** for a security problem. Use GitHub's private reporting instead: the repository's **Security** tab → **Report a vulnerability**. Include the version (`/healthz`), what an attacker could do, and how to reproduce it.

You'll get an answer as soon as possible; fixes are released on `main` and noted in the changelog.

## Running Phos safely

- Change the example passwords in `.env` (`USERS`, `POSTGRES_PASSWORD`) and set a long random `API_KEY`, or leave it empty to turn key access off.
- Put Phos behind HTTPS (for example Nginx Proxy Manager or Caddy) before opening it to the internet, and set `COOKIE_SECURE=true`.
- Give family members their own users with only their libraries. The privacy PIN protects an unlocked phone, not the server.
- Keep the PostgreSQL port private; the Compose file doesn't publish it.
- `MEDIA_ROOTS` limits which folders the library manager can open. Mount media read-only if you don't use the Bin or the Tools.
