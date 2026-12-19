# Meetings and the staff calendar

A student books a 30-minute meeting with their consultant at `/meetings` (`Зөвлөхтэй уулзах`): pick a day, then a
free time, then `Цаг захиалах`. Free times come from the consultant's working hours (weekdays 09:00–17:00
Ulaanbaatar time unless they changed a date), minus their meetings and busy times, for the next two weeks. The
consultant sees the meeting in the dashboard's calendar (`/admin/calendar`, `Хуваарь`) as `Уулзалт: <student>`. They
can move or cancel it, and the student gets a notification. A student has one upcoming meeting at a time.

## Sub-features

- `meet-slots` `GET /v1/meetings/slots` gives the consultant and free slot starts. `consultant:null` and no slots without a consultant.
- `meet-book` booking a free slot gives 201. A second booking → 409 `meeting_exists`, and someone else's taken time → 409 `slot_taken`.
- `meet-screen` `/meetings` shows the day chips and times, and after booking `Таны уулзалт` with `Цуцлах`.
- `meet-staff-view` the meeting shows in the consultant's `/admin/v1/calendar/events` and on `/admin/calendar`.
- `meet-staff-move` staff `PATCH` moves it, and the student gets the notification `Уулзалт шинэчлэгдлээ`.
- `meet-cancel` the student's `DELETE` gives 204, a second one 404, and the meeting leaves the staff calendar.
- `cal-busy` staff add a busy time; one over a meeting → 409 `overlap`.
- `cal-hours` staff read and change their working hours (`/admin/v1/calendar/hours`).

## How to get to it (user POV)

- Student: `/meetings` (also from a notification, whose `data.route` is `/meetings`). Day chips are named
  `<weekday>, <month>-р сарын <day>`, times are buttons such as `03:00`, shown in the phone's time zone
  (`Таны утасны цаг (GMT+1)`). The bottom bar shows the chosen time and `Цаг захиалах`.
- After booking: `Таны уулзалт`, the time, the consultant, `Байршлыг зөвлөх тань мэдэгдэнэ`, `Зөвлөхөд бичих` and `Цуцлах`.
- Staff: the sidebar `Хуваарь`, or `/admin/calendar` (heading `Ойрын хуваарь`). Views `Жагсаалт`, `Сар`, `7 хоног`,
  `3 хоног`; `Previous Week` / `Next Week` move the week. Times are Ulaanbaatar time.

## Driving it with eduline-verify and Chrome

Preconditions:

- `$V up --admin`. The demo seed makes `dashboard@example.com` the consultant of `test.higher@`, `test.language@` and
  `test.academy@` (through their chat). The step accounts (`test.<slug>.<N>@`) have no consultant.
- `test.higher@` has no meeting: `GET /v1/meetings` → `{"meetings":[]}`. Times below are on the next weekday; take
  them from `GET /v1/meetings/slots` rather than copying these.

- **Slots.** `$V api GET /v1/meetings/slots --as test.higher@example.com` → `consultant.id` set, `slotMinutes:30`, slots every 30 min from 01:00Z (09:00 Ulaanbaatar).
- **Book (API).** `$V api POST /v1/meetings '{"startsAt":"<slot>","note":"test visa question"}' --as test.higher@example.com --save meet-book` → 201 with `id`. Again with another slot → 409 `meeting_exists`. The same slot as `test.language@` → 409 `slot_taken`.
- **Book (screen).** Instead of the API booking: sign in as `test.higher@` with the e-mail form, open `/meetings`, click a time, then `Цаг захиалах` (bottom right). The page shows `Таны уулзалт` and `Цуцлах`. Save `meetings-booked.jpg`.
- **Staff view.** `$V api GET '/admin/v1/calendar/events?from=<day>T00:00:00Z&to=<day+2>T00:00:00Z' --staff dashboard@example.com --save cal-staff` → one event, `kind:"meeting"`, `student.name:"test Анужин"`. On screen: sign in at `/admin/` as `dashboard@`, open `/admin/calendar`, press `Алгасах` on the tour, then `Next Week` if needed. The week shows `10:00–10:30 Уулзалт: test Анужин` for a 02:00Z slot. Save `staff-calendar-meeting.jpg`.
- **Overlap.** `$V api POST /admin/v1/calendar/events '{"kind":"busy","title":"test busy","startsAt":"<slot>","endsAt":"<slot+1h>"}' --staff dashboard@example.com` → 409 `overlap`.
- **Staff moves it.** `$V api PATCH /admin/v1/calendar/events/<id> '{"startsAt":"<new>","endsAt":"<new+30m>"}' --staff dashboard@example.com --save cal-move` → 200 with the new time. `GET /v1/meetings --as test.higher@` shows it, and `GET /v1/notifications` has `Уулзалт шинэчлэгдлээ` with the body `<MM/DD HH:MM>` (Ulaanbaatar time) and `data.route:"/meetings"`.
- **Cancel.** `$V api DELETE /v1/meetings/<id> --as test.higher@example.com --save meet-cancel` → 204, then again → 404. The staff `GET` → `{"events":[]}`.
- **Proof.** The `.http.txt` files and both screenshots.

## Gotchas

- The consultant is the owner of the student's deal in the CRM copy, else the chat's consultant. `eduline-verify` has no CRM copy (`CRM_MIRROR` is unset), so only the seeded chats give one. In demo mode no dashboard action assigns one: a consultant opening a chat gets 404, and an admin's chat is left with no consultant.
- `dashboard@` has no display name, so the app shows `Таны зөвлөх` and the initial `З`, and the API's `consultant.name` is `""`.
- The dashboard's calendar also shows the demo portal's dates (interviews, payments, flights: hundreds a week, under `Өдөржин`). The meeting is in the timed grid below; find it with `find` (`Уулзалт: test Анужин`) and `scroll_to`.
- `--staff` signs in with the dashboard's cookie and sends `X-Requested-With: eduline-admin`, which every cookie write needs (else 403 `bad_origin`). Student tokens on `/admin/v1` → 403.
- Weekends have no hours (`endMin:0`), so a Saturday or Sunday has no slots.
