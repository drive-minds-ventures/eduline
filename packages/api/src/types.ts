import type { components } from './schema';

/**
 * Named types for the API's JSON, generated from backend/api/openapi.yaml (src/schema.ts).
 * After changing the contract: `npm run generate -w @eduline/api`.
 */
type Schemas = components['schemas'];

export type Checklist = Schemas['Checklist'];
export type StaffDocument = Schemas['StaffDocument'];
export type StudentChecklists = Schemas['StudentChecklists'];
export type Tokens = Schemas['Tokens'];
export type AppVersionStatus = Schemas['AppVersionStatus'];
export type Profile = Schemas['Profile'];
export type ApplicationStatus = Schemas['ApplicationStatus'];
export type DocumentBox = Schemas['DocumentBox'];
export type DocumentGroup = Schemas['DocumentGroup'];
export type DocumentLine = Schemas['DocumentLine'];
export type DocumentFile = Schemas['DocumentFile'];
export type StudentForm = Schemas['StudentForm'];
export type StudentFormSection = Schemas['StudentFormSection'];
export type Contract = Schemas['Contract'];
export type ContractSection = Schemas['ContractSection'];
export type ContractState = Schemas['ContractState'];
export type ContractSignInput = Schemas['ContractSignInput'];
export type SignedContract = Schemas['SignedContract'];
export type Notification = Schemas['Notification'];
export type NotificationData = Schemas['NotificationData'];
export type NotificationPage = Schemas['NotificationPage'];
export type Announcement = Schemas['Announcement'];
export type AnnouncementInput = Schemas['AnnouncementInput'];
export type StaffMe = Schemas['StaffMe'];
export type Credentials = Schemas['Credentials'];
export type GuardianLink = Schemas['GuardianLink'];
export type GuardianInvite = Schemas['GuardianInvite'];
export type GuardianLinkInput = Schemas['GuardianLinkInput'];
export type GuardianContractState = Schemas['GuardianContractState'];
export type GuardianSignature = Schemas['GuardianSignature'];
export type GuardianChild = Schemas['GuardianChild'];
export type FeedItem = Schemas['FeedItem'];
export type Post = Schemas['Post'];
export type AdminPost = Schemas['AdminPost'];
export type AppStudent = Schemas['AppStudent'];
export type AdminSchool = Schemas['AdminSchool'];
export type PostInput = Schemas['PostInput'];

export type StaffRole = StaffMe['role'];
export type Group = NonNullable<Profile['group']>;

export type TrainingScheduleType = Schemas['TrainingScheduleType'];
export type ScheduleTypeRef = Schemas['ScheduleTypeRef'];
export type TrainingCourse = Schemas['TrainingCourse'];
export type CurriculumStep = Schemas['CurriculumStep'];
export type TrainingClass = Schemas['TrainingClass'];
export type AdminTrainingClass = Schemas['AdminTrainingClass'];
export type AdminTrainingClassDetail = Schemas['AdminTrainingClassDetail'];
export type ClassSessionItem = Schemas['ClassSessionItem'];
export type SessionAttendance = Schemas['SessionAttendance'];
export type TrainingStudentOption = Schemas['TrainingStudentOption'];
export type CourseStepsResult = Schemas['CourseStepsResult'];
export type BulkProgressResult = Schemas['BulkProgressResult'];
export type TrainingTeacher = Schemas['TrainingTeacher'];
export type TrainingCourseDetail = Schemas['TrainingCourseDetail'];
export type TrainingProfile = Schemas['TrainingProfile'];
export type TrainingEligibility = Schemas['TrainingEligibility'];
export type PlacementAssessment = Schemas['PlacementAssessment'];
export type EnrolledClass = Schemas['EnrolledClass'];
export type UpcomingSession = Schemas['UpcomingSession'];
export type CourseProgress = Schemas['CourseProgress'];
export type AttendanceSummary = Schemas['AttendanceSummary'];
export type TrainingMe = Schemas['TrainingMe'];
export type AttendanceRecord = Schemas['AttendanceRecord'];
export type TrainingAttendanceHistory = Schemas['TrainingAttendanceHistory'];
export type TrainingEnrollmentItem = Schemas['TrainingEnrollmentItem'];
export type AttendanceDayItem = Schemas['AttendanceDayItem'];

