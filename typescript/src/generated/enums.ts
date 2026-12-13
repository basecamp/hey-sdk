// Generated from openapi.json and behavior-model.json. Do not edit.
//
// Known values of each open enum. The matching type admits any string: a value
// HEY added after this SDK was built reads and re-sends as the string HEY sent.

import type { components } from './schema.js';

/**
 * What an export holds (haystack app/models/export/exportable.rb, `KINDS`).
 */
export const AccountExportKind = {
  Calendars: "calendars",
  Contacts: "contacts",
  Emails: "emails",
} as const;
/** A known AccountExportKind value, or one HEY added since: any string. */
export type AccountExportKind = components["schemas"]["AccountExportKind"];

/**
 * Where an export stands (haystack app/models/export.rb, `enum :status`).
 */
export const AccountExportStatus = {
  Pending: "pending",
  Processing: "processing",
  Processed: "processed",
  Expired: "expired",
  Failed: "failed",
} as const;
/** A known AccountExportStatus value, or one HEY added since: any string. */
export type AccountExportStatus = components["schemas"]["AccountExportStatus"];

/**
 * Where an account stands in HEY for Families (haystack app/models/account/paid_status.rb,
 * `family`).
 */
export const AccountFamilyRole = {
  Organizer: "organizer",
  Member: "member",
  None: "none",
} as const;
/** A known AccountFamilyRole value, or one HEY added since: any string. */
export type AccountFamilyRole = components["schemas"]["AccountFamilyRole"];

/**
 * What an account is for (haystack app/models/account.rb, `enum :purpose`). HEY
 * writes "work" for a "domains" account until the apps read "domains"
 * (app/views/accounts/_account.json.jbuilder), so all three can arrive.
 */
export const AccountPurpose = {
  Home: "home",
  Work: "work",
  Domains: "domains",
} as const;
/** A known AccountPurpose value, or one HEY added since: any string. */
export type AccountPurpose = components["schemas"]["AccountPurpose"];

/**
 * An account's state (haystack app/models/account.rb, `enum :status`).
 */
export const AccountStatus = {
  Active: "active",
  Inactive: "inactive",
  Canceled: "canceled",
  Purged: "purged",
} as const;
/** A known AccountStatus value, or one HEY added since: any string. */
export type AccountStatus = components["schemas"]["AccountStatus"];

/**
 * An app store HEY is billed through (haystack app/models/account/paid_status.rb, `STORES`).
 */
export const AppStore = {
  Apple: "apple",
  Google: "google",
} as const;
/** A known AppStore value, or one HEY added since: any string. */
export type AppStore = components["schemas"]["AppStore"];

/**
 * An attendee's answer to an event invitation, RFC 5545 PARTSTAT in lower snake case
 * (haystack app/models/calendar/event/attendance.rb, `enum :status`).
 */
export const AttendanceStatus = {
  NeedsAction: "needs_action",
  Accepted: "accepted",
  Declined: "declined",
  Tentative: "tentative",
  Delegated: "delegated",
} as const;
/** A known AttendanceStatus value, or one HEY added since: any string. */
export type AttendanceStatus = components["schemas"]["AttendanceStatus"];

/**
 * Who an auto responder answers (haystack app/models/auto_responder/audience.rb,
 * `enum :audience`).
 */
export const AutoResponderAudience = {
  ScreenedOnly: "screened_only",
  ScreenedAndNewContacts: "screened_and_new_contacts",
} as const;
/** A known AutoResponderAudience value, or one HEY added since: any string. */
export type AutoResponderAudience = components["schemas"]["AutoResponderAudience"];

/**
 * Where the billing page's close link goes (haystack app/views/accounts/billing/show.json.jbuilder,
 * `close`): "cancellation", closed on the web, or "renewal", a running renewal to cancel first.
 */
export const BillingClose = {
  Cancellation: "cancellation",
  Renewal: "renewal",
} as const;
/** A known BillingClose value, or one HEY added since: any string. */
export type BillingClose = components["schemas"]["BillingClose"];

/**
 * The length of one period of a subscription, which HEY derives from its frequency.
 */
export const BillingDuration = {
  Year: "year",
  Month: "month",
} as const;
/** A known BillingDuration value, or one HEY added since: any string. */
export type BillingDuration = components["schemas"]["BillingDuration"];

/**
 * How often a subscription renews (haystack lib/queenbee/subscriptions.rb, `frequency`).
 */
export const BillingFrequency = {
  Yearly: "yearly",
  Monthly: "monthly",
} as const;
/** A known BillingFrequency value, or one HEY added since: any string. */
export type BillingFrequency = components["schemas"]["BillingFrequency"];

/**
 * What the billing page shows an account as (haystack app/helpers/accounts/billing_helper.rb,
 * `billing_state`).
 */
export const BillingState = {
  Comped: "comped",
  Paid: "paid",
  Trial: "trial",
  RenewalCanceled: "renewal_canceled",
  FamilyDependent: "family_dependent",
} as const;
/** A known BillingState value, or one HEY added since: any string. */
export type BillingState = components["schemas"]["BillingState"];

/**
 * A calendar's kind (haystack app/models/calendar.rb, `enum :kind`).
 */
export const CalendarKind = {
  Normal: "normal",
  Maybe: "maybe",
} as const;
/** A known CalendarKind value, or one HEY added since: any string. */
export type CalendarKind = components["schemas"]["CalendarKind"];

/**
 * Where a first-time sender stands in the Screener (haystack app/models/clearance.rb,
 * `enum :status`).
 */
export const ClearanceStatus = {
  Pending: "pending",
  Approved: "approved",
  Denied: "denied",
  Unexamined: "unexamined",
  Punting: "punting",
} as const;
/** A known ClearanceStatus value, or one HEY added since: any string. */
export type ClearanceStatus = components["schemas"]["ClearanceStatus"];

/**
 * What a family relation is (haystack app/views/accounts/families/show.json.jbuilder): an
 * account in the plan, or an invitation not yet accepted.
 */
export const FamilyRelationKind = {
  Membership: "membership",
  Invitation: "invitation",
} as const;
/** A known FamilyRelationKind value, or one HEY added since: any string. */
export type FamilyRelationKind = components["schemas"]["FamilyRelationKind"];

/**
 * The invitation card's branch for a calendar file
 * (haystack app/views/entries/calendar/ical_events/_ical_event.json.jbuilder).
 */
export const IcalEventState = {
  ReplyReceived: "reply_received",
  OutOfDate: "out_of_date",
  Cancelled: "cancelled",
  Changed: "changed",
  OnCalendar: "on_calendar",
  NotOnCalendar: "not_on_calendar",
} as const;
/** A known IcalEventState value, or one HEY added since: any string. */
export type IcalEventState = components["schemas"]["IcalEventState"];

/**
 * How long recycled mail is kept (haystack app/models/recycler/period.rb, `enum :period`).
 */
export const RecyclerPeriod = {
  V1Hour: "1_hour",
  V1Day: "1_day",
  V30Days: "30_days",
  V60Days: "60_days",
  V90Days: "90_days",
  V2Years: "2_years",
} as const;
/** A known RecyclerPeriod value, or one HEY added since: any string. */
export type RecyclerPeriod = components["schemas"]["RecyclerPeriod"];

/**
 * How an identity reads clock times (haystack
 * app/models/identity/preference/time_formats.rb, `enum :time_format`).
 */
export const TimeFormat = {
  TwelveHour: "twelve_hour",
  TwentyFourHour: "twenty_four_hour",
} as const;
/** A known TimeFormat value, or one HEY added since: any string. */
export type TimeFormat = components["schemas"]["TimeFormat"];
