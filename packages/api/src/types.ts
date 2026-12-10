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
export type Contract = Schemas['Contract'];
export type ContractSection = Schemas['ContractSection'];
export type ContractState = Schemas['ContractState'];
export type ContractSignInput = Schemas['ContractSignInput'];
export type SignedContract = Schemas['SignedContract'];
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

export type TrainingCourse = Schemas['TrainingCourse'];
export type CurriculumStep = Schemas['CurriculumStep'];
export type TrainingClass = Schemas['TrainingClass'];
export type TrainingCourseDetail = Schemas['TrainingCourseDetail'];
export type TrainingProfile = Schemas['TrainingProfile'];
export type EnrolledClass = Schemas['EnrolledClass'];
export type UpcomingSession = Schemas['UpcomingSession'];
export type CourseProgress = Schemas['CourseProgress'];
export type AttendanceSummary = Schemas['AttendanceSummary'];
export type TrainingMe = Schemas['TrainingMe'];
export type AttendanceRecord = Schemas['AttendanceRecord'];
export type TrainingAttendanceHistory = Schemas['TrainingAttendanceHistory'];

/** The error body every endpoint uses. */
export type ErrorBody = Schemas['Error'];
export type StudentChatMessage = Schemas['StudentChatMessage'];
export type StaffChatConversation = Schemas['StaffChatConversation'];
export type StaffChatMessage = Schemas['StaffChatMessage'];
export type ChatAttachment = Schemas['ChatAttachment'];
