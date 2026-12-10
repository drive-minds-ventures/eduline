import type { components } from './schema';

/**
 * Named types for the API's JSON, generated from backend/api/openapi.yaml (src/schema.ts).
 * After changing the contract: `npm run generate -w @eduline/api`.
 */
type Schemas = components['schemas'];

export type Tokens = Schemas['Tokens'];
export type Profile = Schemas['Profile'];
export type ApplicationStatus = Schemas['ApplicationStatus'];
export type DocumentBox = Schemas['DocumentBox'];
export type DocumentGroup = Schemas['DocumentGroup'];
export type DocumentLine = Schemas['DocumentLine'];
export type DocumentFile = Schemas['DocumentFile'];
export type StaffMe = Schemas['StaffMe'];
export type Credentials = Schemas['Credentials'];
export type GuardianLink = Schemas['GuardianLink'];
export type GuardianInvite = Schemas['GuardianInvite'];
export type GuardianLinkInput = Schemas['GuardianLinkInput'];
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
export type AttendanceDay = Schemas['AttendanceDay'];

/** The error body every endpoint uses. */
export type ErrorBody = Schemas['Error'];
