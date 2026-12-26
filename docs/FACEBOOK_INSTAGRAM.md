# Facebook and Instagram chats in the dashboard

People who write to **Eduline Seoul** or **Eduline LLC** on Facebook, or to the Instagram account linked to the page,
show up on **Харилцагч**. The customer centre answers there and hands the person to a consultant with the whole chat.

Until the steps below are done nothing changes: the feature is off and hidden.

Written from Meta's own pages as they were on 26 December 2026 (list at the end). Meta renames its buttons often: if one
is missing, look for the closest name.

## Try it first, without Facebook

On your own computer (`docker compose up`, the demo portal):

1. Sign in as `dashboard@example.com` and open **Харилцагч**.
2. Press **Туршилтын чат ирүүлэх**, then **Илгээх**. A made-up person appears in the list.
3. Press **Би авъя**, answer them, and write as them in the last line of the window.
4. Press **Зөвлөгөө авна**, choose a consultant (Минжи Ж. on the Seoul list) and hand over.
5. Sign in as that consultant (`d2kr@example.com`, `demo1234`): the chat is on their home page and in the chat bubble,
   under **Пэйж**.

Nothing leaves your computer. The live server refuses this button.

## What you need before you start

- Your own Facebook account must be an admin of both pages.
- Each Instagram account must be a **Professional** account and linked to its page.
- In the Instagram app: **Settings → Messages and story replies → Message controls → Connected tools → Allow access to
  messages**: on.
- Company papers for Meta's business verification (registration certificate, address, phone).
- An icon (512 to 1024 pixels, square) and the privacy page: `https://app.eduline.mn/privacy.html`.
- Someone who can change settings on the server (step 2).

## 1. Create the Meta app

1. Open <https://developers.facebook.com/apps> and press **Create app**.
2. Choose the use case **Engage with customers on Messenger from Meta**. For Instagram, add the use case for Instagram
   messages too.
3. Choose Eduline's business portfolio.
4. In **App settings → Basic**: add the icon, the category, and the privacy page's address. Under **User data deletion**
   choose *Data deletion instructions URL* and give the page that says how to ask for deletion (see “Deleting” below).
5. On the same page, copy the **App ID** and **App secret**. Don't send the secret in a chat or an e-mail.

## 2. Put four values on the server

In the server's env file (`deploy/prod/env.example` has the names), then restart:

| Name | What |
|---|---|
| `META_APP_ID` | App ID |
| `META_APP_SECRET` | App secret |
| `META_VERIFY_TOKEN` | A long word you make up (`openssl rand -hex 24`) |
| `META_GRAPH_VERSION` | Leave `v26.0`. Raise it before Meta ends that version |

`CRM_TOKEN_KEY` must be there already: the pages' keys are locked with it. After the restart **Тохиргоо → Facebook,
Instagram** appears for admins.

## 3. Tell Meta where to send messages

1. In the dashboard, **Тохиргоо → Facebook, Instagram**, copy **Callback URL**. It ends with `/webhooks/meta`.
2. In Meta: **Messenger API Setup → Configure webhooks**. Paste the address, type the same `META_VERIFY_TOKEN`, press
   **Verify and save**.
3. Turn on these fields: `messages`, `message_echoes`, `messaging_postbacks`, `standby`. Do the same for Instagram
   (`messages`, `messaging_postbacks`, `standby`).

## 4. Connect the two pages

For each page:

1. In Meta: **Messenger API Setup → Generate access tokens → Connect**. Choose the page and its Instagram account and
   allow everything it asks. Press **Generate** and copy the key.
2. In the dashboard: **Хуудас холбох**. Paste the key and choose the list: *Eduline Seoul* → **Сөүл**, *Eduline LLC* →
   **Монгол**. Mongolia's list hands people to D2 Mongolia, D4 and the academy.
3. Leave **Чат хаанаас орж ирэх вэ?** on **Bitrix24-өөс** for now.
4. Under **Bitrix24 дахь ижил суваг**, tick the channel that brings the same page's chats today.

The key is locked before it is stored. Nobody can see it again, admins included.

## 5. Get Meta's approval

Until Meta approves the app, only people with a role in it can write and be answered. Real customers need all of this:

1. **Business verification** in Meta Business settings.
2. **App Review** with advanced access for:
   - `pages_messaging`: answer on Facebook;
   - `pages_manage_metadata`: get the messages;
   - `instagram_basic`, `instagram_manage_messages`: Instagram (Meta also asks for `business_management`);
   - **Business Asset User Profile Access**: people's names. Without it they show as «Нэргүй»;
   - **Human Agent**: answer within 7 days instead of 24 hours. Optional, and worth asking for.
