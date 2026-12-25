// The Eduline app backend (Go API in backend/, the mobile app's server) as the dashboard sees it.
//
// Student information (contacts, deals, smart processes) comes from Bitrix24 through the API's /admin/v1/crm
// routes. Everything Bitrix24 can't hold — app accounts, posts, push announcements, the school catalogue, groups
// and packages, in-app chat — comes from the API's other /admin/v1 routes, called as the signed-in person.
//
// Types the API contract already describes come from @eduline/api (packages/api, generated from
// backend/api/openapi.yaml). The rest are written here until their routes get schemas in openapi.yaml; then
// switch them to @eduline/api too (docs/app-backend-api.md lists the shapes the dashboard expects).
// Routes the backend hasn't built yet answer 501; the dashboard shows "not built yet" for those.
import type {
  AdminPost, Announcement, AnnouncementInput, AttendanceDayItem,
  KtLine, StaffChatConversation, StaffChatMessage, TrainingCourse, TrainingCourseDetail, TrainingEnrollmentItem,
} from '@eduline/api';

export type {
  AdminPlacementTest, AdminStudentEnrollment, AdminTrainingClass, AdminTrainingClassDetail, AdminTrainingSession, AdminTrainingStudentDetail,
  AttendanceMatrixSession, AttendanceMatrixStudent, AttendanceRecord, BulkProgressResult, ClassAttendanceMatrix, ClassSessionItem, CourseStepsResult, KtLine,
  PlacementTestAttemptDetail, PlacementTestBand, PlacementTestDraft, PlacementTestOption, PlacementTestQuestion,
  SessionAttendance, StaffMe, TrainingAttendanceHistory, TrainingClass, TrainingCourse,
  TrainingScheduleType, TrainingStudentOption, TrainingTeacher,
} from '@eduline/api';

/** A student in a training class (GET /admin/v1/training/classes/{id}/enrollments). */
export type TrainingEnrollment = TrainingEnrollmentItem;

/** One student's mark for one class day. */
export type AttendanceMark = NonNullable<AttendanceDayItem['mark']>;

/** The training page: courses with their classes. */
export type TrainingOverview = { items: TrainingCourse[] };
export type TrainingDetail = TrainingCourseDetail;

export type AppGroupId = 'academy' | 'language' | 'higher' | string;

export interface AppPackage { id: string; name: string; description: string }
export interface AppGroup { id: AppGroupId; name: string; mascot: string | null; packages: AppPackage[] }

export type BitrixLinkStatus = 'pending' | 'matched' | 'created' | 'skipped' | 'error';

/** A person who signed up in the mobile app (app.accounts + app.students). */
export interface AppStudent {
  id: string;
  email: string | null;
  phone: string | null;
  firstName: string;
  lastName: string;
  birthDate: string | null;
  group: AppGroupId | null;
  programs?: AppGroupId[];
  packageId: string | null;
  applyFrom: 'mn' | 'kr';
  degree: 'ba' | 'ma' | 'phd';
  bitrixStatus: BitrixLinkStatus;
  bitrixContactId: number | null;
  bitrixDealId: number | null;
  bitrixError: string | null;
  bitrixLinkedAt: string | null;
  /** A CRM contact with the same phone (or an unproven e-mail): staff say whether it is this person before they are linked. */
  matchContactId?: number | null;
  matchDealId?: number | null;
  contractSignedAt: string | null;
  /** The contract signed in the app: null until the student signs · pending_guardian: a student under 18 signed,
   *  a parent hasn't co-signed yet · signed. */
  appContract?: 'pending_guardian' | 'signed' | null;
  createdAt: string;
  isMinor?: boolean;
  /** Optional extras the backend may add later. */
  lastSeenAt?: string | null;
  devices?: number;
  /** The app build they last used (student card's App tab): null for a build from before the app sent it. */
  appPlatform?: 'ios' | 'android' | 'web' | null;
  appVersion?: string | null;
}

/** A post in the editor (GET/POST/PATCH /admin/v1/posts). */
export type AppPost = AdminPost;
export type PostKind = AppPost['kind'];
export type PostStatus = AppPost['status'];

export type PostShowTo = AppPost['showTo'];

export type PostInput = Pick<AppPost, 'kind' | 'title' | 'summary' | 'body' | 'groupIds' | 'requiresContract'> & {
  /** Who sees it: students, their guardians, or both (left out = all, or unchanged). */
  showTo?: PostShowTo;
  /** Key from POST /admin/v1/posts/uploads; '' removes the cover; left out = unchanged. */
  coverKey?: string;
  /** Push it to its readers when it goes live. */
  notify?: boolean;
};

/** POST /admin/v1/posts/uploads: PUT the image to url, then save key as coverKey. */
export interface CoverUpload { key: string; url: string }

/** A push to students (POST/GET /admin/v1/announcements); `read` counts the recipients who opened it. */
export type AppAnnouncement = Announcement;
export type { AnnouncementInput };

export interface AppSchool {
  id: string;
  slug: string;
  name: string;
  city: string;
  kind: string;
  degrees: string[];
  languages: string[];
  hasScholarship: boolean;
  hasDorm: boolean;
  published?: boolean;
  missing?: string[];
}

export type AppConversation = StaffChatConversation;

// Older demo messages do not include attachment metadata or a sender display name.
export type AppMessage = Omit<StaffChatMessage, 'attachments' | 'senderName'> & {
  senderName?: StaffChatMessage['senderName'];
  attachments?: StaffChatMessage['attachments'];
};

export interface Page<T> { items: T[]; nextCursor?: string | null }

/** What the dashboard knows about one Bitrix24 student in the app. */
export interface AppLink {
  student: Pick<AppStudent, 'id' | 'group' | 'bitrixStatus' | 'createdAt' | 'lastSeenAt' | 'appPlatform' | 'appVersion'> | null;
  conversation: AppConversation | null;
  /** With no student: an app account that may be this person, for staff to say. */
  match?: { id: string; name: string; email: string | null; phone: string | null; createdAt: string } | null;
  /** The student's KT line (read-only), null when they have no KT number or bill. Older servers leave it out. */
  kt?: KtLine | null;
}


export interface AppStatus {
  configured: boolean;
  demo: boolean;
  ok: boolean;
  detail: string;
}

/** Which mobile-app areas this person may use. Worked out on the server; the screens only hide what's off. */
export interface AppAccess {
  /** The "Апп" menu: managers and admins. */
  menu: boolean;
  users: boolean;
  posts: boolean;
  announce: boolean;
  chatInbox: boolean;
  schools: boolean;
  groups: boolean;
  /** Сургалтын төв: courses, classes, assessments and attendance. Admins and the Сургалт team (teachers + managers). */
  training: boolean;
}
