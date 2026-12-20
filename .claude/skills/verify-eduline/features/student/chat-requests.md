# Chat requests and shared checklists

An advisor sends a material or form request from a student card. Both chat threads show the linked student's current checklist. Student submissions and staff reviews update the progress on the record.

## Sub-features

- `chat-actions` opens and closes the conversation from the record header and sends both cards.
- `chat-materials` opens the document box, uploads a file and confirms staff verification.
- `chat-forms` submits, returns, corrects and approves a form.
- `chat-isolation` checks that a reply stays in the right conversation after a reload.

## How to get to it (user POV)

Open a student in the staff dashboard. Check Материал and Элсэлтийн мэдээлэл before selecting Чат нээх. Send Материал бөглөх and Форм бөглөх. Open Зөвлөх on the student phone and tap each request. Use Чат хаах to return to the record for review.

## Driving it with eduline-verify and Chrome

Preconditions: `$V up --admin` and `$V doctor` succeed. File uploads need S3. Use separate staff and student browser sessions. Use the demo seed log to identify the linked deal for each student.

1. Sign in as `dashboard@example.com` at `/admin/` and `test.higher@example.com` at `/login`. Use the student school picker to select schools before the upload test. Open the staff record at `/admin/r/2/<deal>`.
2. **chat-actions** Capture the closed card. Open chat and send each action once. Check that both appear live on `/chat` without showing raw links. Compare the two GET responses below, including row IDs and totals.
3. **chat-materials** Open the material card. Follow the [document box](document-box.md) upload steps for one missing required document. Confirm the total stays fixed and the numerator increases once. Close staff chat, open Материал and click Батлах on the test file. Refresh the student box and check Хүлээн авсан. Verification must not double-count the upload.
4. **chat-forms** Open the form card, choose Хэлний мэдээлэл, choose a level, review and submit. Open Элсэлтийн мэдээлэл on the staff record and request a correction with a reason. Verify the submitted count drops by one. Resubmit a different level, approve it as staff, and confirm the student's answer is locked.
5. **chat-isolation** Reply from the student app, reload the staff record, reopen chat and verify the reply. Open a different linked record and confirm the reply is absent.
6. Repeat the GETs after each change. Save demo screenshots of the initial card, each chat, the uploaded line, form list and review screen locally in `$($V evidence)`. Keep them out of git.

```sh
$V api GET /v1/checklists --as test.higher@example.com --save chat-actions-student
$V api GET "/admin/v1/crm/record/2/$deal/checklists" --staff dashboard@example.com --save chat-actions-staff
```

## Gotchas

- Use the linked demo deals for D4 (`test.language@example.com`) and training (`test.academy@example.com`). Training can have zero required documents. Check its empty state.
- D2 Korea needs a separate linked demo student applying from Korea. The default step picker alone does not guarantee that link. Record a skipped pairing if unavailable.
- Unlinked records show dashes. Optional, future and historical uploads do not count as current requirements.
- Use a fresh run to repeat an approval. Browser evidence covers Expo web. Test native file picking on a development client separately.
