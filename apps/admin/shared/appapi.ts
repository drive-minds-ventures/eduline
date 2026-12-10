// The Eduline app backend (Go API in backend/, the mobile app's server) as the dashboard sees it.
//
// Student information (contacts, deals, smart processes) comes from Bitrix24 through worker/bitrix/.
// Everything Bitrix24 can't hold — app accounts, posts, push announcements, the school catalogue, groups and
// packages, in-app chat — comes from the app backend through worker/appapi/. The browser never talks to the
// app backend directly: the Worker checks the person's dashboard role first, then calls /admin/v1/... on
// their behalf.
//
// Types the API contract already describes come from @eduline/api (packages/api, generated from
// backend/api/openapi.yaml). The rest are written here until their routes get schemas in openapi.yaml; then
// switch them to @eduline/api too (docs/app-backend-api.md lists the shapes the dashboard expects).
// Routes the backend hasn't built yet answer 501; the dashboard shows "not built yet" for those.
import type { AdminPost, StaffChatConversation, StaffChatMessage, TrainingClass, TrainingCourse, TrainingCourseDetail } from '@eduline/api';

export type { StaffMe, TrainingClass, TrainingCourse, TrainingCourseDetail } from '@eduline/api';

/** A student in a training class (GET /admin/v1/training/classes/{id}/enrollments; not in openapi.yaml yet). */
export interface TrainingEnrollment {
  accountId: string;
  fullName: string;
  bitrixContactId: number | null;
  status: NonNullable<TrainingClass['enrollmentStatus']>;
  enrolledAt: string;
}

/** One student's mark for one class day. */
export type AttendanceMark = 'present' | 'late' | 'absent' | 'excused';
/** A class's attendance on one day (GET/PUT /admin/v1/training/classes/{id}/attendance; not built in the API yet). */
export interface AttendanceDay {
  classId: string;
  /** YYYY-MM-DD */
  date: string;
  items: {
    accountId: string; fullName: string; mark: AttendanceMark | null; reason: string | null;
    /** Share of class days so far the student came (present or late), 0–1; null before the first marked day */
    rate: number | null;
  }[];
}
export interface AttendanceInput { date: string; marks: { accountId: string; mark: AttendanceMark; reason?: string | null }[] }
/** A class's fees for one month (GET /admin/v1/training/classes/{id}/fees?period=YYYY-MM; not built in the API yet). */
export interface ClassFees {
  classId: string; period: string;
  items: { accountId: string; fullName: string; amount: number; dueOn: string; paidAt: string | null }[];
}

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
  packageId: string | null;
  applyFrom: 'mn' | 'kr';
  degree: 'ba' | 'ma' | 'phd';
  bitrixStatus: BitrixLinkStatus;
  bitrixContactId: number | null;
  bitrixDealId: number | null;
  bitrixError: string | null;
  bitrixLinkedAt: string | null;
  contractSignedAt: string | null;
  createdAt: string;
  isMinor?: boolean;
  /** Optional extras the backend may add later. */
  lastSeenAt?: string | null;
  devices?: number;
}

/** A post in the editor (GET/POST/PATCH /admin/v1/posts). */
export type AppPost = AdminPost;
export type PostKind = AppPost['kind'];
export type PostStatus = AppPost['status'];

export type PostInput = Pick<AppPost, 'kind' | 'title' | 'summary' | 'body' | 'groupIds' | 'requiresContract'> & {
  /** Key from POST /admin/v1/posts/uploads; '' removes the cover; left out = unchanged. */
  coverKey?: string;
};

/** POST /admin/v1/posts/uploads: PUT the image to url, then save key as coverKey. */
export interface CoverUpload { key: string; url: string }

export interface AppAnnouncement {
  id: string;
  title: string;
  body: string;
  groupIds: AppGroupId[];
  data: { route?: string };
  recipients: number;
  sentBy: string | null;
  createdAt: string;
}

export type AnnouncementInput = Pick<AppAnnouncement, 'title' | 'body' | 'groupIds'> & { route?: string };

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
  student: Pick<AppStudent, 'id' | 'bitrixStatus' | 'createdAt' | 'lastSeenAt'> | null;
  conversation: AppConversation | null;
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
  /** Сургалтын төв: courses, classes and who is in them. Admins and the Сургалт team's managers. */
  training: boolean;
}
