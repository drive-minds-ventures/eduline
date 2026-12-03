import type { components } from './schema';

/**
 * Named types for the API's JSON, generated from backend/api/openapi.yaml (src/schema.ts).
 * After changing the contract: `npm run generate -w @eduline/api`.
 */
type Schemas = components['schemas'];

export type Tokens = Schemas['Tokens'];
export type Profile = Schemas['Profile'];
export type ApplicationStatus = Schemas['ApplicationStatus'];
export type StaffMe = Schemas['StaffMe'];
export type Credentials = Schemas['Credentials'];

export type StaffRole = StaffMe['role'];
export type Group = NonNullable<Profile['group']>;

/** The error body every endpoint uses. */
export type ErrorBody = Schemas['Error'];