3. For each one Meta wants a short text and a screen recording: a person writes to the page, the message appears in the
   dashboard, staff answer, the answer appears on the phone.
4. Press **Publish**. Instagram sends nothing before this.

Meta decides how long this takes, and may send it back with questions.

## 6. Switch over, one page at a time

1. Write to the page from a personal account that has a role in the app. In Settings, **Сүүлийн зурвас** must show
   today. If not, press **Холболтыг шалгах** and check step 3.
2. Set **Чат хаанаас орж ирэх вэ?** to **Хуудаснаас шууд**. New messages now arrive in the dashboard, and new Bitrix24
   deals of the ticked channels stop showing in the list, so nobody is there twice.
3. In Bitrix24: **Contact Center**, open the Facebook and Instagram Direct channels of that page, and disconnect them
   from the page. Otherwise Bitrix24's automatic replies also go out, and it goes on making deals nobody works.
   Leave the Facebook *comments* channel on: comments still come through Bitrix24.
4. If Bitrix24 stays connected, open the page's **Settings → Conversation Routing** on Facebook and make this app the
   default one. Without a default app both get every message; another app that holds a chat can block our answers.
5. When Human Agent is approved, tick **7 хоногийн дотор хариулах**. Not before: Meta would refuse the late answers.

Chats from before the switch are not copied. Finish them in Bitrix24.

**To go back,** choose **Bitrix24-өөс** again and connect the page in Bitrix24. The chats stay readable.

## How it works for staff

- **Time limit.** A page may answer for 24 hours after the person's last message (7 days with Human Agent). The window
  shows the time left. After that, call them or wait until they write again. This is Meta's rule.
- **Who reads a chat.** Before the hand-over: the customer centre of that side and the managers. After it: the
  consultant, their team's manager and the managers. The consultant goes on answering their own students. The customer
  centre no longer sees the chat, until the student's programmes have ended without success and they write again.
- **Already a student.** When a phone number in the chat belongs to someone, the window says who their consultant is. A
  person decides; nothing is joined by itself.
- **Files.** We take pictures, PDF, voice, video, Word and Excel up to 25 MB, and send JPG, PNG, GIF and PDF up to 10 MB
  (8 MB for a picture on Instagram).
- **Not shown:** comments on posts, reactions, "seen" marks, edits of a message, stickers and stories (it says that
  something was sent).

## When something is wrong

| In Settings | What to do |
|---|---|
| **Түлхүүр хүчингүй болсон** | Someone changed a password or left the page's admins. Do step 4.1 again and press **Шинэ түлхүүр оруулах**. While it is broken, Bitrix24's deals of that page show in the list again |
| **Удаан чимээгүй** | No message for 7 days. Write to the page yourself. If nothing arrives, do step 3 again: Meta switches the address off when our server didn't answer for an hour |
| **Асуудалтай** | Meta's own words are shown there |

## Deleting

- **One person asks:** an admin opens the chat and presses **Чатыг устгах**. Messages and files go for good. The
  student's card and the copy on Facebook stay.
- **By age:** **Тохиргоо → Дүрэм → Хувийн мэдээлэл**, *Facebook, Instagram чатыг хэдэн сар хадгалах вэ*. It is 0 (keep) until you
  choose a number.
- **Meta's rule:** the app needs an address that says how to ask for deletion. An automatic callback is optional, and
  Meta's number in it can't be matched to a chat, so we don't have one.
- **Still to do by the owner:** the privacy page doesn't mention chats from Facebook and Instagram yet, nor how to ask
  for them to be deleted. Meta reads that page in the review.

## What Meta's pages leave open

Check these with the real app before relying on them:

- whether files may be sent after 24 hours with Human Agent;
- whether Instagram accepts `messaging_type` with a reply sent through the page;
- what an edited message looks like (we keep the first text);
- the exact form of `standby` events (we read them like ordinary messages);
- whether `instagram_business_account` is given for a key made in Messenger API Setup. If a connected page shows no
  Instagram name in Settings, its Instagram messages don't arrive: tell the developer.

Pages read, all under `developers.facebook.com/docs`: Messenger Platform (webhooks, `messages`, `message_echoes`,
`standby`, Send API, message tags, user profile, conversation routing, error codes, app review), Instagram messaging
through the Messenger Platform, Graph API (webhooks, `subscribed_apps`, `debug_token`, access tokens, securing requests),
and App Dashboard (basic settings, data deletion).

For developers: `backend/internal/modules/social` (`fakemeta` is the made-up Meta that tests and the demo use) and
`backend/internal/modules/crm/customers_social.go`.
