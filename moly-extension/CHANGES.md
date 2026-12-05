# Extension changes

## 0.1.4 (prepared 2026-12-05, not yet submitted)

- **People across conversations:** a person you name is known again in a new conversation with their role, traits, facts and the matters you worked on with them (their facts and earlier matters are shown to the model only for people your message names, in any form of the name).
- **People screen** (people icon beside History and Pending insights): view, correct and delete what Moly knows about each person; "Forget this person" removes them and what was learned.
- **Same name, different person:** Moly asks which one is meant, remembers the answer, and takes a correction; two people with one name are two contacts.
- A new person is saved when the name is written in another form of the word (the save check accepts any form); notes about a person are written to read naturally to you ("you", not "the user"), in your language.
- Manual: a People section.

## 0.1.3 (prepared 2026-11-19, not yet submitted)

- **Phone: the engine stops within seconds of the app being closed** (Back, or a swipe from the recent list), once no reply is being written; before, it stayed up to about four minutes. Home keeps the three minutes.
- **Computer: the background app stops about ten seconds after the last browser is gone** (was thirty), and never while a reply is still being written.
- **OpenAI: replies use the small "mini" model, not the flagship** (faster, far cheaper on your own key); the flagship is used only if the key has no mini. The log says which model each part got and how it was chosen (names only).
- **Crash visibility (phone):** "Report a problem" now shows the last crash of the engine (kind, functions and files only), an engine exit nobody asked for is marked, and a crash of the app itself leaves one line (the error class and where, never its message). Google Play still receives app crashes as before.
- **Sponsor card:** the new card layouts (credit row, logo, text; changeable from `site/cards.json`) reach the phone app with this version.
- **Manual and listing:** say plainly that Moly answers in the language you write in while its buttons and settings are English only for now.


## 0.1.2 (prepared 2026-10-31, not yet submitted)

- **Sign-in on a computer.** Moly always asks who is using it: the first start makes a profile (name and password, recovery code shown once), later starts ask for the password; sessions live in the browser's session area, shared by the side panel and Settings and emptied when the browser closes. Settings: make another profile, change password, sign out. The phone keeps its single profile.
- **Install and update button.** "Download latest version" downloads the installer of the newest release (Windows setup, Linux .deb, Mac .pkg) and opens it, with the new OPTIONAL permissions `downloads` and `downloads.open` asked for at the button press; without them an ordinary download link is used. Settings, "Moly app": installed version and "Update to x".
- **The app removed while Moly is open** turns the screen into the install screen by itself; every failure screen offers "Reinstall the Moly app".
- **Removal help.** Settings, "Remove Moly", and a page (`site/uninstall.html`) that the browser opens when the extension is removed (`runtime.setUninstallURL`, no permission).
- **Card messages from the website.** The "Sponsored" card text comes from `site/cards.json` (fetched at most once a day, cached, validated, built-in card as fallback; on the phone too).
- **Unified card, changeable from GitHub (2026-11-08).** The same card as Socrates: "Sponsored", "Created by" and the Hermes logo, then Sponsor, GitHub (the founder's profile) and Hermes; the Socrates button is gone. `site/cards.json` now describes the card as data: three layouts (`credit-row`, `logo-center`, `logo-text`), the built-in Hermes mark or a small PNG inside the file (at most 24 KB and 1200 x 400, checked by its header; no SVG), up to four https buttons, optional from and until days. Format and limits: `docs/CARD_FORMAT.md`. The label, Hide and link opening are drawn by the app, never by the file. Installed versions already show the unified card in their old layout (the file also holds an entry of the old format, pushed 2026-11-08, commit 53d364f); the new layouts need this version.
- **Before submitting 0.1.2 (card):** the listing should say a sponsor card may appear (Chrome Web Store: no remote code, the file is data only); the phone build keeps its F-Droid `Ads` anti-feature.
- Cleanups: no message text in the browser console, unused code and tables removed.
- **Before submitting:** build the zips (`npm run build`, `npm run build:firefox`, and the source zip for Mozilla: `git archive` of `moly-extension`); the Chrome privacy tab and reviewer notes need the sentences in `docs/STORE_LISTING.md` ("Added for 0.1.2"); store release note: "Sign-in with a password on your computer, an install and update button, and the card message can be updated without a new version."

## 0.1.1 (submitted 2026-10-25)

- One install button, "Download latest version": Windows gets the newest installer, Linux and Mac a one-line command with Copy; the screen continues by itself when the app is ready.
- Instructions and a button for getting a Claude or OpenAI API key.
- Privacy: the one request to api.github.com (newest installer file name, Windows only, on button press) is disclosed.

## Notes for the next desktop release (no version bump now)

- `installer/unix/install.sh` (inside the Linux and Mac packages) now explains a root-owned install folder (left by the old `moly-install-linux.sh` run with sudo) and prints the `sudo chown` fix, instead of failing with `cp: Permission denied`. Commit `6fb1eea`. It reaches users only with the next desktop release. The one-line installer (`site/install.sh`) already has the same check and is live.
