# Accessibility

CampusFlow aims to meet WCAG 2.1 level AA, the standard behind US ADA Title II
rules, Section 508 and most university procurement requirements.

## What is checked automatically

`apps/web/e2e/a11y.spec.ts` runs [axe-core](https://github.com/dequelabs/axe-core)
against the running application on every pull request (the "Accessibility"
job in CI). It signs in as a super admin and checks, against the WCAG 2.0 and
2.1 A and AA rules:

- every page in the navigation, the sign-in page (with and without
  validation errors) and the not-found page;
- detail pages for a room, a timetable and a generation job;
- the import page showing row errors, and the account page showing a
  calendar link;
- each of these at desktop width and at 320 CSS pixels wide (WCAG 1.4.10
  reflow).

Run it yourself against any running stack:

```bash
cd apps/web
CAMPUSFLOW_E2E_URL=https://localhost \
CAMPUSFLOW_E2E_EMAIL=admin@example.com \
CAMPUSFLOW_E2E_PASSWORD="$(cat ../../secrets/bootstrap_admin_password)" \
npm run test:a11y
```

## What automated checks cannot tell you

Automated tools find roughly a third to a half of WCAG failures. Before
publishing a VPAT / Accessibility Conformance Report, have a person test:

- **Keyboard only**: every action reachable and operable with Tab, Shift+Tab,
  Enter, Space and arrow keys; focus always visible; no traps in dialogs or
  the mobile menu.
- **Screen readers**: NVDA with Firefox or Chrome on Windows, VoiceOver with
  Safari on macOS and iOS, TalkBack on Android. In particular: the timetable
  grid, form errors, toasts and the import results (announced through a
  live region).
- **Zoom and text spacing**: 200% browser zoom and the WCAG 1.4.12 text
  spacing settings.
- **Voice control**: Dragon or Voice Control can activate controls by their
  visible names (WCAG 2.5.3).
- **Content**: link text, headings and error messages make sense out of
  context.

## Known decisions

- Generated timetables are also available as CSV downloads and calendar
  feeds, so people can use their own accessible tools to read them.
- Colour is never the only signal: status badges carry text.
