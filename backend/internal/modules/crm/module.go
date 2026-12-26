package crm

// Module serves the staff dashboard's Bitrix24 side under /admin/v1/crm (it used to be the Cloudflare
// Worker in apps/admin/worker). Student information stays in Bitrix24: these routes read it live, show each
// person only what their teams and role allow (perms.go), and keep the dashboard's own data (saved views,
// the change log) in Postgres. The JSON shapes are the Worker's, so the web app moves over unchanged.

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Module struct {
	d      *deps.Deps
	portal *portalCache
	cache  *ttlCache
	lists  *listCache
	chat   Chat
	notify Notifier
	docs   DocumentBoxes
	copy   Bitrix
	people *peopleIndex // the names the search goes through (find_students.go)
}

// Bitrix is how pages reach the CRM: bitrix.Client's calls, answered from our own copy where it can be
// (internal/crmsync). A read that decides a change (ownItem, studentItems) is answered from the copy too wherever it
// holds the record, with every change saved here on it; only where the copy is off or stale does it go to m.d.Bitrix,
// straight to Bitrix24. Changes go through here as well, so the copy knows about them.
type Bitrix interface {
	Call(ctx context.Context, method string, params, out any) error
	CallFull(ctx context.Context, method string, params any) (bitrix.Response, error)
	CallAs(ctx context.Context, token, method string, params, out any) error
	Batch(ctx context.Context, cmds map[string]bitrix.Cmd) (bitrix.BatchResult, error)
	// Copied reports whether all these pipelines (entity type, category) are answered from the copy now.
	Copied(ctx context.Context, pipes [][2]int) bool
	// FindContacts finds people in our copy by the words of their name (in any order) or by part of a phone number, at
	// most limit of them. ok is false when the copy can't answer.
	FindContacts(ctx context.Context, words, phones []string, limit int) (ids []int64, ok bool, err error)
	// RefreshReference makes the copy read stages, fields, staff and lists again.
	RefreshReference(ctx context.Context) error
	// SavesFirst reports whether a change to this record is saved in our database first (CRM_SAVE_FIRST); Save does it,
	// Resend sends a refused one again, and Settle sends what waits before an action that reads Bitrix24 itself.
	SavesFirst(ctx context.Context, et int, id int64, stage bool) bool
	// Holds reports whether a change to this entity type can be saved in our copy first at all.
	Holds(ctx context.Context, et int) bool
	// Live asks Bitrix24 itself, never the copy, with our own record numbers (CRM_OWN_IDS) translated both ways.
	Live(ctx context.Context, method string, params any) (bitrix.Response, error)
	// BitrixID: Bitrix24's number for a record (the same number unless our app made it), 0 until Bitrix24 has made it.
	BitrixID(ctx context.Context, et int, id int64) int64
	Save(ctx context.Context, changes []Unsent, log func(pgx.Tx) error) (saved bool, err error)
	// Create makes a new record here first with our own number (a registration form's contact and deal); find is
	// how a retry recognises one an earlier try made in Bitrix24.
	Create(ctx context.Context, et int, fields, find map[string]any, c Unsent, log func(tx pgx.Tx, id int64) error) (int64, error)
	Resend(ctx context.Context, changeID int64) error
	Settle(ctx context.Context, et int, id int64) error
	// Pull reads a student from Bitrix24 into the copy now (the card's "Refresh from Bitrix24"); SyncedAt says when
	// the copy last read this record (nil: not in the copy).
	Pull(ctx context.Context, et int, id int64) error
	SyncedAt(ctx context.Context, et int, id int64) *time.Time
}

// DocumentBoxes builds a student's document box as the app shows it (documents.Module.Box, through an adapter
// in server.go: documents imports this package for the portal snapshot). The box is passed on as JSON.
type DocumentBoxes interface {
	Checklist(ctx context.Context, studentID string) (Checklist, error)
	Box(ctx context.Context, studentID string, cumulative bool) (any, error)
	OpenLine(ctx context.Context, studentID, requirement string) (label string, err error)
}

// New builds the module. chat (the app chat, so consultants answer from the student card), notify (alerts to
// students when their consultant decides on a university they chose) and docs (the student's document box on
// the card) may be nil: without chat the App tab shows the chat read-only and empty, without notify students
// aren't told, without docs the card lists the files only.
func New(d *deps.Deps, copy Bitrix, chat Chat, notify Notifier, docs DocumentBoxes) *Module {
	return &Module{d: d, copy: copy, chat: chat, notify: notify, docs: docs, portal: &portalCache{}, cache: newTTLCache(), lists: newListCache(), people: &peopleIndex{}}
}

