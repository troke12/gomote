# GoMote design tokens

Source of truth for the dark UI: colours, type, spacing, radii, motion.
The Android app and the HTML mockups should consume these values — no ad-hoc
hex codes in screens.

```
design/
  tokens.json        ← edit this
  tokens.css         ← generated, for the mockups / web preview
  build_tokens.py    ← generator (stdlib only)
  README.md          ← rules + Compose mapping
```

Regenerate after editing:

```bash
python3 design/build_tokens.py   # writes design/tokens.css
```

## Naming

- **primitive** (`color.primitive.green-400`) — raw palette. Never referenced
  from UI code.
- **semantic** (`color.accent.success`, `color.text.secondary`) — what screens
  use. One meaning, one token.
- `space.*` is a 4-based scale, `radius.*` grows with surface size,
  `size.*` holds fixed component dimensions.

## Colour mapping (Compose)

Material 3 does not have semantic slots for success/warning/AI, so keep the M3
scheme for the basics and add a small extension for the rest:

| Token | Compose |
|---|---|
| `color.bg.canvas` | `colorScheme.background` |
| `color.bg.surface` | `colorScheme.surface` |
| `color.bg.raised` | `colorScheme.surfaceVariant` |
| `color.bg.sunken` | `colorScheme.surfaceContainerLowest` |
| `color.text.primary` | `colorScheme.onBackground` / `onSurface` |
| `color.text.secondary` | `colorScheme.onSurfaceVariant` |
| `color.text.on-accent` | `colorScheme.onPrimary` |
| `color.border.default` | `colorScheme.outlineVariant` |
| `color.accent.info` | `colorScheme.primary` (links/paths) |
| `color.accent.success` | `LocalGomoteColors.success` |
| `color.accent.warning` | `LocalGomoteColors.warning` |
| `color.accent.danger` | `LocalGomoteColors.danger` / `colorScheme.error` |
| `color.accent.ai` | `LocalGomoteColors.ai` (Claude prompt marker) |

```kotlin
@Immutable
data class GomoteColors(
    val success: Color,
    val warning: Color,
    val danger: Color,
    val ai: Color,
    val successContainer: Color,
    val successBorder: Color,
    val warningContainer: Color,
    val warningBorder: Color,
    val dangerContainer: Color,
    val dangerBorder: Color,
)
```

Terminal colours (`color.terminal.*`) are used **only** inside the terminal
surface and its key row; never in the app chrome.

## Type scale

| Token | Size / weight / line | Use |
|---|---|---|
| `type.display` | 46 / 250 / 1.0 | lock-screen clock (mockup only) |
| `type.headline` | 23 / 650 / 1.15 | screen title (`GoMote`, device) |
| `type.title` | 19 / 600 / 1.2 | back-stack screen titles |
| `type.subtitle` | 16 / 600 / 1.3 | device name, session title |
| `type.body-strong` | 14.5 / 600 / 1.4 | session titles |
| `type.body` | 13.5 / 400 / 1.55 | paragraphs, notification body |
| `type.meta` | 11.5 / 400 / 1.5 | counts, timestamps |
| `type.label` | 11 / 650 / 1.2 / 0.08em, uppercase | section headers |
| `type.mono` | 11.5 / 400 / 1.62 | terminal, ids, commands |

Compose: `Typography(headlineMedium = 23/650, titleLarge = 19/600,
titleMedium = 16/600, bodyMedium = 13.5/400, labelSmall = 11/650)`;
monospace text uses `FontFamily.Monospace` + `type.mono` metrics.

## Shapes, spacing, motion

- Shapes: `small = 8dp`, `medium = 12dp`, `large = 16dp`, `extraLarge = 20dp`;
  pills use `CircleShape`.
- Spacing: use only `space.*` (2/4/6/8/10/12/14/16/20/22/24/28/32/40).
  Screen padding 16, list gap 10–14, section gap 20–24.
- Fixed sizes: touch target **44dp minimum**, icon button 36, terminal key 34,
  app bar 56.
- Motion: `fast = 120ms` (press/ripple), `base = 180ms` (screen/expand),
  `slow = 280ms` (sheet), easing `standard = cubic-bezier(0.2, 0, 0, 1)`.

## Accessibility rules

Measured on `bg.canvas`:

| Pair | Ratio | Rule |
|---|---|---|
| primary | 16.4:1 | any size |
| secondary | 6.6:1 | any size |
| tertiary | 3.4:1 | **decorative only** — chevrons, separators, disabled; never essential text |
| success / warning / danger | 12.6 / 10.4 / 7.7 | any size |
| info | 9.9:1 | any size |

- State is never colour-only: `running` also has a dot, `waiting` also has text.
- Icon-only buttons need `contentDescription`.
- Terminal font size starts at 11.5sp but the user-facing setting is 12/13/15sp;
  respect system font scale for app chrome, not for the terminal grid.
- Notification actions are text buttons (Allow/Deny/Reply), never icon-only.

## Component conventions

| Component | Spec |
|---|---|
| Device / folder row | 64dp min height, 36dp icon tile, 12dp radius, chevron in `text.tertiary` |
| Session card | 16dp radius, 1dp border, `running` gets `state.success-border` + tint, title 2 lines max |
| Badge | 999dp radius, 4×8dp padding, `label` type, uppercase |
| Primary button | 46dp, `lg` radius, success fill + `text.on-accent` |
| Terminal key | 34dp, `sm` radius, `terminal.key` fill, `terminal.key-border`; destructive keys (`ctrl c`) use success text |
| Notification | 20dp radius, urgent variant gets `state.warning-border`; command block left-bordered `accent.warning` |

## Do / don't

- ✅ New colour → add a semantic token, then regenerate.
- ✅ Use `text.secondary` for meta; `text.tertiary` only for non-essential marks.
- ❌ Don't use `accent.success` as a background; use `state.success-bg`.
- ❌ Don't hardcode `#7ee787` in a composable or a mockup.
- ❌ Don't add a second accent for "branding"; the palette is the terminal.
