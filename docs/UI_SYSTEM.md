# ANDIAMO visual system

The customer, driver, admin and partner products share [semantic tokens](../shared-ui/src/tokens.css) and [React controls](../shared-ui/src/components.tsx). Inter is the interface and display family. Use a compact bold heading, sentence case, tabular amounts, and a single dominant action at each step. Keep demo labels visible for simulated travel and payments.

| Purpose | Light | Dark |
|---|---|---|
| Action and foreground on action | #101010 and #FFFFFF | #FAFAFA and #101010 |
| Page and surface | #F7F7F7 and #FFFFFF | #090909 and #171717 |
| Text and secondary text | #111111 and #545454 | #FAFAFA and #BDBDBD |
| Field and divider | #EFEFEF and #DEDEDE | #303030 and #393939 |
| Positive status | #0F3D2E | #B1D5C6 |
| Destructive action | #BF1818 with white | #BF1818 with white |

Use neutral controls and explicit labels for selection. Reserve red for safety, errors and destructive actions. Status badges use words. Preserve attribution on maps. The local basemap adapts to the theme while pickup and destination use a circle and a square with letter labels. When Google is unavailable, estimates remain labeled as simulated.

## Patterns

- The public page pairs a monochrome campaign image with direct links to service routes. Authentication preserves the chosen destination. Signed-in home shows destination search, seven service shortcuts and a wallet strip.
- On desktop, ride choices sit beside the map. On phones, the map precedes the booking form. A quote moves focus to the fare choices. The driver screen prioritizes availability, location and active work.
- Restaurant choices scroll horizontally on phones and vertically on larger screens. Flight dates and operational tables scroll within their containers. Keyboard users can focus scroll regions.
- Primary controls have a 44 pixel minimum target. Use arrow keys, Home and End within tabs. Dialogs use the native modal focus model. Escape dismisses a dialog. The landing page respects reduced motion.
- The original AI-generated campaign visual is stored in web-customer/public/motion.png. The interface uses Lucide line icons. No third-party brand imagery is included in the campaign.