// Routes (signed-in students): the document list on a university's page, and the universities the student
// chose (school_choices.go).
func (m *Module) Routes(r chi.Router) {
	r.Get("/school-documents", httpx.H(m.studentSchoolDocuments))
	r.Get("/language-schools", httpx.H(m.languageSchools))
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindStudent))
		r.Get("/checklists", httpx.H(m.studentChecklists))
		r.Get("/advisor-forms", httpx.H(m.studentFormList))
		r.Get("/advisor-forms/{key}", httpx.H(m.studentAdvisorForm))
		r.Put("/advisor-forms/{key}", httpx.H(m.studentAdvisorForm))
		r.Get("/language-school-choice", httpx.H(m.studentLanguageChoice))
		r.Put("/language-school-choice", httpx.H(m.putStudentLanguageChoice))
		r.Get("/school-choices", httpx.H(m.studentSchoolChoices))
		r.Put("/school-choices", httpx.H(m.putStudentSchoolChoices))
		r.Get("/key-dates", httpx.H(m.studentKeyDates))
		r.Get("/applications", httpx.H(m.studentApplications))
	})
}

// AdminRoutes: every change needs a staff role that may write (viewers only read, as everywhere under /admin/v1).
func (m *Module) AdminRoutes(r chi.Router) {
	write := auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor)
	r.Route("/crm", func(r chi.Router) {
		r.Use(m.withPersona)
		r.Get("/me", httpx.H(m.me))
		r.Get("/portal", httpx.H(m.getPortal))
		r.Get("/users", httpx.H(m.users))
		r.Get("/list-options/{iblockID}", httpx.H(m.listOptionsRoute))
		r.Get("/records", httpx.H(m.records))
		r.Get("/record/{et}/{id}", httpx.H(m.record))
		r.With(write).Post("/record/{et}/{id}/pull", httpx.H(m.pullRecord))
		r.With(write).Patch("/record/{et}/{id}", httpx.H(m.patchRecord))
		r.With(write).Patch("/record/{et}/{id}/contact", httpx.H(m.patchContact))
		r.With(write).Patch("/own/{id}", httpx.H(m.patchOwn))
		r.Get("/sheet-prices", httpx.H(m.sheetPrices))
		r.With(write).Put("/sheet-prices", httpx.H(m.putSheetPrices))
		r.With(write).Post("/record/{et}/{id}/stage", httpx.H(m.moveStage))
		r.With(write).Post("/record/{et}/{id}/note", httpx.H(m.note))
		r.Get("/refunds/{id}", httpx.H(m.refund))
		r.With(write).Post("/refunds/{id}/work-out", httpx.H(m.refundWorkOut))
		r.With(write).Put("/refunds/{id}", httpx.H(m.putRefund))
		r.With(write).Post("/record/{et}/{id}/talked", httpx.H(m.resultTalked))
		r.Get("/document-retention", httpx.H(m.retentionList))
		r.With(write).Put("/document-retention/{contactID}", httpx.H(m.retentionKeep))
		r.Get("/student-steps", httpx.H(m.studentSteps))
		r.Get("/record/{et}/{id}/documents", httpx.H(m.documents))
		r.With(write).Post("/record/{et}/{id}/file/{field}", httpx.H(m.uploadFile))
		r.Get("/record/{et}/{id}/file/{field}/{fileID}", httpx.H(m.downloadFile))
		r.With(write).Get("/record/{et}/{id}/checklists", httpx.H(m.recordChecklists))
		r.With(write).Post("/record/{et}/{id}/documents/request", httpx.H(m.requestDocument))
		r.With(write).Post("/record/{et}/{id}/documents/{docID}/verify", httpx.H(m.recordChecklists))
		r.With(write).Get("/record/{et}/{id}/contract-info", httpx.H(m.contractInfo))
		r.With(write).Put("/record/{et}/{id}/contract-info", httpx.H(m.contractInfo))
		r.With(write).Get("/record/{et}/{id}/advisor-forms", httpx.H(m.staffForms))
		r.With(write).Post("/record/{et}/{id}/advisor-forms", httpx.H(m.staffForms))
		r.Get("/record/{et}/{id}/form", httpx.H(m.studentForm))
		r.Get("/record/{et}/{id}/language-school", httpx.H(m.recordLanguageChoice))
		r.Get("/record/{et}/{id}/school-choices", httpx.H(m.recordSchoolChoices))
		r.With(write).Post("/record/{et}/{id}/school-choices/{choiceID}/approve", httpx.H(m.approveSchoolChoice))
		r.With(write).Post("/record/{et}/{id}/school-choices/{choiceID}/decline", httpx.H(m.declineSchoolChoice))
		r.Get("/record/{et}/{id}/documents/{docID}/file", httpx.H(m.documentFile))
		r.Get("/record/{et}/{id}/made-documents", httpx.H(m.madeDocuments))
		r.Get("/documents/{docID}/pdf", httpx.H(m.madeDocumentPDF))
		r.With(write).Post("/bitrix/disconnect", httpx.H(m.disconnect))
		r.Get("/app/access", httpx.H(m.appAccess))
		r.Get("/app/status", httpx.H(m.appStatus))
		r.Get("/app/record/{et}/{id}", httpx.H(m.appRecord))
		r.Get("/app/record/{et}/{id}/messages", httpx.H(m.appMessages))
		r.With(write).Post("/app/record/{et}/{id}/messages", httpx.H(m.appSend))
		r.With(write).Post("/app/record/{et}/{id}/attachments", httpx.H(m.appAttachmentUpload))
		r.Get("/app/record/{et}/{id}/attachments/{attachmentID}", httpx.H(m.appAttachmentDownload))
		r.Get("/app/record/{et}/{id}/ws", m.appSocket)
		m.newStudentRoutes(r, write)
		m.handoverRoutes(r, write)
		m.customerRoutes(r, write)
		m.feedbackRoutes(r, write)
		m.exportRoutes(r)
		m.uniListRoutes(r, write)
		r.Get("/search", httpx.H(m.search))
		r.Get("/mywork", httpx.H(m.mywork))
		r.Get("/cheer", httpx.H(m.cheer))
		r.Get("/flow/extras/{et}/{id}", httpx.H(m.extras))
		r.Get("/flow/school/{key}", httpx.H(m.schoolPrefs))
		r.Get("/flow/kr/followups", httpx.H(m.krFollowups))
		r.Get("/flow/requirements/{et}/{id}", httpx.H(m.itemRequirements))
		r.With(write).Put("/flow/requirements/{et}/{id}", httpx.H(m.putItemRequirement))
		r.Get("/requirements", httpx.H(m.requirementSchools))
		r.Get("/requirements/forms", httpx.H(m.requirementForms))
		r.Get("/requirements/{slug}", httpx.H(m.requirementList))
		r.With(write).Put("/flow/extras/{et}/{id}/{key}", httpx.H(m.putExtraRoute))
		r.With(write).Post("/flow/admissions/{id}/copy", httpx.H(m.copyAdmissions))
		r.With(write).Put("/flow/school/{key}", httpx.H(m.putSchoolPrefs))
		r.With(write).Post("/flow/deal/{id}/defer-fee", httpx.H(m.deferFee))
		r.With(write).Post("/flow/deal/{id}/fee-said", httpx.H(m.feeSaid))
		r.Get("/flow/unpaid", httpx.H(m.unpaidDeals))
		r.With(write).Post("/flow/deal/{id}/fee-paid", httpx.H(m.feePaid))
		r.With(write).Post("/flow/deal/{id}/later", httpx.H(m.later))
		r.With(write).Post("/flow/deal/{id}/revive", httpx.H(m.revive))
		r.With(write).Post("/flow/deal/{id}/cancel", httpx.H(m.cancelContract))
		r.With(write).Get("/flow/deal/{id}/swap", httpx.H(m.swapPlan))
		r.With(write).Post("/flow/deal/{id}/swap", httpx.H(m.swapSchools))
		r.With(write).Post("/flow/deal/{id}/new-contract", httpx.H(m.newContract))
		r.With(write).Post("/flow/deal/{id}/decline-offers", httpx.H(m.declineOffers))
		r.With(write).Post("/flow/item/{id}/choose", httpx.H(m.choose))
		// After the contract: services, the parcel to Seoul, translation, terms in Korea (journey.go)
		r.Get("/journey/{et}/{id}", httpx.H(m.journey))
		r.Get("/journey-alerts", httpx.H(m.journeyAlerts))
		r.Get("/services", httpx.H(m.servicesWaiting))
		r.With(write).Post("/services", httpx.H(m.addService))
		r.With(write).Patch("/services/{sid}", httpx.H(m.patchService))
		r.With(write).Post("/services/{sid}/confirm", httpx.H(m.confirmService))
		r.With(write).Post("/services/{sid}/paid-out", httpx.H(m.servicePaidOut))
		r.Get("/services/{sid}/receipt", httpx.H(m.serviceReceipt))
		r.With(write).Post("/services/{sid}/receipt", httpx.H(m.putServiceReceipt))
		r.Get("/arrivals", httpx.H(m.arrivals))
		r.With(write).Post("/arrivals/runs", httpx.H(m.putPickupRun))
		r.With(write).Delete("/arrivals/runs/{sid}", httpx.H(m.dropPickupRun))
		r.Get("/translations", httpx.H(m.translations))
		r.With(write).Patch("/translations/{id}", httpx.H(m.patchTranslation))
		r.Get("/paper-batches", httpx.H(m.paperBatches))
		r.With(write).Post("/paper-batches", httpx.H(m.sendPaperBatch))
		r.With(write).Post("/paper-batches/{sid}/received", httpx.H(m.receivePaperBatch))
		r.With(write).Post("/paper-batches/{sid}/forward", httpx.H(m.forwardPapers))
		r.With(write).Put("/terms/{id}/{term}", httpx.H(m.putTerm))
		r.With(write).Post("/terms/{id}/{term}/contacted", httpx.H(m.termContacted))
		r.With(write).Post("/flow/d4/{id}/to-d2", httpx.H(m.toD2))
		r.Get("/views", httpx.H(m.listViews))
		r.With(write).Post("/views", httpx.H(m.createView))
		r.With(write).Patch("/views/{id}", httpx.H(m.patchView))
		r.With(write).Delete("/views/{id}", httpx.H(m.deleteView))
		r.Get("/log", httpx.H(m.log))
		r.Get("/unsent", httpx.H(m.refusedChanges))
		r.With(write).Post("/unsent/{changeID}/retry", httpx.H(m.retryUnsent))
		r.With(write).Delete("/unsent/{changeID}", httpx.H(m.dropUnsent))

		// Dashboard admins only (the person's own role, not who they are viewing as).
		r.Route("/admin", func(r chi.Router) {
			r.Use(requireActualAdmin)
			r.With(write).Post("/view-as", httpx.H(m.setViewAs))
			r.With(write).Delete("/view-as", httpx.H(m.clearViewAs))
			r.With(write).Post("/refresh-portal", httpx.H(m.refreshPortal))
			r.Get("/health", httpx.H(m.health))
		})

		// Settings → Prices: the D2 registration fee at 4.1 (prices.go), dashboard admins only.
		r.With(requireActualAdmin).Get("/prices", httpx.H(m.prices))
		r.With(requireActualAdmin, write).Post("/prices", httpx.H(m.addPrice))
		r.With(requireActualAdmin, write).Patch("/prices/{id}", httpx.H(m.patchPrice))
		r.With(requireActualAdmin, write).Delete("/prices/{id}", httpx.H(m.deletePrice))
		r.With(requireActualAdmin).Get("/school-prices", httpx.H(m.schoolPrices))
		r.With(requireActualAdmin, write).Put("/school-prices", httpx.H(m.putSchoolPrices))
		r.With(requireActualAdmin, write).Post("/school-prices/edits/{id}/undo", httpx.H(m.undoSchoolPrices))
		r.With(requireActualAdmin, write).Patch("/price-packages/{id}", httpx.H(m.patchPricePackage))
		r.With(requireActualAdmin).Get("/agency-prices", httpx.H(m.agencyPrices))
		r.With(requireActualAdmin, write).Patch("/agency-prices/{optionId}", httpx.H(m.patchAgencyPrice))

		// Settings → Stages: which Bitrix24 stage means what in the app (stage_maps.go), dashboard admins only.
		r.With(requireActualAdmin).Get("/stage-maps", httpx.H(m.stageMaps))
		r.With(requireActualAdmin, write).Put("/stage-maps/{categoryId}", httpx.H(m.putStageMap))

		// Settings → Form links: consultants' own registration-form links (forms_consultants.go), dashboard admins only.
		r.With(requireActualAdmin).Get("/form-links", httpx.H(m.formLinks))
		r.With(requireActualAdmin, write).Post("/form-links", httpx.H(m.addFormConsultant))
		r.With(requireActualAdmin, write).Patch("/form-links/{code}", httpx.H(m.patchFormConsultant))
		r.With(requireActualAdmin, write).Delete("/form-links/{code}", httpx.H(m.deleteFormConsultant))

		// Settings → Automation: the robot engine's pipelines and switches (bizproc.go), dashboard admins only.
		r.With(requireActualAdmin).Get("/automation", httpx.H(m.automation))
		r.With(requireActualAdmin).Get("/automation/log", httpx.H(m.automationLog))
		r.With(requireActualAdmin, write).Put("/automation/{pipeline}", httpx.H(m.switchAutomation))
		// The person's to-dos from robots (home page).
		r.Get("/todos", httpx.H(m.todos))
		r.Get("/activity", httpx.H(m.activity))
		r.With(write).Post("/activity/seen", httpx.H(m.activitySeen))
		r.With(write).Post("/todos/{id}/done", httpx.H(m.todoDone))

		// Admin → Test students (the person's own role, as above).
		r.Route("/test", func(r chi.Router) {
			r.Use(requireActualAdmin)
			r.Get("/records", httpx.H(m.testRecords))
			r.With(write).Post("/records", httpx.H(m.createTestRecord))
			r.With(write).Post("/fill/{et}/{id}", httpx.H(m.fillTestRecord))
			r.With(write).Delete("/records", httpx.H(m.removeTestRecords))
		})
	})
}

func requireActualAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !actualFrom(r.Context()).IsAdmin() {
			httpx.WriteError(w, r, httpx.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