/** The error body every endpoint uses. */
export type ErrorBody = Schemas['Error'];
export type StudentChatMessage = Schemas['StudentChatMessage'];
export type StaffChatConversation = Schemas['StaffChatConversation'];
export type StaffChatAlert = Schemas['StaffChatAlert'];
export type StaffChatMessage = Schemas['StaffChatMessage'];
export type ChatAttachment = Schemas['ChatAttachment'];

// Finance (the staff dashboard's Санхүү, /admin/v1/finance)
export type FinBranch = Schemas['FinBranch'];
export type FinCurrency = Schemas['FinCurrency'];
export type FinAccess = Schemas['FinAccess'];
export type FinMe = Schemas['FinMe'];
export type FinInbox = Schemas['FinInbox'];
export type FinSettings = Schemas['FinSettings'];
export type FinDeduction = Schemas['FinDeduction'];
export type FinPayRule = Schemas['FinPayRule'];
export type FinTier = Schemas['FinTier'];
export type FinBonusPart = Schemas['FinBonusPart'];
export type FinBonusPlan = Schemas['FinBonusPlan'];
export type FinRuleVersion = Schemas['FinRuleVersion'];
export type FinPlanVersion = Schemas['FinPlanVersion'];
export type FinEmployee = Schemas['FinEmployee'];
export type FinTimesheet = Schemas['FinTimesheet'];
export type FinTimesheetRow = Schemas['FinTimesheetRow'];
export type FinTierLine = Schemas['FinTierLine'];
export type FinPartResult = Schemas['FinPartResult'];
export type FinReversalLine = Schemas['FinReversalLine'];
export type FinPayLine = Schemas['FinPayLine'];
export type FinTotal = Schemas['FinTotal'];
export type FinRun = Schemas['FinRun'];
export type FinRunAnswer = Schemas['FinRunAnswer'];
export type FinContract = Schemas['FinContract'];
export type FinBudgetRequest = Schemas['FinBudgetRequest'];
export type FinBudgetInput = Schemas['FinBudgetInput'];
export type FinLedgerRow = Schemas['FinLedgerRow'];
export type FinPayment = Schemas['FinPayment'];
export type FinPaymentIn = Schemas['FinPaymentIn'];
export type FinPaymentTotal = Schemas['FinPaymentTotal'];
export type FinMonthClose = Schemas['FinMonthClose'];
export type FinPayMethod = Schemas['FinPayMethod'];
export type FinReportRow = Schemas['FinReportRow'];
export type FinSummary = Schemas['FinSummary'];
export type SchoolDocuments = Schemas['SchoolDocuments'];
export type SchoolChoice = Schemas['SchoolChoice'];
export type SchoolChoices = Schemas['SchoolChoices'];
export type UniversityPages = Schemas['UniversityPages'];
export type UniversityPage = Schemas['UniversityPage'];

export type Meeting = Schemas['Meeting'];
export type KeyDate = Schemas['KeyDate'];
export type ApplicationTrack = Schemas['ApplicationTrack'];
export type Application = Schemas['Application'];
export type CalendarEvent = Schemas['CalendarEvent'];
export type CalendarEventInput = Schemas['CalendarEventInput'];
export type StaffHours = Schemas['StaffHours'];
export type StaffDay = Schemas['StaffDay'];
export type PriceRow = Schemas['PriceRow'];
export type PriceTable = Schemas['PriceTable'];
export type AdvisorFormSummary = Schemas['AdvisorFormSummary'];
export type AdvisorForm = Schemas['AdvisorForm'];
export type AdvisorReview = Schemas['AdvisorReview'];
export type AdvisorAnswers = Schemas['AdvisorAnswers'];
